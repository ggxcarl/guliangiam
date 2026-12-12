package organizations_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	apporganizations "github.com/guliangiam/guliangiam/internal/app/organizations"
	mysqlorganizations "github.com/guliangiam/guliangiam/internal/infra/mysql/organizations"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// TestParentMoveConcurrentSwapCannotCreateCycleMySQL drives two real app-level
// PATCH transactions. Both nodes initially share a root and each becomes the
// other's parent. The global transaction-scoped row lock makes the second
// validation observe the first commit and reject the would-be cycle.
func TestParentMoveConcurrentSwapCannotCreateCycleMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL parent-move concurrency evidence")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	require.NoError(t, err)
	if !strings.HasSuffix(cfg.DBName, "_verify") {
		t.Skipf("refusing parent-move test against %q; database name must end in _verify", cfg.DBName)
	}
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)

	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	db.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var currentDB string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&currentDB))
	require.Equal(t, cfg.DBName, currentDB)

	rootID := uuid.NewString()
	aID := uuid.NewString()
	bID := uuid.NewString()
	ids := []string{rootID, aID, bID}
	for index, id := range ids {
		parent := any(nil)
		if index > 0 {
			parent = rootID
		}
		_, err := db.ExecContext(ctx, `
INSERT INTO organizations (id, parent_id, slug, display_name, status, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, 'active', NOW(6), NOW(6), 1)`,
			id, parent, "parent-move-"+id, "parent-move-"+id)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		// Children first: the self-referencing FK is RESTRICT.
		_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id IN (?, ?, ?)", aID, bID, rootID)
	})

	svc := apporganizations.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, mysqluow.New(db))
	svc.PolicyInheritance = mysqlorganizations.NewRepository(db)
	move := func(ctx context.Context, id, newParent string) error {
		return svc.PatchOrganization(ctx, apporganizations.PatchOrganizationCommand{
			ID: id, ParentID: &newParent,
		})
	}
	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		errs[0] = move(ctx, aID, bID)
	}()
	go func() {
		defer wg.Done()
		<-start
		errs[1] = move(ctx, bID, aID)
	}()
	close(start)
	wg.Wait()

	successes := 0
	rejections := 0
	for _, moveErr := range errs {
		if moveErr == nil {
			successes++
			continue
		}
		appErr := apperrors.FromError(moveErr)
		require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code, "cycle rejection: %v", moveErr)
		rejections++
	}
	require.Equal(t, 1, successes, "exactly one remount may commit")
	require.Equal(t, 1, rejections, "the stale second parent chain must be rejected")

	parents := make(map[string]string, 2)
	var parentA, parentB string
	require.NoError(t, db.QueryRowContext(ctx,
		"SELECT COALESCE(parent_id, '') FROM organizations WHERE id = ?", aID).Scan(&parentA))
	require.NoError(t, db.QueryRowContext(ctx,
		"SELECT COALESCE(parent_id, '') FROM organizations WHERE id = ?", bID).Scan(&parentB))
	parents[aID], parents[bID] = parentA, parentB
	require.False(t, parents[aID] == bID && parents[bID] == aID, "cycle committed: %#v", parents)
}

