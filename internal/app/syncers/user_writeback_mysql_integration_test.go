package syncers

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

func TestUserWriteBackEmailConflictRollsBack_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real syncer provisioning evidence")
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

	orgID := uuid.NewString()
	suffix := orgID[:8]
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Syncer Provisioning Verify', 'active')`, orgID, "syncer-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	existingID := uuid.NewString()
	email := "syncer-duplicate-" + suffix + "@example.test"
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, existingID, orgID, "existing-"+suffix)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO user_profiles (user_id, email, properties) VALUES (?, ?, JSON_OBJECT())`, existingID, email)
	require.NoError(t, err)

	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, mysqluow.New(db))
	providerID := "syncer-" + suffix
	externalID := "external-" + suffix
	username := "new-" + suffix
	created, err := svc.createUserWriteBack(orgID)(ctx, providerID, externalID, map[string]any{
		"username": username, "displayName": "New Syncer User", "email": strings.ToUpper(email),
	})
	require.Error(t, err)
	require.False(t, created)

	var users, identities, profiles, records, outbox int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, orgID, username).Scan(&users))
	require.Zero(t, users)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE provider_id = ? AND subject = ?`, providerID, externalID).Scan(&identities))
	require.Zero(t, identities)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_profiles p JOIN users u ON u.id = p.user_id WHERE u.organization_id = ? AND u.username = ?`, orgID, username).Scan(&profiles))
	require.Zero(t, profiles)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM records WHERE organization_id = ? AND action = 'syncer.user.created'`, orgID).Scan(&records))
	require.Zero(t, records)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND event_type = 'syncer.user.created'`, orgID).Scan(&outbox))
	require.Zero(t, outbox)
}
