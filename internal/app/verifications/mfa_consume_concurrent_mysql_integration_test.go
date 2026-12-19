package verifications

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
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestMfaSetupCodeConcurrentConsume_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MFA concurrency evidence")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	t.Setenv("ENCRYPTION_KEY_CURRENT", "BX1Ab1Jz6cRDESuWCleZWGRv7RHQRAf0sqikOVcVzkg=")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify")

	orgID, userID, codeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := orgID[:8]
	recipient := "mfa-concurrent-" + suffix + "@example.test"
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'MFA Concurrent Verify', 'active')`, orgID, "mfa-"+suffix)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, userID, orgID, "mfa-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM verifications WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	now := time.Now().UTC()
	_, err = db.ExecContext(ctx, `INSERT INTO verifications
		(id, organization_id, type, purpose, user_id, recipient, code, status, expires_at, created_at)
		VALUES (?, ?, 'email', 'mfa_setup', ?, ?, '135790', 'pending', ?, ?)`,
		codeID, orgID, userID, recipient, now.Add(10*time.Minute), now)
	require.NoError(t, err)

	uow := mysqluow.New(db)
	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, uow)
	svc.RateLimiter = nil
	svc.pepper = func() ([]byte, error) { return []byte("isolated-mfa-test-pepper"), nil }
	svc.WithOrganizationTransaction = func(ctx context.Context, orgID string, fn func(context.Context, appuow.AuthUoW) error) error {
		return uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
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
	require.Equal(t, 1, successes)
	require.Equal(t, 1, failures)
	var status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM verifications WHERE id = ?`, codeID).Scan(&status))
	require.Equal(t, "consumed", status)
}
