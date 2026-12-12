package organizations

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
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
