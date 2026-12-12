package organizations_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	apporganizations "github.com/guliangiam/guliangiam/internal/app/organizations"
	postgresorganizations "github.com/guliangiam/guliangiam/internal/infra/postgres/organizations"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestParentMoveConcurrentSwapCannotCreateCyclePostgres(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL parent-move concurrency evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing parent-move test: POSTGRES_TEST_DSN database name must contain _verify")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))
	var currentDB string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&currentDB))
	require.Contains(t, currentDB, "_verify")

	adminCtx := tenantctx.System(ctx)
	rootID := uuid.NewString()
	aID := uuid.NewString()
	bID := uuid.NewString()
	for index, id := range []string{rootID, aID, bID} {
		var parent any
		if index > 0 {
			parent = rootID
		}
		_, err := pool.Exec(adminCtx, `
INSERT INTO guliangiam.organizations (id, parent_id, slug, display_name, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, $3, $4, 'active', NOW(), NOW(), 1)`,
			id, parent, "parent-move-"+id, "parent-move-"+id)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(tenantctx.System(context.Background()),
			"DELETE FROM guliangiam.organizations WHERE id = ANY($1::uuid[])",
			[]string{aID, bID, rootID})
	})

	svc := apporganizations.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, postgresuow.New(pool, pool))
	svc.PolicyInheritance = postgresorganizations.NewRepository(pool, pool)
	move := func(ctx context.Context, id, newParent string) error {
		return svc.PatchOrganization(tenantctx.WithTenantScope(ctx, id, "", tenantctx.TenantFilterStrict),
			apporganizations.PatchOrganizationCommand{ID: id, ParentID: &newParent})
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

	successes, rejections := 0, 0
	for _, moveErr := range errs {
		if moveErr == nil {
			successes++
			continue
		}
		appErr := apperrors.FromError(moveErr)
		require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code, "cycle rejection: %v", moveErr)
		rejections++
	}
	require.Equal(t, 1, successes, "exactly one remount may commit: %v", errs)
	require.Equal(t, 1, rejections, "the stale second parent chain must be rejected")

	var parentA, parentB string
	require.NoError(t, pool.QueryRow(adminCtx,
		"SELECT COALESCE(parent_id::text, '') FROM guliangiam.organizations WHERE id=$1::uuid", aID).Scan(&parentA))
	require.NoError(t, pool.QueryRow(adminCtx,
		"SELECT COALESCE(parent_id::text, '') FROM guliangiam.organizations WHERE id=$1::uuid", bID).Scan(&parentB))
	require.False(t, parentA == bID && parentB == aID, "cycle committed: a.parent=%s b.parent=%s", parentA, parentB)
}

func TestParentMoveScopeAndSameRootMatrixPostgres(t *testing.T) {
	dsn := requireVerifyPostgresDSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))

	adminCtx := tenantctx.System(ctx)
	rootID := insertParentMoveOrg(t, ctx, pool, adminCtx, "", "root")
	childID := insertParentMoveOrg(t, ctx, pool, adminCtx, rootID, "child")
	siblingID := insertParentMoveOrg(t, ctx, pool, adminCtx, rootID, "sibling")
	foreignRootID := insertParentMoveOrg(t, ctx, pool, adminCtx, "", "foreign")
	foreignChildID := insertParentMoveOrg(t, ctx, pool, adminCtx, foreignRootID, "foreign-child")
	t.Cleanup(func() {
		_, _ = pool.Exec(tenantctx.System(context.Background()),
			"DELETE FROM guliangiam.organizations WHERE id = ANY($1::uuid[])",
			[]string{childID, siblingID, foreignChildID, rootID, foreignRootID})
	})

	svc := newParentMoveServicePG(pool)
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
	require.NoError(t, pool.QueryRow(adminCtx,
		"SELECT parent_id::text FROM guliangiam.organizations WHERE id=$1::uuid", childID).Scan(&persistedParent))
	require.Equal(t, siblingID, persistedParent)

	foreignParent := foreignChildID
	err = svc.PatchOrganization(memberCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &foreignParent,
	})
	requireParentNotFound(t, err)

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
	require.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
	require.Equal(t, "parent_not_found", apperrors.FromError(err).Meta["reason"])

	_, err = svc.CreateOrganization(memberCtx, apporganizations.CreateOrganizationCommand{
		Slug: "tenant-create-" + childID, DisplayName: "tenant create", Status: "active", ParentID: rootID,
	})
	require.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
}

