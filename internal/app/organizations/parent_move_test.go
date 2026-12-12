package organizations

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

func parentMovePointer(value string) *string { return &value }

func newParentMoveService(t *testing.T, withLock bool) (Service, *testOrganizationRepository) {
	t.Helper()
	svc, repo := newTestService()
	repo.items["root"] = &orgdomain.Organization{ID: "root", Slug: "root"}
	repo.items["child"] = &orgdomain.Organization{ID: "child", Slug: "child", ParentID: "root", Revision: 1}
	repo.items["sibling"] = &orgdomain.Organization{ID: "sibling", Slug: "sibling", ParentID: "root"}
	repo.items["other-root"] = &orgdomain.Organization{ID: "other-root", Slug: "other-root"}
	repo.items["other-child"] = &orgdomain.Organization{ID: "other-child", Slug: "other-child", ParentID: "other-root"}

	rules := parentMoveRules{}
	if withLock {
		rules["root"] = []orgdomain.PolicyInheritanceRule{{PolicyKey: "mfaItems", Mode: orgdomain.PolicyModeLock}}
	}
	svc.PolicyInheritance = rules
	return svc, repo
}

type parentMoveRules map[string][]orgdomain.PolicyInheritanceRule

func (r parentMoveRules) ListPolicyInheritance(_ context.Context, id string) ([]orgdomain.PolicyInheritanceRule, error) {
	return r[id], nil
}

func memberParentMoveContext() context.Context {
	return tenantctx.WithTenantScope(context.Background(), "child", "", tenantctx.TenantFilterStrict)
}

func TestPatchOrganizationParentMoveAllowsSameTree(t *testing.T) {
	svc, repo := newParentMoveService(t, false)
	err := svc.PatchOrganization(memberParentMoveContext(), PatchOrganizationCommand{
		ID: "child", ParentID: parentMovePointer("sibling"),
	})
	require.NoError(t, err)
	assert.Equal(t, "sibling", repo.items["child"].ParentID)
}

func TestPatchOrganizationParentMoveRejectsCrossRootAndInvisibleParent(t *testing.T) {
	for _, parentID := range []string{"other-child", "missing-foreign-parent"} {
		t.Run(parentID, func(t *testing.T) {
			svc, repo := newParentMoveService(t, false)
			err := svc.PatchOrganization(memberParentMoveContext(), PatchOrganizationCommand{
				ID: "child", ParentID: parentMovePointer(parentID),
			})
			require.Error(t, err)
			assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
			assert.Equal(t, "root", repo.items["child"].ParentID)
		})
	}
}

func TestPatchOrganizationParentMoveLockedAncestorCannotDetach(t *testing.T) {
	svc, repo := newParentMoveService(t, true)
	for _, parentID := range []string{"", "sibling"} {
		err := svc.PatchOrganization(memberParentMoveContext(), PatchOrganizationCommand{
			ID: "child", ParentID: parentMovePointer(parentID),
		})
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
		assert.Equal(t, "parent_change_locked", apperrors.FromError(err).Meta["reason"])
	}
	assert.Equal(t, "root", repo.items["child"].ParentID)

	constraints, err := svc.GetParentMoveConstraints(memberParentMoveContext(), "child")
	require.NoError(t, err)
	assert.True(t, constraints.ParentChangeLocked)
	assert.Equal(t, "root", constraints.RootOrganizationID)
	assert.Contains(t, constraints.LockedPolicyKeys, "mfaItems")
}

func TestPatchOrganizationUnchangedParentSkipsMoveAuthorization(t *testing.T) {
	svc, repo := newParentMoveService(t, true)
	err := svc.PatchOrganization(memberParentMoveContext(), PatchOrganizationCommand{
		ID: "child", ParentID: parentMovePointer("root"), DisplayName: parentMovePointer("New name"),
	})
	require.NoError(t, err, "saving the same parent with another field must not be treated as a move")
	assert.Equal(t, "New name", repo.items["child"].DisplayName)
	assert.Equal(t, 1, repo.lockCalls, "parentId-bearing writes must lock before the current-parent read")
}

func TestPatchOrganizationPlatformCanMoveAcrossRoots(t *testing.T) {
	svc, repo := newParentMoveService(t, true)
	ctx := tenantctx.System(context.Background())
	err := svc.PatchOrganization(ctx, PatchOrganizationCommand{
		ID: "child", ParentID: parentMovePointer("other-child"),
	})
	require.NoError(t, err, "platform/system operators retain cross-root operational authority")
	assert.Equal(t, "other-child", repo.items["child"].ParentID)
}

func targetedParentMoveContext(targetID string, allowed ...string) context.Context {
	targets := []uuid.UUID{uuid.MustParse(targetID)}
	for _, id := range allowed {
		targets = append(targets, uuid.MustParse(id))
	}
	ctx := scopeauthorizer.WithAdminScope(context.Background(), scopeauthorizer.AdminScope{
		Class: scopeauthorizer.AdminScopeClassTargeted, TargetTenants: targets,
	})
	ctx = scopeauthorizer.WithAuthorizedTargetTenant(ctx, uuid.MustParse(targetID))
	// Cross is the mode injected only after ScopeAuthorizer allows this exact
	// target. It must not be mistaken for an all-tenant platform bypass.
	return tenantctx.WithTenantScope(ctx, targetID, "", tenantctx.TenantFilterCross)
}

