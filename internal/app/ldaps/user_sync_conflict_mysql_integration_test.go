package ldaps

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

	domain "github.com/guliangiam/guliangiam/internal/domain/ldaps"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformhttp "github.com/guliangiam/guliangiam/internal/platform/http"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestLDAPSyncEmailConflictRollsBack_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real LDAP directory sync evidence")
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
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'LDAP Sync Verify', 'active')`, orgID, "ldap-sync-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, mysqluow.New(db))
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
	conflictEmail := "ldap-sync-duplicate-" + suffix + "@example.test"
	ownerID := insertLDAPSyncUserMySQL(t, ctx, db, orgID, "owner-"+suffix, conflictEmail)
	existingID := insertLDAPSyncUserMySQL(t, ctx, db, orgID, "directory-"+suffix, "before-"+suffix+"@example.test")
	providerID := uuid.NewString()

	_, err = svc.upsertLDAPUser(tenantCtx, orgID, providerID, &domain.LDAPMappedUser{
		UUID: "directory-uuid-" + suffix, Username: "directory-" + suffix,
		DisplayName: "Directory User", Email: strings.ToUpper(conflictEmail),
	}, map[string]string{"directory-uuid-" + suffix: existingID})
	require.Error(t, err)
	classified := platformhttp.ClassifyError(err)
	require.Equal(t, apperrors.CodeConflict, classified.Code, "raw err=%+v classified=%+v", err, classified)
	require.Equal(t, "email_conflict", classified.Meta["reason"])
	var storedEmail string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT email FROM user_profiles WHERE user_id = ?`, existingID).Scan(&storedEmail))
	require.Equal(t, "before-"+suffix+"@example.test", storedEmail)
	require.Equal(t, 0, countLDAPSyncRowsMySQL(t, ctx, db, `SELECT COUNT(*) FROM records WHERE organization_id = ? AND resource_id = ? AND action = 'users.updated'`, orgID, existingID))
	require.Equal(t, 0, countLDAPSyncRowsMySQL(t, ctx, db, `SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND aggregate_id = ? AND event_type = 'user.updated'`, orgID, existingID))

	newUsername := "new-directory-" + suffix
	_, err = svc.upsertLDAPUser(tenantCtx, orgID, providerID, &domain.LDAPMappedUser{
		UUID: "new-directory-uuid-" + suffix, Username: newUsername,
		DisplayName: "New Directory User", Email: strings.ToUpper(conflictEmail),
	}, nil)
	require.Error(t, err)
	classified = platformhttp.ClassifyError(err)
	require.Equal(t, apperrors.CodeConflict, classified.Code, "create raw err=%+v classified=%+v", err, classified)
	require.Equal(t, "email_conflict", classified.Meta["reason"])
	require.Equal(t, 0, countLDAPSyncRowsMySQL(t, ctx, db, `SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, orgID, newUsername))
	require.Equal(t, 0, countLDAPSyncRowsMySQL(t, ctx, db, `SELECT COUNT(*) FROM records WHERE organization_id = ? AND action = 'users.created' AND resource_type = 'user'`, orgID))
	require.Equal(t, 0, countLDAPSyncRowsMySQL(t, ctx, db, `SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND event_type = 'user.created'`, orgID))
	require.Equal(t, 1, countLDAPSyncRowsMySQL(t, ctx, db, `SELECT COUNT(*) FROM users WHERE id = ?`, ownerID))
}

func insertLDAPSyncUserMySQL(t *testing.T, ctx context.Context, db *sql.DB, orgID, username, email string) string {
	t.Helper()
	id := uuid.NewString()
	_, err := db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, id, orgID, username)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO user_profiles (user_id, email, properties) VALUES (?, ?, JSON_OBJECT())`, id, email)
	require.NoError(t, err)
	return id
}

func countLDAPSyncRowsMySQL(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var count int
	require.NoError(t, db.QueryRowContext(ctx, query, args...).Scan(&count))
	return count
}
