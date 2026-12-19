//go:build integration

package verifications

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
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	tenantctx "github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestMfaSetupCodeConcurrentConsume_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real MFA concurrency evidence")
	}
	t.Setenv("ENCRYPTION_KEY_CURRENT", "BX1Ab1Jz6cRDESuWCleZWGRv7RHQRAf0sqikOVcVzkg=")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify")

	orgID, userID, codeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := orgID[:8]
	recipient := "mfa-concurrent-" + suffix + "@example.test"
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, 'MFA Concurrent Verify', 'active')`, orgID, "mfa-"+suffix)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, user_type, status) VALUES ($1, $2, $3, 'human', 'active')`, userID, orgID, "mfa-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.verifications WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})
	now := time.Now().UTC()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.verifications
		(id, organization_id, type, purpose, user_id, recipient, code, status, expires_at, created_at)
		VALUES ($1, $2, 'email', 'mfa_setup', $3, $4, '135790', 'pending', $5, $6)`,
		codeID, orgID, userID, recipient, now.Add(10*time.Minute), now)
	require.NoError(t, err)

	uow := postgresuow.New(pool)
	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, uow)
	svc.RateLimiter = nil
	svc.pepper = func() ([]byte, error) { return []byte("isolated-mfa-test-pepper"), nil }
	svc.WithOrganizationTransaction = func(ctx context.Context, orgID string, fn func(context.Context, appuow.AuthUoW) error) error {
		tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
		return uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
			return fn(txCtx, tx)
		})
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- svc.ConsumeMfaCode(ctx, orgID, VerificationTypeEmail, recipient, "135790", userID)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	successes, failures := 0, 0
	for err := range errs {
		if err == nil {
			successes++
		} else {
			failures++
		}
	}
	require.Equal(t, 1, successes, "exactly one MFA enrollment may claim the code")
	require.Equal(t, 1, failures)
	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM guliangiam.verifications WHERE id = $1`, codeID).Scan(&status))
	require.Equal(t, "consumed", status)
}
