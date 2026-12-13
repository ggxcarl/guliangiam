package casbin

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	roleinfra "github.com/guliangiam/guliangiam/internal/infra/postgres/roles"
	userinfra "github.com/guliangiam/guliangiam/internal/infra/postgres/users"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

const roleCleanupTestModel = `[request_definition]
r = sub, dom, obj, act
[policy_definition]
p = sub, dom, obj, act
[role_definition]
g = _, _, _
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = g(r.sub, p.sub, r.dom) && r.dom == p.dom && r.obj == p.obj && r.act == p.act`

func TestIntegration_CleanupDeletedRoleGroupings(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL role-cleanup evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.Contains(database, "verify")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}

	var enforcerID, orgID, orgSlug string
	require.NoError(t, pool.QueryRow(ctx, `
SELECT e.id::text, o.id::text, o.slug
FROM guliangiam.enforcers e
JOIN guliangiam.organizations o ON o.id = e.organization_id
WHERE e.is_enabled = true AND o.deleted_at IS NULL
ORDER BY e.created_at LIMIT 1`).Scan(&enforcerID, &orgID, &orgSlug))

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	roleID := uuid.NewString()
	roleName := "deleted-role-" + suffix
	username := "deleted-user-" + suffix
	otherRole := "other-role-" + suffix
	resource := "role-cleanup-resource-" + suffix
	otherResource := "role-cleanup-other-resource-" + suffix
	ruleIDs := make([]string, 0, 6)
	insert := func(ptype string, values [6]string) {
		t.Helper()
		id := uuid.NewString()
		ruleIDs = append(ruleIDs, id)
		_, err := pool.Exec(ctx, `
INSERT INTO guliangiam.casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3, v4, v5)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			id, enforcerID, ptype, values[0], values[1], values[2], values[3], values[4], values[5])
		require.NoError(t, err)
	}
	insert("p", [6]string{roleName, orgSlug, resource, "read"})
	insert("g", [6]string{username, roleName, orgSlug})
	insert("g", [6]string{"legacy-child-" + suffix, roleID, orgSlug})
	insert("g", [6]string{roleID, "legacy-parent-" + suffix, orgSlug})
	insert("g", [6]string{username, otherRole, orgSlug})
	insert("p", [6]string{otherRole, orgSlug, otherResource, "read"})
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.casbin_rules WHERE id::text = ANY($1::text[])`, ruleIDs)
	})

	roleRepo := roleinfra.NewRepository(pool)
	reusedRoleID := uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.roles WHERE id = $1`, reusedRoleID)
	})
	_, err = pool.Exec(ctx, `
