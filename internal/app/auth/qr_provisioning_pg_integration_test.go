//go:build integration

package auth

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	qrcodedomain "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestQRAutoRegisterSameUsernameConcurrent_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real QR provisioning evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID, suffix := uuid.NewString(), uuid.NewString()[:8]
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, 'QR Provisioning Verify', 'active')`, orgID, "qr-"+suffix)
	require.NoError(t, err)
	applicationID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.applications (id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES ($1, $2, 'qr-race-app', 'QR Race App', 'identity', 'web', 'active', $3)`,
		applicationID, orgID, "qr-client-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.applications WHERE id = $1`, applicationID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.records WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.outbox WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})

	uow := postgresuow.New(pool)
	svc := &Service{Clock: clock.SystemClock{}, UUIDGenerator: platformuuid.V7Generator{}}
	org := &orgdomain.Organization{ID: orgID, Slug: "qr-" + suffix}
	qrSession := &qrcodedomain.Session{OrganizationID: orgID, ApplicationID: applicationID}
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
	username := "qr-race-" + suffix
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			createErr := uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
				_, err := svc.autoRegisterQrScanUser(txCtx, tx, org, qrSession, username, "QR User", time.Now().UTC())
				return err
			})
			errs <- createErr
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	successes, conflicts := 0, 0
	for createErr := range errs {
		if createErr == nil {
			successes++
			continue
		}
		var appErr *apperrors.Error
		require.ErrorAs(t, createErr, &appErr)
		require.Equal(t, apperrors.CodeConflict, appErr.Code, "QR race error: code=%s meta=%v err=%+v", appErr.Code, appErr.Meta, createErr)
		require.Equal(t, "username_conflict", appErr.Meta["reason"])
		conflicts++
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	for query, want := range map[string]int{
		`SELECT count(*) FROM guliangiam.users WHERE organization_id = $1 AND username = $2`:                1,
		`SELECT count(*) FROM guliangiam.records WHERE organization_id = $1 AND action = 'user.created'`:    1,
		`SELECT count(*) FROM guliangiam.outbox WHERE organization_id = $1 AND event_type = 'user.created'`: 1,
	} {
		var count int
		var scanErr error
		if strings.Contains(query, "username = $2") {
			scanErr = pool.QueryRow(ctx, query, orgID, username).Scan(&count)
		} else {
			scanErr = pool.QueryRow(ctx, query, orgID).Scan(&count)
		}
		require.NoError(t, scanErr)
		require.Equal(t, want, count, query)
	}
}
