package users

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/stretchr/testify/require"
)

// TestIntegration_JITRoleBindingProvenance uses a single transaction and
// always rolls it back. The target must be an isolated verify/integration DB.
func TestIntegration_JITRoleBindingProvenance(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()

	orgID, userID := uuid.NewString(), uuid.NewString()
	ordinaryRole, jitRole, newRole := uuid.NewString(), uuid.NewString(), uuid.NewString()
	slug := "jit-bind-" + userID[:8]
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := tx.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'JIT binding verify', 'active')`, orgID, slug)
	exec(`INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, userID, orgID, slug)
	for _, role := range []struct{ id, name string }{{ordinaryRole, "ordinary"}, {jitRole, "jit"}, {newRole, "new"}} {
		exec(`INSERT INTO roles (id, organization_id, name, display_name, is_enabled) VALUES (?, ?, ?, ?, true)`, role.id, orgID, role.name+"-"+userID[:8], role.name)
	}
	exec(`INSERT INTO user_role_bindings (user_id, role_id, source) VALUES (?, ?, 'manual'), (?, ?, 'iga_jit')`, userID, ordinaryRole, userID, jitRole)

	repo := NewRepository(tx)
	names, err := repo.ListRoleNames(ctx, userID)
	require.NoError(t, err)
	require.Len(t, names, 1)
	jitIDs, err := repo.ListJITRoleBindingIDs(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, []string{jitRole}, jitIDs)
	allBindings, err := repo.ListRoleBindingsByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, allBindings, 2, "effective-permission snapshot must include both sources before JIT filtering")

	require.NoError(t, repo.ReplaceRoleBindings(ctx, userID, []domain.UserRoleBinding{{UserID: userID, RoleID: newRole}}))
	var source string
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT source FROM user_role_bindings WHERE user_id=? AND role_id=?`, userID, jitRole).Scan(&source))
	require.Equal(t, "iga_jit", source)
	var count int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT count(*) FROM user_role_bindings WHERE user_id=?`, userID).Scan(&count))
	require.Equal(t, 2, count)

	// MySQL has no optional single-link adapter; assert the same protected
	// DELETE predicate used by the PostgreSQL JML adapter through SQL shape
	// and execute it directly as the equivalent maintenance statement.
	_, err = tx.ExecContext(ctx, `DELETE FROM user_role_bindings WHERE user_id=? AND role_id=? AND COALESCE(source, 'manual') <> 'iga_jit'`, userID, jitRole)
	require.NoError(t, err)
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT count(*) FROM user_role_bindings WHERE user_id=? AND role_id=? AND source='iga_jit'`, userID, jitRole).Scan(&count))
	require.Equal(t, 1, count)
}