func TestParentMoveNonSuperuserRLSPostgres(t *testing.T) {
	adminDSN := requireVerifyPostgresDSN(t)
	appDSN := strings.TrimSpace(os.Getenv("POSTGRES_APP_TEST_DSN"))
	if appDSN == "" {
		t.Skip("POSTGRES_APP_TEST_DSN is required for non-superuser parent-move RLS evidence")
	}
	if !strings.Contains(appDSN, "_verify") {
		t.Skip("refusing non-superuser parent-move test: app DSN database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	adminPool, err := pgxpool.New(ctx, adminDSN)
	require.NoError(t, err)
	t.Cleanup(adminPool.Close)
	appPool, err := pgxpool.New(ctx, appDSN)
	require.NoError(t, err)
	t.Cleanup(appPool.Close)
	require.NoError(t, appPool.Ping(ctx))

	adminCtx := tenantctx.System(ctx)
	rootID := insertParentMoveOrg(t, ctx, adminPool, adminCtx, "", "rls-root")
	childID := insertParentMoveOrg(t, ctx, adminPool, adminCtx, rootID, "rls-child")
	siblingID := insertParentMoveOrg(t, ctx, adminPool, adminCtx, rootID, "rls-sibling")
	foreignRootID := insertParentMoveOrg(t, ctx, adminPool, adminCtx, "", "rls-foreign")
	foreignChildID := insertParentMoveOrg(t, ctx, adminPool, adminCtx, foreignRootID, "rls-foreign-child")
	lockedRootID := insertParentMoveOrg(t, ctx, adminPool, adminCtx, "", "rls-locked-root")
	lockedChildID := insertParentMoveOrg(t, ctx, adminPool, adminCtx, lockedRootID, "rls-locked-child")
	_, err = adminPool.Exec(adminCtx, `INSERT INTO guliangiam.organization_policy_inheritance
(id, organization_id, policy_key, mode, source_organization_id, created_at, updated_at, revision)
VALUES (gen_random_uuid(), $1::uuid, 'mfaItems', 'lock', $1::uuid, NOW(), NOW(), 1)`, lockedRootID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(),
			"DELETE FROM guliangiam.organization_policy_inheritance WHERE organization_id=$1::uuid", lockedRootID)
		_, _ = adminPool.Exec(tenantctx.System(context.Background()),
			"DELETE FROM guliangiam.organizations WHERE id = ANY($1::uuid[])",
			[]string{childID, siblingID, foreignChildID, lockedChildID, rootID, foreignRootID, lockedRootID})
	})

	// Request UoW uses the non-superuser role. Policy reads use a separate
	// system pool, matching production's narrow ancestor/topology reader.
	svc := apporganizations.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, postgresuow.New(appPool, appPool))
	svc.PolicyInheritance = postgresorganizations.NewRepository(adminPool, adminPool)
	memberCtx := tenantctx.WithTenantScope(ctx, childID, "", tenantctx.TenantFilterStrict)
	constraints, err := svc.GetParentMoveConstraints(memberCtx, childID)
	require.NoError(t, err)
	require.Equal(t, rootID, constraints.RootOrganizationID)
	require.Len(t, constraints.TreeOrganizations, 3)
	newParent := siblingID
	require.NoError(t, svc.PatchOrganization(memberCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &newParent,
	}))
	foreignParent := foreignChildID
	err = svc.PatchOrganization(memberCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &foreignParent,
	})
	requireParentNotFound(t, err)
	emptyParent := ""
	err = svc.PatchOrganization(memberCtx, apporganizations.PatchOrganizationCommand{
		ID: childID, ParentID: &emptyParent,
	})
	require.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)

	lockedCtx := tenantctx.WithTenantScope(ctx, lockedChildID, "", tenantctx.TenantFilterStrict)
	constraints, err = svc.GetParentMoveConstraints(lockedCtx, lockedChildID)
	require.NoError(t, err)
	require.True(t, constraints.ParentChangeLocked)
	require.Contains(t, constraints.LockedPolicyKeys, "mfaItems")
	err = svc.PatchOrganization(lockedCtx, apporganizations.PatchOrganizationCommand{
		ID: lockedChildID, ParentID: &rootID,
	})
	require.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
	require.Equal(t, "parent_change_locked", apperrors.FromError(err).Meta["reason"])

	_, err = svc.CreateOrganization(memberCtx, apporganizations.CreateOrganizationCommand{
		Slug: "rls-tenant-create-" + childID, DisplayName: "tenant create", Status: "active", ParentID: rootID,
	})
	require.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
}

func requireVerifyPostgresDSN(t *testing.T) string {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL parent-move evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing parent-move test: POSTGRES_TEST_DSN database name must contain _verify")
	}
	return dsn
}

func newParentMoveServicePG(pool *pgxpool.Pool) apporganizations.Service {
	svc := apporganizations.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, postgresuow.New(pool, pool))
	svc.PolicyInheritance = postgresorganizations.NewRepository(pool, pool)
	return svc
}

func insertParentMoveOrg(t *testing.T, ctx context.Context, pool *pgxpool.Pool, adminCtx context.Context, parentID, label string) string {
	t.Helper()
	id := uuid.NewString()
	var parent any
	if parentID != "" {
		parent = parentID
	}
	_, err := pool.Exec(adminCtx, `
INSERT INTO guliangiam.organizations (id, parent_id, slug, display_name, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, $3, $4, 'active', NOW(), NOW(), 1)`,
		id, parent, "parent-move-"+label+"-"+id, "parent-move-"+label)
	require.NoError(t, err)
	return id
}

func requireParentNotFound(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	require.Equal(t, "parent_not_found", appErr.Meta["reason"])
}