func TestTargetedAdminParentMoveCannotUseUncoveredSiblingOrTopology(t *testing.T) {
	const (
		rootID    = "00000000-0000-7000-8000-000000000001"
		childID   = "00000000-0000-7000-8000-000000000002"
		siblingID = "00000000-0000-7000-8000-000000000003"
	)
	svc, repo := newParentMoveService(t, false)
	for id, parent := range map[string]string{rootID: "", childID: rootID, siblingID: rootID} {
		repo.items[id] = &orgdomain.Organization{ID: id, ParentID: parent, Revision: 1}
	}
	ctx := targetedParentMoveContext(childID)

	constraints, err := svc.GetParentMoveConstraints(ctx, childID)
	require.NoError(t, err)
	assert.True(t, constraints.ParentChangeRestricted)
	assert.True(t, constraints.ParentChangeLocked)
	assert.Empty(t, constraints.RootOrganizationID)
	assert.Empty(t, constraints.TreeOrganizations)
	assert.Empty(t, constraints.LockedPolicyKeys)

	err = svc.PatchOrganization(ctx, PatchOrganizationCommand{
		ID: childID, ParentID: parentMovePointer(siblingID),
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, apperrors.FromError(err).Code)
	assert.Equal(t, "parent_not_found", apperrors.FromError(err).Meta["reason"])
	assert.Equal(t, rootID, repo.items[childID].ParentID)
}

func TestTargetedAdminCanMoveToAnotherExplicitlyCoveredParent(t *testing.T) {
	const (
		rootID    = "00000000-0000-7000-8000-000000000001"
		childID   = "00000000-0000-7000-8000-000000000002"
		siblingID = "00000000-0000-7000-8000-000000000003"
	)
	svc, repo := newParentMoveService(t, false)
	for id, parent := range map[string]string{rootID: "", childID: rootID, siblingID: rootID} {
		repo.items[id] = &orgdomain.Organization{ID: id, ParentID: parent, Revision: 1}
	}
	ctx := targetedParentMoveContext(childID, siblingID)

	err := svc.PatchOrganization(ctx, PatchOrganizationCommand{
		ID: childID, ParentID: parentMovePointer(siblingID),
	})
	require.NoError(t, err)
	assert.Equal(t, siblingID, repo.items[childID].ParentID)
}

func TestParentMoveTakesTreeLockBeforeValidationAndPropagatesFailure(t *testing.T) {
	svc, repo := newParentMoveService(t, false)
	err := svc.PatchOrganization(memberParentMoveContext(), PatchOrganizationCommand{
		ID: "child", ParentID: parentMovePointer("sibling"),
	})
	require.NoError(t, err)
	assert.Equal(t, 1, repo.lockCalls)

	svc, repo = newParentMoveService(t, false)
	repo.lockErr = apperrors.NewInternal("lock unavailable")
	err = svc.PatchOrganization(memberParentMoveContext(), PatchOrganizationCommand{
		ID: "child", ParentID: parentMovePointer("sibling"),
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
	assert.Equal(t, "root", repo.items["child"].ParentID)
}

func TestCreateOrganizationRejectsOrdinaryTenantBeforeWrites(t *testing.T) {
	svc, repo := newParentMoveService(t, false)
	before := len(repo.items)
	_, err := svc.CreateOrganization(memberParentMoveContext(), CreateOrganizationCommand{
		Slug: "tenant-new-child", DisplayName: "Tenant child", Status: "active", ParentID: "root",
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
	assert.Len(t, repo.items, before)
	assert.Zero(t, repo.lockCalls)
}

func TestCreateOrganizationRejectsTargetedAdminBeforeWrites(t *testing.T) {
	const childID = "00000000-0000-7000-8000-000000000002"
	svc, repo := newParentMoveService(t, false)
	repo.items[childID] = &orgdomain.Organization{ID: childID, ParentID: "root", Revision: 1}
	_, err := svc.CreateOrganization(targetedParentMoveContext(childID), CreateOrganizationCommand{
		Slug: "targeted-new-child", DisplayName: "Targeted child", Status: "active", ParentID: childID,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
	assert.Zero(t, repo.lockCalls)
}

func TestTargetedAdminParentMoveRequiresExactAuthorizedTarget(t *testing.T) {
	const (
		childID = "00000000-0000-7000-8000-000000000002"
		otherID = "00000000-0000-7000-8000-000000000009"
	)
	svc, _ := newParentMoveService(t, false)
	ctx := scopeauthorizer.WithAdminScope(context.Background(), scopeauthorizer.AdminScope{
		Class: scopeauthorizer.AdminScopeClassTargeted, TargetTenants: []uuid.UUID{uuid.MustParse(childID)},
	})
	ctx = scopeauthorizer.WithAuthorizedTargetTenant(ctx, uuid.MustParse(otherID))
	_, err := svc.GetParentMoveConstraints(ctx, childID)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
}