INSERT INTO guliangiam.roles (id, organization_id, name, display_name, is_enabled)
VALUES ($1, $2, $3, 'reuse-check', true)`, reusedRoleID, orgID, roleName)
	require.NoError(t, err)
	exists, err := roleRepo.ExistsByNameForOrganization(ctx, orgID, roleName)
	require.NoError(t, err)
	require.True(t, exists, "worker must detect a recreated role name and skip name cleanup")
	_, err = pool.Exec(ctx, `DELETE FROM guliangiam.roles WHERE id = $1`, reusedRoleID)
	require.NoError(t, err)
	exists, err = roleRepo.ExistsByNameForOrganization(ctx, orgID, roleName)
	require.NoError(t, err)
	require.False(t, exists)
	mgr := NewManager(NewAdapter(pool))
	allowed, err := mgr.Enforce(ctx, enforcerID, roleCleanupTestModel, username, orgSlug, resource, "read")
	require.NoError(t, err)
	require.True(t, allowed)

	store := NewAdapter(pool).WithEnforcerID(enforcerID)
	require.NoError(t, store.RemoveDeletedRoleGroupings(ctx, enforcerID, roleID, roleName))
	require.NoError(t, store.RemoveDeletedRoleGroupings(ctx, enforcerID, roleID, roleName), "cleanup must be idempotent")

	var remainingUserRole, remainingIDEdges, otherEdges, rolePolicies int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.casbin_rules WHERE enforcer_id=$1 AND ptype='g' AND v0=$2 AND v1=$3`, enforcerID, username, roleName).Scan(&remainingUserRole))
	require.Zero(t, remainingUserRole)
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.casbin_rules WHERE enforcer_id=$1 AND ptype='g' AND (v0=$2 OR v1=$2)`, enforcerID, roleID).Scan(&remainingIDEdges))
	require.Zero(t, remainingIDEdges)
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.casbin_rules WHERE enforcer_id=$1 AND ptype='g' AND v0=$2 AND v1=$3`, enforcerID, username, otherRole).Scan(&otherEdges))
	require.Equal(t, 1, otherEdges)
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.casbin_rules WHERE enforcer_id=$1 AND ptype='p' AND v0=$2`, enforcerID, roleName).Scan(&rolePolicies))
	require.Equal(t, 1, rolePolicies, "p policies are intentionally not deleted by grouping cleanup")

	mgr.Invalidate(enforcerID)
	mgr.InvalidateAll()
	allowed, err = mgr.Enforce(ctx, enforcerID, roleCleanupTestModel, username, orgSlug, resource, "read")
	require.NoError(t, err)
	require.False(t, allowed, "deleted role grouping must no longer grant access")
	allowed, err = mgr.Enforce(ctx, enforcerID, roleCleanupTestModel, username, orgSlug, otherResource, "read")
	require.NoError(t, err)
	require.True(t, allowed, "unrelated role grouping must remain effective")

	// Simulate the create-time stale edge cleanup on a fresh rule owned by
	// this test after the terminal-delete assertions have completed.
	insert("g", [6]string{username, roleName, orgSlug})
	require.NoError(t, roleRepo.DeleteStaleRoleNameGroupings(ctx, orgID, roleName))
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM guliangiam.casbin_rules WHERE enforcer_id=$1 AND ptype='g' AND v1=$2`, enforcerID, roleName).Scan(&remainingUserRole))
	require.Zero(t, remainingUserRole)

	// Exercise the same read/replace sequence as the enable/disable outbox
	// worker against real role enabled predicates and Casbin enforcement.
	userID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1,$2,$3)`, userID, orgID, username)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.roles (id, organization_id, name, display_name, is_enabled) VALUES ($1,$2,$3,'toggle',true)`, roleID, orgID, roleName)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_role_bindings (user_id, role_id) VALUES ($1,$2)`, userID, roleID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.user_role_bindings WHERE user_id=$1 AND role_id=$2`, userID, roleID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.roles WHERE id=$1`, roleID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE id=$1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.casbin_rules WHERE enforcer_id=$1 AND ptype='g' AND v0=$2`, enforcerID, username)
	})
	users := userinfra.NewRepository(pool)
	syncRoles := func() {
		names, listErr := users.ListRoleNames(ctx, userID)
		require.NoError(t, listErr)
		require.NoError(t, store.ReplaceUserGroupings(ctx, username, orgSlug, names))
		mgr.Invalidate(enforcerID)
		mgr.InvalidateAll()
	}
	syncRoles()
	allowed, err = mgr.Enforce(ctx, enforcerID, roleCleanupTestModel, username, orgSlug, resource, "read")
	require.NoError(t, err)
	require.True(t, allowed, "enabled binding must grant before disable")
	_, err = pool.Exec(ctx, `UPDATE guliangiam.roles SET is_enabled=false WHERE id=$1`, roleID)
	require.NoError(t, err)
	syncRoles()
	allowed, err = mgr.Enforce(ctx, enforcerID, roleCleanupTestModel, username, orgSlug, resource, "read")
	require.NoError(t, err)
	require.False(t, allowed, "disabled role must be removed by projection")
	_, err = pool.Exec(ctx, `UPDATE guliangiam.roles SET is_enabled=true WHERE id=$1`, roleID)
	require.NoError(t, err)
	syncRoles()
	allowed, err = mgr.Enforce(ctx, enforcerID, roleCleanupTestModel, username, orgSlug, resource, "read")
	require.NoError(t, err)
	require.True(t, allowed, "re-enabled role must restore the binding projection")
}
