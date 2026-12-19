package casbin

import (
	"context"
	"strings"
	"testing"

	casbinv3 "github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/google/uuid"
	roleinfra "github.com/guliangiam/guliangiam/internal/infra/mysql/roles"
	"github.com/stretchr/testify/require"
)

const mysqlRoleCleanupModel = `[request_definition]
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
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.Contains(database, "verify")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}
	orgID, enforcerID := insertIntegrationEnforcer(t, db)
	t.Cleanup(func() { cleanupIntegration(t, db, orgID) })

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	roleID := uuid.NewString()
	roleName := "deleted-role-" + suffix
	username := "deleted-user-" + suffix
	otherRole := "other-role-" + suffix
	resource := "cleanup-resource-" + suffix
	otherResource := "cleanup-other-" + suffix
	rows := []struct {
		ptype string
		v0    string
		v1    string
		v2    string
		v3    string
	}{
		{"p", roleName, "built-in", resource, "read"},
		{"g", username, roleName, "built-in", ""},
		{"g", "legacy-child-" + suffix, roleID, "built-in", ""},
		{"g", roleID, "legacy-parent-" + suffix, "built-in", ""},
		{"g", username, otherRole, "built-in", ""},
		{"p", otherRole, "built-in", otherResource, "read"},
	}
	for _, row := range rows {
		_, err := db.ExecContext(ctx, `
INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3, v4, v5)
VALUES (?, ?, ?, ?, ?, ?, ?, '', '')`, uuid.NewString(), enforcerID, row.ptype, row.v0, row.v1, row.v2, row.v3)
		require.NoError(t, err)
	}

	store := Store{db: db, enforcerID: enforcerID}
	enforce := func(target string) bool {
		t.Helper()
		model, modelErr := casbinmodel.NewModelFromString(mysqlRoleCleanupModel)
		require.NoError(t, modelErr)
		enforcer, modelErr := casbinv3.NewEnforcer(model, store)
		require.NoError(t, modelErr)
		allowed, enforceErr := enforcer.Enforce(username, "built-in", target, "read")
		require.NoError(t, enforceErr)
		return allowed
	}
	require.True(t, enforce(resource))
	require.NoError(t, store.RemoveDeletedRoleGroupings(ctx, enforcerID, roleID, roleName))
	require.NoError(t, store.RemoveDeletedRoleGroupings(ctx, enforcerID, roleID, roleName))

	var userEdges, idEdges, otherEdges, policies int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM casbin_rules WHERE enforcer_id=? AND ptype='g' AND v0=? AND v1=?`, enforcerID, username, roleName).Scan(&userEdges))
	require.Zero(t, userEdges)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM casbin_rules WHERE enforcer_id=? AND ptype='g' AND (v0=? OR v1=?)`, enforcerID, roleID, roleID).Scan(&idEdges))
	require.Zero(t, idEdges)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM casbin_rules WHERE enforcer_id=? AND ptype='g' AND v0=? AND v1=?`, enforcerID, username, otherRole).Scan(&otherEdges))
	require.Equal(t, 1, otherEdges)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM casbin_rules WHERE enforcer_id=? AND ptype='p' AND v0=?`, enforcerID, roleName).Scan(&policies))
	require.Equal(t, 1, policies)

	require.False(t, enforce(resource))
	require.True(t, enforce(otherResource))

	_, err := db.ExecContext(ctx, `
INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3, v4, v5)
VALUES (?, ?, 'g', ?, ?, 'built-in', '', '', '')`, uuid.NewString(), enforcerID, username, roleName)
	require.NoError(t, err)
	roleRepo := roleinfra.NewRepository(db)
	require.NoError(t, roleRepo.DeleteStaleRoleNameGroupings(ctx, orgID, roleName))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM casbin_rules WHERE enforcer_id=? AND ptype='g' AND v1=?`, enforcerID, roleName).Scan(&userEdges))
	require.Zero(t, userEdges)
}
