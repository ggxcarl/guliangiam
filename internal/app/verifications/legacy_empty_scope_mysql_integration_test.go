package verifications

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestLegacyEmptyScopeConsume_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real embedded UoW evidence")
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
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID, id := uuid.NewString(), uuid.NewString()
	recipient := "legacy-empty-" + id[:8] + "@example.test"
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Legacy Empty Scope Verify', 'active')`, orgID, "legacy-"+id[:8])
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM verifications WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	now := time.Now().UTC()
	_, err = db.ExecContext(ctx, `INSERT INTO verifications
		(id, organization_id, type, purpose, recipient, code, status, expires_at, created_at)
		VALUES (?, ?, 'email', 'general', ?, '246810', 'pending', ?, ?)`, id, orgID, recipient, now.Add(10*time.Minute), now)
	require.NoError(t, err)

	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, mysqluow.New(db))
	svc.pepper = func() ([]byte, error) { return []byte("isolated-legacy-test-pepper"), nil }
	require.NoError(t, svc.ConsumeVerificationCode(ctx, VerificationTypeEmail, recipient, "246810"))
	require.Error(t, svc.ConsumeVerificationCode(ctx, VerificationTypeEmail, recipient, "246810"))
	var status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM verifications WHERE id = ?`, id).Scan(&status))
	require.Equal(t, "consumed", status)
}
