//go:build integration

package ldaps

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/ldaps"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformhttp "github.com/guliangiam/guliangiam/internal/platform/http"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestLDAPSyncEmailConflictRollsBack_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real LDAP directory sync evidence")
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
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, 'LDAP Sync Verify', 'active')`, orgID, "ldap-sync-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})

	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, postgresuow.New(pool))
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
	conflictEmail := "ldap-sync-duplicate-" + suffix + "@example.test"
	ownerID := insertLDAPSyncUserPG(t, ctx, pool, orgID, "owner-"+suffix, conflictEmail)
	existingID := insertLDAPSyncUserPG(t, ctx, pool, orgID, "directory-"+suffix, "before-"+suffix+"@example.test")
	providerID := uuid.NewString()

	_, err = svc.upsertLDAPUser(tenantCtx, orgID, providerID, &domain.LDAPMappedUser{
		UUID: "directory-uuid-" + suffix, Username: "directory-" + suffix,
		DisplayName: "Directory User", Email: strings.ToUpper(conflictEmail),
	}, map[string]string{"directory-uuid-" + suffix: existingID})
	require.Error(t, err)
	classified := platformhttp.ClassifyError(err)
	require.Equal(t, apperrors.CodeConflict, classified.Code)
	require.Equal(t, "email_conflict", classified.Meta["reason"])
	var storedEmail string
	require.NoError(t, pool.QueryRow(ctx, `SELECT email FROM guliangiam.user_profiles WHERE user_id = $1`, existingID).Scan(&storedEmail))
	require.Equal(t, "before-"+suffix+"@example.test", storedEmail)
	require.Equal(t, 0, countLDAPSyncRowsPG(t, ctx, pool, `SELECT count(*) FROM guliangiam.records WHERE organization_id = $1 AND resource_id = $2 AND action = 'users.updated'`, orgID, existingID))
	require.Equal(t, 0, countLDAPSyncRowsPG(t, ctx, pool, `SELECT count(*) FROM guliangiam.outbox WHERE organization_id = $1 AND aggregate_id = $2 AND event_type = 'user.updated'`, orgID, existingID))

	newUsername := "new-directory-" + suffix
	_, err = svc.upsertLDAPUser(tenantCtx, orgID, providerID, &domain.LDAPMappedUser{
		UUID: "new-directory-uuid-" + suffix, Username: newUsername,
		DisplayName: "New Directory User", Email: strings.ToUpper(conflictEmail),
	}, nil)
	require.Error(t, err)
	classified = platformhttp.ClassifyError(err)
	require.Equal(t, apperrors.CodeConflict, classified.Code)
	require.Equal(t, "email_conflict", classified.Meta["reason"])
	require.Equal(t, 0, countLDAPSyncRowsPG(t, ctx, pool, `SELECT count(*) FROM guliangiam.users WHERE organization_id = $1 AND username = $2`, orgID, newUsername))
	require.Equal(t, 0, countLDAPSyncRowsPG(t, ctx, pool, `SELECT count(*) FROM guliangiam.records WHERE organization_id = $1 AND action = 'users.created' AND resource_type = 'user'`, orgID))
	require.Equal(t, 0, countLDAPSyncRowsPG(t, ctx, pool, `SELECT count(*) FROM guliangiam.outbox WHERE organization_id = $1 AND event_type = 'user.created'`, orgID))
	require.Equal(t, 1, countLDAPSyncRowsPG(t, ctx, pool, `SELECT count(*) FROM guliangiam.users WHERE id = $1`, ownerID))
}

func insertLDAPSyncUserPG(t *testing.T, ctx context.Context, pool *pgxpool.Pool, orgID, username, email string) string {
	t.Helper()
	id := uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, user_type, status) VALUES ($1, $2, $3, 'human', 'active')`, id, orgID, username)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, properties) VALUES ($1, $2, '{}'::jsonb)`, id, email)
	require.NoError(t, err)
	return id
}

func countLDAPSyncRowsPG(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var count int
	require.NoError(t, pool.QueryRow(ctx, query, args...).Scan(&count))
	return count
}
