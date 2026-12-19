package ldapsync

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

	"github.com/guliangiam/guliangiam/internal/domain/ldaps"
	mysqlusers "github.com/guliangiam/guliangiam/internal/infra/mysql/users"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
)

func TestCreateUserFromLDAPRealMySQLPersistsTimestamps(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real LDAP sync create evidence")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID, suffix := uuid.NewString(), uuid.NewString()[:8]
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'LDAP Sync Create Verify', 'active')`, orgID, "ldapsync-create-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	svc := NewService(nil, nil, mysqlusers.NewRepository(db))
	result := &ldaps.LdapSyncResult{}
	username := "ldapsync-" + suffix
	svc.createUserFromLDAP(ctx, &ldaps.Ldap{ID: "ldap-" + suffix, OrganizationID: orgID}, &ldapEntry{
		Username: username, DisplayName: "LDAP Sync", Email: username + "@example.test",
	}, result)
	require.Equal(t, 1, result.UsersCreated)
	require.Zero(t, result.UsersFailed)
	var createdAt, updatedAt time.Time
	var revision int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT created_at, updated_at, revision FROM users WHERE organization_id = ? AND username = ?`, orgID, username).Scan(&createdAt, &updatedAt, &revision))
	require.False(t, createdAt.IsZero())
	require.False(t, updatedAt.IsZero())
	require.Equal(t, int64(1), revision)
}