func TestParentMoveScopeSameRootAndAncestorLockMySQL(t *testing.T) {
	dsn, db, ctx := openParentMoveMySQLVerifyDB(t)
	_ = dsn
	rootID := insertParentMoveOrgMySQL(t, ctx, db, "", "root")
	childID := insertParentMoveOrgMySQL(t, ctx, db, rootID, "child")
	siblingID := insertParentMoveOrgMySQL(t, ctx, db, rootID, "sibling")
	foreignRootID := insertParentMoveOrgMySQL(t, ctx, db, "", "foreign")
	foreignChildID := insertParentMoveOrgMySQL(t, ctx, db, foreignRootID, "foreign-child")
	lockedRootID := insertParentMoveOrgMySQL(t, ctx, db, "", "locked-root")
	lockedChildID := insertParentMoveOrgMySQL(t, ctx, db, lockedRootID, "locked-child")
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organization_policy_inheritance WHERE organization_id IN (?, ?)`, lockedRootID, lockedChildID)
		for _, id := range []string{childID, siblingID, foreignChildID, lockedChildID} {
			_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id=?", id)
		}
		for _, id := range []string{rootID, foreignRootID, lockedRootID} {
			_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id=?", id)
		}
	})

	svc := newParentMoveServiceMySQL(db)
	memberCtx := tenantctx.WithTenantScope(ctx, childID, "", tenantctx.TenantFilterStrict)
	constraints, err := svc.GetParentMoveConstraints(memberCtx, childID)
	require.NoError(t, err)
	require.Equal(t, rootID, constraints.RootOrganizationID)
	require.False(t, constraints.AllowCrossRoot)
	require.Len(t, constraints.TreeOrganizations, 3)

	newParent := siblingID
	require.NoError(t, svc.PatchOrganization(memberCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &newParent,
	}))
	var persistedParent string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT COALESCE(parent_id, '') FROM organizations WHERE id=?", childID).Scan(&persistedParent))
	require.Equal(t, siblingID, persistedParent)

	foreignParent := foreignChildID
	err = svc.PatchOrganization(memberCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &foreignParent,
	})
	requireParentNotFoundMySQL(t, err)

	targetedCtx := scopeauthorizer.WithAdminScope(memberCtx, scopeauthorizer.AdminScope{
		Class:         scopeauthorizer.AdminScopeClassTargeted,
		TargetTenants: []uuid.UUID{uuid.MustParse(childID)},
	})
	targetedCtx = scopeauthorizer.WithAuthorizedTargetTenant(targetedCtx, uuid.MustParse(childID))
	constraints, err = svc.GetParentMoveConstraints(targetedCtx, childID)
	require.NoError(t, err)
	require.True(t, constraints.ParentChangeRestricted)
	require.Empty(t, constraints.RootOrganizationID)
	require.Empty(t, constraints.TreeOrganizations)
	err = svc.PatchOrganization(targetedCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &rootID,
	})
	requireParentNotFoundMySQL(t, err)

	_, err = svc.CreateOrganization(memberCtx, apporganizations.CreateOrganizationCommand{
		Slug: "tenant-create-" + childID, DisplayName: "tenant create", Status: "active", ParentID: rootID,
	})
	require.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)

	// A lock declared by the old root must prevent moving its child elsewhere.
	_, err = db.ExecContext(ctx, `INSERT INTO organization_policy_inheritance
(id, organization_id, policy_key, mode, source_organization_id, created_at, updated_at, revision)
VALUES (?, ?, 'mfaItems', 'lock', ?, NOW(6), NOW(6), 1)`, uuid.NewString(), lockedRootID, lockedRootID)
	require.NoError(t, err)
	lockedMemberCtx := tenantctx.WithTenantScope(ctx, lockedChildID, "", tenantctx.TenantFilterStrict)
	constraints, err = svc.GetParentMoveConstraints(lockedMemberCtx, lockedChildID)
	require.NoError(t, err)
	require.True(t, constraints.ParentChangeLocked)
	require.Contains(t, constraints.LockedPolicyKeys, "mfaItems")
	err = svc.PatchOrganization(lockedMemberCtx, apporganizations.PatchOrganizationCommand{
		ID: lockedChildID, ParentID: &rootID,
	})
	require.Error(t, err)
	require.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
	require.Equal(t, "parent_change_locked", apperrors.FromError(err).Meta["reason"])

	// Clearing a child's parent would create a new root and is rejected for an
	// ordinary tenant. Platform/system operators retain cross-root and clear
	// capability, including moving a locked node for break-glass operations.
	emptyParent := ""
	err = svc.PatchOrganization(memberCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &emptyParent,
	})
	require.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
	platformCtx := tenantctx.System(ctx)
	require.NoError(t, svc.PatchOrganization(platformCtx, apporganizations.PatchOrganizationCommand{
		ID: lockedChildID, ParentID: &foreignRootID,
	}))
	require.NoError(t, svc.PatchOrganization(platformCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &emptyParent,
	}))
	require.NoError(t, db.QueryRowContext(ctx,
		"SELECT COALESCE(parent_id, '') FROM organizations WHERE id=?", childID).Scan(&persistedParent))
	require.Empty(t, persistedParent)
}

func openParentMoveMySQLVerifyDB(t *testing.T) (string, *sql.DB, context.Context) {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL parent-move evidence")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	require.NoError(t, err)
	if !strings.HasSuffix(cfg.DBName, "_verify") {
		t.Skipf("refusing parent-move test against %q; database name must end in _verify", cfg.DBName)
	}
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	db.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, db.PingContext(ctx))
	return dsn, db, ctx
}

func newParentMoveServiceMySQL(db *sql.DB) apporganizations.Service {
	svc := apporganizations.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, mysqluow.New(db))
	svc.PolicyInheritance = mysqlorganizations.NewRepository(db)
	return svc
}

func insertParentMoveOrgMySQL(t *testing.T, ctx context.Context, db *sql.DB, parentID, label string) string {
	t.Helper()
	id := uuid.NewString()
	var parent any
	if parentID != "" {
		parent = parentID
	}
	_, err := db.ExecContext(ctx, `
INSERT INTO organizations (id, parent_id, slug, display_name, status, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, 'active', NOW(6), NOW(6), 1)`,
		id, parent, "parent-move-"+label+"-"+id, "parent-move-"+label)
	require.NoError(t, err)
	return id
}

func requireParentNotFoundMySQL(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	require.Equal(t, "parent_not_found", appErr.Meta["reason"])
}
