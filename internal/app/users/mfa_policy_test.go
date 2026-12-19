package users

import (
	"context"
	"testing"
	"time"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitiateUserMfaSetup_DisabledBeforeChallengeOrProviderWork(t *testing.T) {
	user := &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "alice"}
	organization := &orgdomain.Organization{
		ID: "org-1", Slug: "built-in",
		Settings: orgdomain.OrganizationSettings{MfaItems: []orgdomain.MfaItem{{Name: "TOTP", Rule: "Disabled"}}},
	}
	organizations := &mockOrgRepo{getByIDFn: func(_ context.Context, id string) (*orgdomain.Organization, error) {
		require.Equal(t, "org-1", id)
		return organization, nil
	}}
	users := &mockUserRepo{getByIDForOrganizationFn: func(_ context.Context, id, orgID string) (*userdomain.User, error) {
		require.Equal(t, user.ID, id)
		require.Equal(t, orgID, "org-1")
		return user, nil
	}}
	svc := Service{UOW: &testUnitOfWork{users: users, organizations: organizations}}

	result, err := svc.InitiateUserMfaSetup(context.Background(), InitiateUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: user.ID, MfaType: "totp",
	})
	require.Error(t, err)
	assert.Nil(t, result)
	requireMfaPolicyCode(t, err, apperrors.CodeForbidden)
}

func TestReplaceUserMfaMethods_DisabledPreservesExistingButDeniesReenable(t *testing.T) {
	now := timeNow()
	newFixture := func(enabled bool) (*Service, *userdomain.User, *int) {
		user := &userdomain.User{
			ID: "user-1", OrganizationID: "org-1", Revision: 3,
			MfaMethods: []userdomain.UserMfaMethod{{
				ID: "method-totp", UserID: userIDForPolicyTest, MethodType: "totp",
				Enabled: enabled, Verified: true,
			}},
		}
		updates := 0
		users := &mockUserRepo{
			getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) { return user, nil },
			updateForOrganizationFn: func(context.Context, *userdomain.User, string) error {
				updates++
				return nil
			},
		}
		organizations := &mockOrgRepo{getByIDFn: func(_ context.Context, id string) (*orgdomain.Organization, error) {
			return &orgdomain.Organization{
				ID: id, Slug: "built-in",
				Settings: orgdomain.OrganizationSettings{MfaItems: []orgdomain.MfaItem{{Name: "TOTP", Rule: "Disabled"}}},
			}, nil
		}}
		svc := Service{
			Clock: svcFakeClock{fixedTime: now},
			UUID:  svcFakeUUID{fixedID: "method-new"},
			UOW: &testUnitOfWork{
				users: users, organizations: organizations, sessions: &mockSessionRepo{},
				tokens: &mockTokenRepo{}, records: &fakeRecordsRepo{},
			},
		}
		return &svc, user, &updates
	}

	t.Run("existing enabled row may remain unchanged", func(t *testing.T) {
		svc, user, updates := newFixture(true)
		err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", user.ID, user.Revision, []ReplaceUserMfaMethodCommand{{
			ID: "method-totp", MethodType: "totp", Enabled: true,
		}})
		require.NoError(t, err)
		assert.Equal(t, 1, *updates)
	})

	t.Run("existing row may be disabled", func(t *testing.T) {
		svc, user, updates := newFixture(true)
		stepUpRepo := &fakeStepUpChallengeRepo{current: approvedMfaReplaceChallenge("org-1", user.ID, "policy-session", user.ID, svc.Clock.Now())}
		setMfaChallengeRepo(t, svc, stepUpRepo)
		err := svc.ReplaceUserMfaMethodsWithStepUp(context.Background(), "org-1", user.ID, user.Revision, []ReplaceUserMfaMethodCommand{{
			ID: "method-totp", MethodType: "totp", Enabled: false,
		}}, mfaReplaceStepUpProof("org-1", user.ID, "policy-session", "challenge-step-up"), "policy-session")
		require.NoError(t, err)
		assert.Equal(t, 1, *updates)
		assert.Equal(t, 1, stepUpRepo.consumed)
	})

	t.Run("disabled row cannot be re-enabled", func(t *testing.T) {
		svc, user, updates := newFixture(false)
		err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", user.ID, user.Revision, []ReplaceUserMfaMethodCommand{{
			ID: "method-totp", MethodType: "totp", Enabled: true,
		}})
		require.Error(t, err)
		requireMfaPolicyCode(t, err, apperrors.CodeForbidden)
		assert.Zero(t, *updates)
	})

	t.Run("new row cannot be enabled", func(t *testing.T) {
		svc, user, updates := newFixture(false)
		err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", user.ID, user.Revision, []ReplaceUserMfaMethodCommand{{
			MethodType: "totp", Enabled: true,
		}})
		require.Error(t, err)
		requireMfaPolicyCode(t, err, apperrors.CodeForbidden)
		assert.Zero(t, *updates)
	})
}

func TestReplaceUserMfaMethods_RejectsIDAndTypeMismatch(t *testing.T) {
	svc, user, updates := newPolicyReplaceFixture(t, true)
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", user.ID, user.Revision, []ReplaceUserMfaMethodCommand{{
		ID: "method-totp", MethodType: "email", Enabled: true,
	}})
	require.Error(t, err)
	requireMfaPolicyCode(t, err, apperrors.CodeUnprocessableEntity)
	assert.Equal(t, "mfa_method_type_mismatch", appErrorMetaReason(t, err))
	assert.Zero(t, *updates)
}

func TestReplaceUserMfaMethods_AllowsAppAliasForSameTOTPRow(t *testing.T) {
	svc, user, updates := newPolicyReplaceFixture(t, true)
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", user.ID, user.Revision, []ReplaceUserMfaMethodCommand{{
		ID: "method-totp", MethodType: "app", Enabled: true, DisplayName: "Authenticator",
	}})
	require.NoError(t, err)
	assert.Equal(t, 1, *updates)
}

func newPolicyReplaceFixture(t *testing.T, enabled bool) (*Service, *userdomain.User, *int) {
	t.Helper()
	user := &userdomain.User{
		ID: "user-1", OrganizationID: "org-1", Revision: 3,
		MfaMethods: []userdomain.UserMfaMethod{{
			ID: "method-totp", UserID: "user-1", MethodType: "totp",
			Enabled: enabled, Verified: true, LastUsedAt: &time.Time{},
		}},
	}
	updates := 0
	users := &mockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) { return user, nil },
		updateForOrganizationFn: func(context.Context, *userdomain.User, string) error {
			updates++
			return nil
		},
	}
	organizations := &mockOrgRepo{getByIDFn: func(_ context.Context, id string) (*orgdomain.Organization, error) {
		return &orgdomain.Organization{ID: id, Slug: "built-in"}, nil
	}}
	svc := Service{
		Clock: svcFakeClock{fixedTime: timeNow()}, UUID: svcFakeUUID{fixedID: "method-new"},
		UOW: &testUnitOfWork{users: users, organizations: organizations, sessions: &mockSessionRepo{}, tokens: &mockTokenRepo{}, records: &fakeRecordsRepo{}},
	}
	return &svc, user, &updates
}

func appErrorMetaReason(t *testing.T, err error) string {
	t.Helper()
	var typed *apperrors.Error
	require.ErrorAs(t, err, &typed)
	reason, _ := typed.Meta["reason"].(string)
	return reason
}

const userIDForPolicyTest = "user-1"

func requireMfaPolicyCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	var typed *apperrors.Error
	require.ErrorAs(t, err, &typed)
	assert.Equal(t, code, typed.Code)
}
