package mfa

import (
	"context"
	"errors"
	"testing"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type policyOrganizationRepository struct {
	items map[string]*orgdomain.Organization
	err   error
}

func (r *policyOrganizationRepository) GetByID(_ context.Context, id string) (*orgdomain.Organization, error) {
	if r.err != nil {
		return nil, r.err
	}
	item := r.items[id]
	if item == nil {
		return nil, apperrors.NewNotFound("organization not found")
	}
	return item, nil
}

// The policy resolver only needs GetByID. Embed the domain interface so the
// remaining Repository methods stay out of this focused test double.
func (r *policyOrganizationRepository) GetBySlug(context.Context, string) (*orgdomain.Organization, error) {
	return nil, apperrors.NewInternal("unexpected GetBySlug")
}
func (r *policyOrganizationRepository) GetBySlugPublic(context.Context, string) (*orgdomain.Organization, error) {
	return nil, apperrors.NewInternal("unexpected GetBySlugPublic")
}
func (r *policyOrganizationRepository) List(context.Context, orgdomain.ListQuery) ([]*orgdomain.Organization, int64, error) {
	return nil, 0, apperrors.NewInternal("unexpected List")
}
func (r *policyOrganizationRepository) Create(context.Context, *orgdomain.Organization) error {
	return apperrors.NewInternal("unexpected Create")
}
func (r *policyOrganizationRepository) Update(context.Context, *orgdomain.Organization) error {
	return apperrors.NewInternal("unexpected Update")
}
func (r *policyOrganizationRepository) UpdateSettings(context.Context, *orgdomain.OrganizationSettings) error {
	return apperrors.NewInternal("unexpected UpdateSettings")
}
func (r *policyOrganizationRepository) UpdateTheme(context.Context, *orgdomain.OrganizationThemeSettings) error {
	return apperrors.NewInternal("unexpected UpdateTheme")
}
func (r *policyOrganizationRepository) UpdateSecurityPolicy(context.Context, *orgdomain.OrganizationSecurityPolicy) error {
	return apperrors.NewInternal("unexpected UpdateSecurityPolicy")
}
func (r *policyOrganizationRepository) Delete(context.Context, string) error {
	return apperrors.NewInternal("unexpected Delete")
}
func (r *policyOrganizationRepository) HasDeletedWithSlug(context.Context, string) (bool, error) {
	return false, apperrors.NewInternal("unexpected HasDeletedWithSlug")
}

type policyRules map[string][]orgdomain.PolicyInheritanceRule

func (r policyRules) ListPolicyInheritance(_ context.Context, organizationID string) ([]orgdomain.PolicyInheritanceRule, error) {
	return r[organizationID], nil
}

type failingPolicyRules struct{ err error }

func (r failingPolicyRules) ListPolicyInheritance(context.Context, string) ([]orgdomain.PolicyInheritanceRule, error) {
	return nil, r.err
}

func TestEnsureMethodEnabled_DisabledAliasesAndEmptyPolicy(t *testing.T) {
	organizations := &policyOrganizationRepository{items: map[string]*orgdomain.Organization{
		"org-1": {
			ID: "org-1",
			Settings: orgdomain.OrganizationSettings{MfaItems: []orgdomain.MfaItem{
				{Name: "TOTP", Rule: "Disabled"},
				{Name: "Email", Rule: "Optional"},
			}},
		},
	}}
	for _, method := range []string{"totp", "app", " TOTP "} {
		err := EnsureMethodEnabled(context.Background(), organizations, nil, "org-1", method)
		requireAppCode(t, err, apperrors.CodeForbidden)
		var typed *apperrors.Error
		require.True(t, errors.As(err, &typed))
		assert.Equal(t, "mfa_method_disabled", typed.Meta["reason"])
		assert.Equal(t, "totp", typed.Meta["mfaType"])
	}
	require.NoError(t, EnsureMethodEnabled(context.Background(), organizations, nil, "org-1", "email"))
	require.NoError(t, EnsureMethodEnabled(context.Background(), &policyOrganizationRepository{items: map[string]*orgdomain.Organization{
		"org-empty": {ID: "org-empty"},
	}}, nil, "org-empty", "totp"))
}

func TestDisabledMethods_InheritOverrideAndLock(t *testing.T) {
	organizations := &policyOrganizationRepository{items: map[string]*orgdomain.Organization{
		"root": {ID: "root", Settings: orgdomain.OrganizationSettings{MfaItems: []orgdomain.MfaItem{{Name: "sms", Rule: "Disabled"}}}},
		"child": {
			ID: "child", ParentID: "root",
			Settings: orgdomain.OrganizationSettings{MfaItems: []orgdomain.MfaItem{{Name: "sms", Rule: "Optional"}}},
		},
		"grandchild": {ID: "grandchild", ParentID: "child"},
	}}
	rules := policyRules{
		"root":  {{PolicyKey: policyKeyMFAItems, Mode: orgdomain.PolicyModeLock}},
		"child": {{PolicyKey: policyKeyMFAItems, Mode: orgdomain.PolicyModeOverride}},
	}
	disabled, err := DisabledMethods(context.Background(), organizations, rules, "grandchild")
	require.NoError(t, err)
	assert.Contains(t, disabled, "sms", "ancestor lock must ignore the child override")

	rules["root"] = nil
	disabled, err = DisabledMethods(context.Background(), organizations, rules, "grandchild")
	require.NoError(t, err)
	assert.NotContains(t, disabled, "sms", "explicit child override replaces the ancestor value under existing policy semantics")
}

type narrowPolicyChain struct {
	items map[string]*orgdomain.MFAPolicyOrganization
	rules policyRules
}

func (r narrowPolicyChain) GetMFAPolicyOrganization(_ context.Context, id string) (*orgdomain.MFAPolicyOrganization, error) {
	item := r.items[id]
	if item == nil {
		return nil, apperrors.NewNotFound("organization not found")
	}
	return item, nil
}

func (r narrowPolicyChain) ListPolicyInheritance(_ context.Context, id string) ([]orgdomain.PolicyInheritanceRule, error) {
	return r.rules[id], nil
}

func TestDisabledMethods_NarrowChainDoesNotLoadAncestorAggregates(t *testing.T) {
	targetReads := 0
	organizations := &countingTargetRepository{
		policyOrganizationRepository: policyOrganizationRepository{items: map[string]*orgdomain.Organization{
			"child": {ID: "child", ParentID: "root"},
		}},
		getByID: func(id string) { targetReads++ },
	}
	chain := narrowPolicyChain{
		items: map[string]*orgdomain.MFAPolicyOrganization{
			"root":  {ID: "root", MfaItems: []orgdomain.MfaItem{{Name: "WebAuthn", Rule: "Disabled"}}},
			"child": {ID: "child", ParentID: "root"},
		},
		rules: policyRules{},
	}
	disabled, target, err := ResolveDisabledMethods(context.Background(), organizations, chain, "child")
	require.NoError(t, err)
	assert.Equal(t, "child", target.ID)
	assert.Contains(t, disabled, "webauthn")
	assert.Equal(t, 1, targetReads, "only the authorized target aggregate may be fully loaded")
}

type countingTargetRepository struct {
	policyOrganizationRepository
	getByID func(id string)
}

func (r *countingTargetRepository) GetByID(ctx context.Context, id string) (*orgdomain.Organization, error) {
	r.getByID(id)
	return r.policyOrganizationRepository.GetByID(ctx, id)
}

func TestDisabledMethods_FailsClosedForUnresolvedChainsAndErrors(t *testing.T) {
	t.Run("parent chain without inheritance reader", func(t *testing.T) {
		organizations := &policyOrganizationRepository{items: map[string]*orgdomain.Organization{
			"root":  {ID: "root"},
			"child": {ID: "child", ParentID: "root"},
		}}
		_, err := DisabledMethods(context.Background(), organizations, nil, "child")
		requireAppCode(t, err, apperrors.CodeInternal)
	})
	t.Run("inheritance read error", func(t *testing.T) {
		organizations := &policyOrganizationRepository{items: map[string]*orgdomain.Organization{"org-1": {ID: "org-1"}}}
		_, err := DisabledMethods(context.Background(), organizations, failingPolicyRules{err: errors.New("policy store unavailable")}, "org-1")
		require.Error(t, err)
	})
	t.Run("cycle", func(t *testing.T) {
		organizations := &policyOrganizationRepository{items: map[string]*orgdomain.Organization{
			"org-1": {ID: "org-1", ParentID: "org-2"},
			"org-2": {ID: "org-2", ParentID: "org-1"},
		}}
		_, err := DisabledMethods(context.Background(), organizations, policyRules{}, "org-1")
		requireAppCode(t, err, apperrors.CodeInternal)
	})
}

func requireAppCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	require.Error(t, err)
	var typed *apperrors.Error
	require.True(t, errors.As(err, &typed))
	assert.Equal(t, code, typed.Code)
}
