//go:build integration

package users

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// TestRoleBindings_JITProvenanceIsProtected runs entirely inside one rolled
// back transaction. The caller must be a non-superuser role with tenant GUC
// set, matching production RLS rather than a superuser shortcut.
func TestRoleBindings_JITProvenanceIsProtected(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PG JIT binding evidence")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, pool.Ping(ctx))
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.Contains(database, "verify")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}
	var superuser, bypassRLS bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&superuser, &bypassRLS))
	if superuser || bypassRLS {
		t.Fatal("JIT binding evidence requires a non-superuser, non-BYPASSRLS role")
	}
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()

	orgID, userID := uuid.NewString(), uuid.NewString()
	ordinaryRole, jitRole, newRole := uuid.NewString(), uuid.NewString(), uuid.NewString()
	slug := "jit-bind-" + userID[:8]
	_, err = tx.Exec(ctx, "SELECT set_config('app.current_organization_id', $1, true)", orgID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1,$2,'JIT binding verify')`, orgID, slug)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1,$2,$3)`, userID, orgID, slug)
	require.NoError(t, err)
	for _, role := range []struct{ id, name string }{{ordinaryRole, "ordinary"}, {jitRole, "jit"}, {newRole, "new"}} {
		_, err = tx.Exec(ctx, `INSERT INTO guliangiam.roles (id, organization_id, name, display_name, is_enabled) VALUES ($1,$2,$3,$3,true)`, role.id, orgID, role.name+"-"+userID[:8])
		require.NoError(t, err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.user_role_bindings (user_id, role_id, source) VALUES ($1,$2,'manual'),($1,$3,'iga_jit')`, userID, ordinaryRole, jitRole)
	require.NoError(t, err)

	repo := NewRepository(tx)
	names, err := repo.ListRoleNames(ctx, userID)
	require.NoError(t, err)
	require.Len(t, names, 1, "JIT role must not enter ordinary role-name/permission projection")

	jitIDs, err := repo.ListJITRoleBindingIDs(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, []string{jitRole}, jitIDs)

	require.NoError(t, repo.ReplaceRoleBindings(ctx, userID, []domain.UserRoleBinding{{UserID: userID, RoleID: newRole}}))
	var source string
	require.NoError(t, tx.QueryRow(ctx, `SELECT source FROM guliangiam.user_role_bindings WHERE user_id=$1 AND role_id=$2`, userID, jitRole).Scan(&source))
	require.Equal(t, "iga_jit", source)
	var count int
	require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_role_bindings WHERE user_id=$1`, userID).Scan(&count))
	require.Equal(t, 2, count, "ordinary role replaced; JIT row preserved")

	require.NoError(t, repo.DeleteRoleBinding(ctx, userID, jitRole))
	require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_role_bindings WHERE user_id=$1 AND role_id=$2 AND source='iga_jit'`, userID, jitRole).Scan(&count))
	require.Equal(t, 1, count, "single-delete SQL must not remove a lifecycle-owned grant")
	require.True(t, strings.Contains(queryDeleteSingleUserRoleBinding, "source") && strings.Contains(queryDeleteSingleUserRoleBinding, "iga_jit"))
}
