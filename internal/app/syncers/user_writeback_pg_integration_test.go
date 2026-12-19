//go:build integration

package syncers

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	tenantctx "github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestUserWriteBackEmailConflictRollsBack_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real syncer provisioning evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID := uuid.NewString()
	suffix := orgID[:8]
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, 'Syncer Provisioning Verify', 'active')`, orgID, "syncer-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})
	existingID := uuid.NewString()
	email := "syncer-duplicate-" + suffix + "@example.test"
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, user_type, status) VALUES ($1, $2, $3, 'human', 'active')`, existingID, orgID, "existing-"+suffix)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, properties) VALUES ($1, $2, '{}'::jsonb)`, existingID, email)
	require.NoError(t, err)

	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, postgresuow.New(pool))
	providerID := "syncer-" + suffix
	externalID := "external-" + suffix
	username := "new-" + suffix
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
	created, err := svc.createUserWriteBack(orgID)(tenantCtx, providerID, externalID, map[string]any{
		"username": username, "displayName": "New Syncer User", "email": strings.ToUpper(email),
	})
	require.Error(t, err)
	require.False(t, created)

	var users, identities, profiles, records, outbox int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.users WHERE organization_id = $1 AND username = $2`, orgID, username).Scan(&users))
	require.Zero(t, users)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE provider_id = $1 AND subject = $2`, providerID, externalID).Scan(&identities))
	require.Zero(t, identities)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_profiles p JOIN guliangiam.users u ON u.id = p.user_id WHERE u.organization_id = $1 AND u.username = $2`, orgID, username).Scan(&profiles))
	require.Zero(t, profiles)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.records WHERE organization_id = $1 AND action = 'syncer.user.created'`, orgID).Scan(&records))
	require.Zero(t, records, "audit must not survive a failed create")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.outbox WHERE organization_id = $1 AND event_type = 'syncer.user.created'`, orgID).Scan(&outbox))
	require.Zero(t, outbox)
}
