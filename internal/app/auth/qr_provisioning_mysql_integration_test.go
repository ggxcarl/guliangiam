package auth

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	qrcodedomain "github.com/guliangiam/guliangiam/internal/domain/qrcodesessions"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestQRAutoRegisterSameUsernameConcurrent_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real QR provisioning evidence")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID, suffix := uuid.NewString(), uuid.NewString()[:8]
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'QR Provisioning Verify', 'active')`, orgID, "qr-"+suffix)
	require.NoError(t, err)
	applicationID := uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO applications (id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'qr-race-app', 'QR Race App', 'identity', 'web', 'active', ?)`,
		applicationID, orgID, "qr-client-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM applications WHERE id = ?`, applicationID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM records WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM outbox WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	uow := mysqluow.New(db)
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
		require.Equal(t, apperrors.CodeConflict, appErr.Code)
		require.Equal(t, "username_conflict", appErr.Meta["reason"])
		conflicts++
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`:                 1,
		`SELECT COUNT(*) FROM records WHERE organization_id = ? AND action = 'user.created'`:    1,
		`SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND event_type = 'user.created'`: 1,
	} {
		var count int
		var scanErr error
		if strings.Contains(query, "username = ?") {
			scanErr = db.QueryRowContext(ctx, query, orgID, username).Scan(&count)
		} else {
			scanErr = db.QueryRowContext(ctx, query, orgID).Scan(&count)
		}
		require.NoError(t, scanErr)
		require.Equal(t, want, count, query)
	}
}
