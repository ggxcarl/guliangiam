package users

import (
	"context"
	"errors"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"testing"
	"time"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	remembermedomain "github.com/guliangiam/guliangiam/internal/domain/rememberme"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// NewService test
// ---------------------------------------------------------------------------

func TestNewService_Users(t *testing.T) {
	svc := NewService(svcFakeClock{fixedTime: time.Now()}, svcFakeUUID{fixedID: "test"}, &svcTestUnitOfWork{}, nil)
	if svc.Clock == nil {
		t.Error("Clock should not be nil")
	}
	if svc.UUID == nil {
		t.Error("UUID should not be nil")
	}
	if svc.UOW == nil {
		t.Error("UOW should not be nil")
	}
}

// ---------------------------------------------------------------------------
// DeleteUserIdentity tests
// ---------------------------------------------------------------------------

func TestService_DeleteUserIdentity_Success(t *testing.T) {
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID: "user-1", OrganizationID: "org-1",
				Identities: []userdomain.UserIdentity{{ID: "identity-1", UserID: "user-1"}},
			}, nil
		},
		deleteIdentityFn: func(ctx context.Context, userID string, identityID string) error {
			return nil
		},
	}

	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{users: userRepo}}
	err := svc.DeleteUserIdentity(context.Background(), "org-1", "user-1", "identity-1")
	if err != nil {
		t.Fatalf("DeleteUserIdentity() error = %v", err)
	}
}

func TestService_DeleteUserIdentity_EmptyUserID(t *testing.T) {
	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{}}
	err := svc.DeleteUserIdentity(context.Background(), "org-1", "", "identity-1")
	if err == nil {
		t.Fatal("expected error for empty userID, got nil")
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperrors.Error, got %T", err)
	}
	if appErr.Code != apperrors.CodeInvalidArgument {
		t.Errorf("error code = %q, want %q", appErr.Code, apperrors.CodeInvalidArgument)
	}
}

func TestService_DeleteUserIdentity_EmptyIdentityID(t *testing.T) {
	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{}}
	err := svc.DeleteUserIdentity(context.Background(), "org-1", "user-1", "")
	if err == nil {
		t.Fatal("expected error for empty identityID, got nil")
	}
}

func TestService_DeleteUserIdentity_UserNotFound(t *testing.T) {
	userRepo := &svcMockUserRepo{} // returns NotFound by default
	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{users: userRepo}}
	err := svc.DeleteUserIdentity(context.Background(), "org-1", "user-nonexistent", "identity-1")
	if err == nil {
		t.Fatal("expected error when user not found, got nil")
	}
}

// ---------------------------------------------------------------------------
// DeleteUserRoleBinding tests
// ---------------------------------------------------------------------------

func TestService_DeleteUserRoleBinding_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID: "user-1",
				RoleBindings: []userdomain.UserRoleBinding{
					{UserID: "user-1", RoleID: "role-1"},
					{UserID: "user-1", RoleID: "role-2"},
				},
			}, nil
		},
	}

	svc := Service{Clock: svcFakeClock{fixedTime: now}, UOW: &svcTestUnitOfWork{users: userRepo}}
	err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "user-1", "role-1")
	if err != nil {
		t.Fatalf("DeleteUserRoleBinding() error = %v", err)
	}
}

func TestService_DeleteUserRoleBinding_EmptyUserID(t *testing.T) {
	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{}}
	err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "", "role-1")
	if err == nil {
		t.Fatal("expected error for empty userID, got nil")
	}
}

func TestService_DeleteUserRoleBinding_EmptyRoleID(t *testing.T) {
	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{}}
	err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "user-1", "")
	if err == nil {
		t.Fatal("expected error for empty roleID, got nil")
	}
}

func TestService_DeleteUserRoleBinding_UserNotFound(t *testing.T) {
	userRepo := &svcMockUserRepo{} // returns NotFound
	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{users: userRepo}}
	err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "user-nonexistent", "role-1")
	if err == nil {
		t.Fatal("expected error when user not found, got nil")
	}
}

// ---------------------------------------------------------------------------
// DeleteUserGroupMembership tests
// ---------------------------------------------------------------------------

func TestService_DeleteUserGroupMembership_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID: "user-1",
				GroupMemberships: []userdomain.UserGroupMembership{
					{UserID: "user-1", GroupID: "group-1"},
					{UserID: "user-1", GroupID: "group-2"},
				},
			}, nil
		},
	}

	svc := Service{Clock: svcFakeClock{fixedTime: now}, UOW: &svcTestUnitOfWork{users: userRepo}}
	err := svc.DeleteUserGroupMembership(context.Background(), "org-1", "user-1", "group-1")
	if err != nil {
		t.Fatalf("DeleteUserGroupMembership() error = %v", err)
	}
}

func TestService_DeleteUserGroupMembership_UserNotFound(t *testing.T) {
	userRepo := &svcMockUserRepo{} // returns NotFound
	svc := Service{Clock: clock.SystemClock{}, UOW: &svcTestUnitOfWork{users: userRepo}}
	err := svc.DeleteUserGroupMembership(context.Background(), "org-1", "user-nonexistent", "group-1")
	if err == nil {
		t.Fatal("expected error when user not found, got nil")
	}
}

// ---------------------------------------------------------------------------
// ReplaceUserIdentities tests
// ---------------------------------------------------------------------------

func TestService_ReplaceUserIdentities_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{ID: "user-1", OrganizationID: "org-1"}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UUID:  svcFakeUUID{fixedID: "id-123"},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.ReplaceUserIdentities(context.Background(), "org-1", "user-1", []ReplaceUserIdentityCommand{
		{ProviderID: "provider-1", IdentityType: "oauth", Subject: "sub-1"},
	})
	if err != nil {
		t.Fatalf("ReplaceUserIdentities() error = %v", err)
	}
}

func TestService_ReplaceUserIdentities_UserNotFound(t *testing.T) {
	userRepo := &svcMockUserRepo{} // returns NotFound
	svc := Service{
		Clock: svcFakeClock{},
		UUID:  svcFakeUUID{fixedID: "id-123"},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.ReplaceUserIdentities(context.Background(), "org-1", "user-nonexistent", []ReplaceUserIdentityCommand{
		{ProviderID: "provider-1", IdentityType: "oauth", Subject: "sub-1"},
	})
	if err == nil {
		t.Fatal("expected error when user not found, got nil")
	}
}

// ---------------------------------------------------------------------------
// ReplaceUserRoleBindings tests
// ---------------------------------------------------------------------------

func TestService_ReplaceUserRoleBindings_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{ID: "user-1", OrganizationID: "org-1"}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo, roles: svcAnyRoleRepo{}},
	}

	err := svc.ReplaceUserRoleBindings(context.Background(), "org-1", "user-1", []ReplaceUserRoleBindingCommand{
		{RoleID: "role-1"},
		{RoleID: "role-2"},
	})
	if err != nil {
		t.Fatalf("ReplaceUserRoleBindings() error = %v", err)
	}
}

func TestService_ReplaceUserRoleBindings_UserNotFound(t *testing.T) {
	userRepo := &svcMockUserRepo{} // returns NotFound
	svc := Service{
		Clock: svcFakeClock{},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.ReplaceUserRoleBindings(context.Background(), "org-1", "user-nonexistent", []ReplaceUserRoleBindingCommand{
		{RoleID: "role-1"},
	})
	if err == nil {
		t.Fatal("expected error when user not found, got nil")
	}
}

// ---------------------------------------------------------------------------
// ReplaceUserGroupMemberships tests
// ---------------------------------------------------------------------------

func TestService_ReplaceUserGroupMemberships_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{ID: "user-1", OrganizationID: "org-1"}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo, groups: svcAnyGroupRepo{}},
	}

	err := svc.ReplaceUserGroupMemberships(context.Background(), "org-1", "user-1", []ReplaceUserGroupMembershipCommand{
		{GroupID: "group-1"},
		{GroupID: "group-2"},
	})
	if err != nil {
		t.Fatalf("ReplaceUserGroupMemberships() error = %v", err)
	}
}

// ---------------------------------------------------------------------------
// ReplaceUserMfaMethods tests
// ---------------------------------------------------------------------------

func TestService_ReplaceUserMfaMethods_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID:               "user-1",
				Revision:         1,
				PreferredMfaType: "totp",
				MfaMethods: []userdomain.UserMfaMethod{
					{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
				},
			}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UUID:  svcFakeUUID{fixedID: "id-123"},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: true, DisplayName: "Authenticator"},
	})
	if err != nil {
		t.Fatalf("ReplaceUserMfaMethods() error = %v", err)
	}
}

func TestService_ReplaceUserMfaMethods_ClearPreferredMfa(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID:               "user-1",
				Revision:         1,
				PreferredMfaType: "sms",
				MfaMethods: []userdomain.UserMfaMethod{
					{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
				},
			}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UUID:  svcFakeUUID{fixedID: "id-123"},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	// Replace with only "totp" - preferred "sms" is no longer enabled, should be cleared
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: true, DisplayName: "Authenticator"},
	})
	if err != nil {
		t.Fatalf("ReplaceUserMfaMethods() error = %v", err)
	}
}

type capturingRememberMeRepo struct {
	remembermedomain.Repository
	orgID  string
	userID string
	reason string
}

func (r *capturingRememberMeRepo) RevokeAllForUser(_ context.Context, orgID, userID string, _ time.Time, reason string) (int64, error) {
	r.orgID, r.userID, r.reason = orgID, userID, reason
	return 1, nil
}

func TestService_ReplaceUserMfaMethods_RemovalRevokesSessionsAndTokens(t *testing.T) {
	svc, targetUser := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
		{ID: "method-2", UserID: "user-1", MethodType: "push", Enabled: true, Verified: true},
	})
	rememberUntil := time.Now().Add(time.Hour)
	targetUser.OrganizationID = "org-1"
	targetUser.MfaRememberDeadline = &rememberUntil
	sessions := &mockSessionRepo{}
	tokens := &mockTokenRepo{}
	trusted := &stubTrustedDevices{revoked: 2}
	remember := &capturingRememberMeRepo{}
	svc.UOW.(*svcTestUnitOfWork).sessions = sessions
	svc.UOW.(*svcTestUnitOfWork).tokens = tokens
	svc.UOW.(*svcTestUnitOfWork).trusted = trusted
	svc.UOW.(*svcTestUnitOfWork).rememberMe = remember

	var sessionUser, excludedSession string
	sessionCalls := 0
	sessions.revokeByUserExceptFn = func(_ context.Context, userID, excludeSessionID string, _ time.Time) (int64, error) {
		sessionCalls++
		sessionUser, excludedSession = userID, excludeSessionID
		return 3, nil
	}
	var refreshUser string
	refreshCalls := 0
	tokens.revokeRefreshByUserFn = func(_ context.Context, userID string, _ time.Time) (int64, error) {
		refreshCalls++
		refreshUser = userID
		return 2, nil
	}
	accessQueries := make([]tokendomain.RevokeQuery, 0, 1)
	tokens.revokeByQueryFn = func(_ context.Context, query tokendomain.RevokeQuery, _ time.Time) (int64, error) {
		accessQueries = append(accessQueries, query)
		return 4, nil
	}

	stepUpRepo := &fakeStepUpChallengeRepo{current: approvedMfaReplaceChallenge("org-1", "user-1", "operator-session", "user-1", svc.Clock.Now())}
	setMfaChallengeRepo(t, &svc, stepUpRepo)
	err := svc.ReplaceUserMfaMethodsWithStepUp(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-2", MethodType: "push", Enabled: true},
	}, mfaReplaceStepUpProof("org-1", "user-1", "operator-session", "challenge-step-up"), "operator-session")
	require.NoError(t, err)
	assert.Equal(t, 1, stepUpRepo.consumed, "destructive replacement must consume the one-time proof")
	assert.Equal(t, 1, sessionCalls)
	assert.Equal(t, "user-1", sessionUser)
	assert.Equal(t, "operator-session", excludedSession)
	assert.Equal(t, 1, refreshCalls)
	assert.Equal(t, "user-1", refreshUser)
	require.Len(t, accessQueries, 1)
	assert.Equal(t, "user-1", accessQueries[0].UserID)
	assert.Nil(t, targetUser.MfaRememberDeadline, "removed factor must clear the remembered-MFA window")
	assert.Equal(t, []string{"org-1"}, trusted.orgIDs)
	assert.Equal(t, []string{"user-1"}, trusted.userIDs)
	assert.Equal(t, "org-1", remember.orgID)
	assert.Equal(t, "user-1", remember.userID)
	assert.Equal(t, "user", remember.reason)
}

func TestService_ReplaceUserMfaMethods_DisableWithoutRemovalDoesNotRevoke(t *testing.T) {
	svc, _ := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
	})
	sessions := &mockSessionRepo{}
	tokens := &mockTokenRepo{}
	svc.UOW.(*svcTestUnitOfWork).sessions = sessions
	svc.UOW.(*svcTestUnitOfWork).tokens = tokens
	sessionCalls, refreshCalls, accessCalls := 0, 0, 0
	sessions.revokeByUserExceptFn = func(context.Context, string, string, time.Time) (int64, error) {
		sessionCalls++
		return 0, nil
	}
	tokens.revokeRefreshByUserFn = func(context.Context, string, time.Time) (int64, error) {
		refreshCalls++
		return 0, nil
	}
	tokens.revokeByQueryFn = func(context.Context, tokendomain.RevokeQuery, time.Time) (int64, error) {
		accessCalls++
		return 0, nil
	}

	stepUpRepo := &fakeStepUpChallengeRepo{current: approvedMfaReplaceChallenge("org-1", "user-1", "actor-session", "user-1", svc.Clock.Now())}
	setMfaChallengeRepo(t, &svc, stepUpRepo)
	err := svc.ReplaceUserMfaMethodsWithStepUp(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: false},
	}, mfaReplaceStepUpProof("org-1", "user-1", "actor-session", "challenge-step-up"), "actor-session")
	require.NoError(t, err)
	assert.Equal(t, 1, stepUpRepo.consumed)
	assert.Zero(t, sessionCalls)
	assert.Zero(t, refreshCalls)
	assert.Zero(t, accessCalls)
}

func TestService_ReplaceUserMfaMethods_RevocationFailureAborts(t *testing.T) {
	svc, user := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
	})
	sessions := &mockSessionRepo{
		revokeByUserExceptFn: func(context.Context, string, string, time.Time) (int64, error) {
			return 0, errors.New("session store unavailable")
		},
	}
	svc.UOW.(*svcTestUnitOfWork).sessions = sessions
	stepUpRepo := &fakeStepUpChallengeRepo{current: approvedMfaReplaceChallenge("org-1", "user-1", "actor-session", "user-1", svc.Clock.Now())}
	setMfaChallengeRepo(t, &svc, stepUpRepo)

	err := svc.ReplaceUserMfaMethodsWithStepUp(context.Background(), "org-1", "user-1", 1, nil,
		mfaReplaceStepUpProof("org-1", "user-1", "actor-session", "challenge-step-up"), "actor-session")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
	// The in-memory fake mutates the aggregate before the failing revocation;
	// real UoW rolls back all writes. Assert the error is propagated rather than
	// swallowed after reporting a successful factor deletion.
	assert.Empty(t, user.MfaMethods)
}

func TestService_ReplaceUserMfaMethods_RemovedFactorClearsSecretMaterial(t *testing.T) {
	svc, user := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
		{ID: "method-2", UserID: "user-1", MethodType: "radius", Enabled: true, Verified: true},
	})
	user.TotpSecret = "JBSWY3DPEHPK3PXP"
	user.MfaRadiusProvider = "provider-1"
	user.MfaRadiusUsername = "radius-user"
	user.MfaPushEnabled = true
	user.MfaPushProvider = "provider-2"
	user.MfaPushReceiver = "device-1"

	// 管理员把两个因子从清单里删掉（PUT 全量替换）：绑定材料必须一并失效，
	// 否则已删除因子的口令材料仍留在用户行上。
	stepUpRepo := &fakeStepUpChallengeRepo{current: approvedMfaReplaceChallenge("org-1", "user-1", "actor-session", "user-1", svc.Clock.Now())}
	setMfaChallengeRepo(t, &svc, stepUpRepo)
	err := svc.ReplaceUserMfaMethodsWithStepUp(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{MethodType: "sms", Enabled: false},
	}, mfaReplaceStepUpProof("org-1", "user-1", "actor-session", "challenge-step-up"), "actor-session")
	if err != nil {
		t.Fatalf("ReplaceUserMfaMethods() error = %v", err)
	}
	if user.TotpSecret != "" {
		t.Errorf("TotpSecret = %q, want cleared", user.TotpSecret)
	}
	if user.MfaRadiusProvider != "" || user.MfaRadiusUsername != "" {
		t.Errorf("radius binding = %q/%q, want cleared", user.MfaRadiusProvider, user.MfaRadiusUsername)
	}
	if user.MfaPushEnabled || user.MfaPushProvider != "" || user.MfaPushReceiver != "" {
		t.Errorf("push binding = %v/%q/%q, want cleared", user.MfaPushEnabled, user.MfaPushProvider, user.MfaPushReceiver)
	}
}

func newReplaceMfaService(revision int64, methods []userdomain.UserMfaMethod) (Service, *userdomain.User) {
	user := &userdomain.User{ID: "user-1", Revision: revision, MfaMethods: methods}
	repo := &svcMockUserRepo{
		getByIDFn: func(context.Context, string) (*userdomain.User, error) {
			return user, nil
		},
	}
	svc := Service{
		Clock: svcFakeClock{fixedTime: time.Now()},
		UUID:  svcFakeUUID{fixedID: "generated-id"},
		UOW: &svcTestUnitOfWork{
			users: repo,
			organizations: &svcMockOrgRepo{
				getByIDFn: func(_ context.Context, id string) (*orgdomain.Organization, error) {
					return &orgdomain.Organization{ID: id, Slug: "built-in", DisplayName: "Built In"}, nil
				},
			},
		},
	}
	return svc, user
}

func requireMfaPreconditionError(t *testing.T, err error, code apperrors.Code, status int) *apperrors.Error {
	t.Helper()
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperrors.Error, got %T (%v)", err, err)
	}
	if appErr.Code != code || appErr.HTTPStatus() != status {
		t.Fatalf("code = %q status = %d, want %s/%d", appErr.Code, appErr.HTTPStatus(), code, status)
	}
	return appErr
}

func TestService_ReplaceUserMfaMethods_RequiresRevision(t *testing.T) {
	svc, user := newReplaceMfaService(1, nil)
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 0, []ReplaceUserMfaMethodCommand{
		{MethodType: "totp", Enabled: false},
	})
	appErr := requireMfaPreconditionError(t, err, apperrors.CodePreconditionRequired, 428)
	if appErr.Meta["field"] != "revision" {
		t.Fatalf("missing revision meta = %v, want field=revision", appErr.Meta)
	}
	if user.Revision != 1 {
		t.Fatalf("revision = %d, want unchanged 1", user.Revision)
	}
}

func TestService_ReplaceUserMfaMethods_StaleRevisionPreconditionFailed(t *testing.T) {
	svc, user := newReplaceMfaService(2, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
	})
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: true},
	})
	appErr := requireMfaPreconditionError(t, err, apperrors.CodePreconditionFailed, 412)
	if appErr.Meta["revision"] != int64(2) {
		t.Errorf("meta revision = %v, want current 2 (meta=%v)", appErr.Meta, appErr.Meta)
	}
	if appErr.Meta["expected"] != int64(1) || appErr.Meta["provided"] != int64(1) {
		t.Errorf("meta expected/provided = %v/%v, want 1/1", appErr.Meta["expected"], appErr.Meta["provided"])
	}
	if user.Revision != 2 {
		t.Fatalf("revision = %d, want unchanged 2", user.Revision)
	}
}

func TestService_ReplaceUserMfaMethods_RejectsClientVerified(t *testing.T) {
	svc, user := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
	})
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: true, Verified: true},
	})
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeUnprocessableEntity {
		t.Fatalf("expected 422 unprocessable entity, got %v", err)
	}
	if user.Revision != 1 {
		t.Fatalf("revision = %d, want unchanged 1", user.Revision)
	}
}

func TestService_ReplaceUserMfaMethods_RejectsEnablingUnverified(t *testing.T) {
	svc, _ := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: false, Verified: false},
	})
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: true},
	})
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeUnprocessableEntity {
		t.Fatalf("expected 422 unprocessable entity, got %v", err)
	}
}

func TestService_ReplaceUserMfaMethods_RejectsUnsupportedMethodType(t *testing.T) {
	svc, user := newReplaceMfaService(1, nil)
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{MethodType: "u2f", Enabled: false},
	})
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeUnprocessableEntity {
		t.Fatalf("expected 422 unprocessable entity, got %v", err)
	}
	if user.Revision != 1 {
		t.Fatalf("revision = %d, want unchanged 1", user.Revision)
	}
}

func TestService_ReplaceUserMfaMethods_AcceptsAppAlias(t *testing.T) {
	svc, _ := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
	})
	if err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "app", Enabled: true},
	}); err != nil {
		t.Fatalf("ReplaceUserMfaMethods() with app alias error = %v", err)
	}
}

func TestService_ReplaceUserMfaMethods_RevisionIncrementsAndReplayIsRejected(t *testing.T) {
	svc, user := newReplaceMfaService(1, []userdomain.UserMfaMethod{
		{ID: "method-1", UserID: "user-1", MethodType: "totp", Enabled: true, Verified: true},
	})
	if err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: true},
	}); err != nil {
		t.Fatalf("first ReplaceUserMfaMethods() error = %v", err)
	}
	if user.Revision != 2 {
		t.Fatalf("revision = %d, want 2 after a successful write", user.Revision)
	}

	// The same revision is now stale: a concurrent tab replaying its snapshot
	// must be rejected instead of overwriting the newer state.
	err := svc.ReplaceUserMfaMethods(context.Background(), "org-1", "user-1", 1, []ReplaceUserMfaMethodCommand{
		{ID: "method-1", MethodType: "totp", Enabled: true},
	})
	appErr := requireMfaPreconditionError(t, err, apperrors.CodePreconditionFailed, 412)
	if appErr.Meta["revision"] != int64(2) || appErr.Meta["provided"] != int64(1) {
		t.Fatalf("stale replay meta = %v, want current revision 2 and provided 1", appErr.Meta)
	}
}

// ---------------------------------------------------------------------------
// UpdateUserProfile tests
// ---------------------------------------------------------------------------
func TestService_UpdateUserProfile_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID: "user-1",
				Profile: userdomain.UserProfile{
					UserID:        "user-1",
					EmailVerified: true,
					PhoneVerified: true,
				},
			}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		FirstName:      "Alice",
		LastName:       "Smith",
		Email:          "alice@example.com",
	})
	if err != nil {
		t.Fatalf("UpdateUserProfile() error = %v", err)
	}
}

// PUT /profile 的证件字段必须原样落到仓储 profile（列贯通，不再静默丢弃）。
func TestService_UpdateUserProfile_PersistsCertificateFields(t *testing.T) {
	now := time.Now()
	var savedProfile *userdomain.UserProfile
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{ID: "user-1", Profile: userdomain.UserProfile{UserID: "user-1"}}, nil
		},
		updateProfileFn: func(ctx context.Context, profile *userdomain.UserProfile) error {
			savedProfile = profile
			return nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID:        "org-1",
		UserID:                "user-1",
		PassportNo:            "E12345678",
		DriverLicenseNo:       "D1234567",
		IDCardExpiry:          "2030-12-31",
		IssueCountry:          "CN",
		IssuingAuthority:      "MPS Beijing",
		PassportPhotoURL:      "https://cdn.example.com/passport.png",
		DriverLicenseFrontURL: "https://cdn.example.com/dl-front.png",
		DriverLicenseBackURL:  "https://cdn.example.com/dl-back.png",
	})
	if err != nil {
		t.Fatalf("UpdateUserProfile() error = %v", err)
	}
	if savedProfile == nil {
		t.Fatal("UpdateProfile was not called")
	}
	if savedProfile.PassportNo != "E12345678" || savedProfile.DriverLicenseNo != "D1234567" {
		t.Fatalf("certificate numbers not persisted: %+v", savedProfile)
	}
	if savedProfile.IDCardExpiry != "2030-12-31" || savedProfile.IssueCountry != "CN" || savedProfile.IssuingAuthority != "MPS Beijing" {
		t.Fatalf("expiry/authority fields not persisted: %+v", savedProfile)
	}
	if savedProfile.PassportPhotoURL == "" || savedProfile.DriverLicenseFrontURL == "" || savedProfile.DriverLicenseBackURL == "" {
		t.Fatalf("document photo URLs not persisted: %+v", savedProfile)
	}
}

func TestService_UpdateUserProfile_UserNotFound(t *testing.T) {
	userRepo := &svcMockUserRepo{} // returns NotFound
	svc := Service{
		Clock: svcFakeClock{},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-nonexistent",
	})
	if err == nil {
		t.Fatal("expected error when user not found, got nil")
	}
}

// profile.properties 的系统保留键（karma/ranking/homepage 等）不是自定义属性：
// 新建租户没有任何 definitions 时，PUT /profile 不得因这些键返回 422；
// 未声明的自定义键仍必须被拒绝（fail-closed）。
func TestService_UpdateUserProfile_SystemKeysExemptWhenNoDefinitions(t *testing.T) {
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{ID: "user-1", Profile: userdomain.UserProfile{UserID: "user-1"}}, nil
		},
	}
	svc := Service{
		Clock: svcFakeClock{fixedTime: time.Now()},
		UOW: &customAttributeTestUnitOfWork{
			svcTestUnitOfWork: &svcTestUnitOfWork{users: userRepo},
			definitions:       &fakeDefinitionRepo{},
		},
	}

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		DisplayName:    "Guoxin",
		Properties:     map[string]any{"karma": 0, "ranking": 0, "homepage": "https://example.com"},
	})
	if err != nil {
		t.Fatalf("system keys must be exempt from tenant definitions: %v", err)
	}

	err = svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		DisplayName:    "Guoxin",
		Properties:     map[string]any{"undeclaredCustom": "x"},
	})
	if err == nil {
		t.Fatal("undeclared custom property must still be rejected when the tenant has no definitions")
	}
}

// ---------------------------------------------------------------------------
// UpdateUserPreferredMfa tests
// ---------------------------------------------------------------------------

func TestService_UpdateUserPreferredMfa_Success(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID:               "user-1",
				PreferredMfaType: "sms",
				MfaMethods: []userdomain.UserMfaMethod{
					{MethodType: "totp", Enabled: true},
				},
				Revision: 1,
			}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.UpdateUserPreferredMfa(context.Background(), UpdateUserPreferredMfaCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		MfaType:        "totp",
		Revision:       1,
	})
	if err != nil {
		t.Fatalf("UpdateUserPreferredMfa() error = %v", err)
	}
}

func TestService_UpdateUserPreferredMfa_RevisionMismatch(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID:       "user-1",
				Revision: 2,
				MfaMethods: []userdomain.UserMfaMethod{
					{MethodType: "totp", Enabled: true},
				},
			}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.UpdateUserPreferredMfa(context.Background(), UpdateUserPreferredMfaCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		MfaType:        "totp",
		Revision:       1, // mismatch
	})
	if err == nil {
		t.Fatal("expected error for revision mismatch, got nil")
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperrors.Error, got %T", err)
	}
	if appErr.Code != apperrors.CodePreconditionFailed {
		t.Errorf("error code = %q, want %q", appErr.Code, apperrors.CodePreconditionFailed)
	}
	if appErr.Meta["revision"] != int64(2) {
		t.Errorf("meta = %#v, want current revision 2", appErr.Meta)
	}
}

func TestService_UpdateUserPreferredMfa_MethodNotEnabled(t *testing.T) {
	now := time.Now()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(ctx context.Context, id string) (*userdomain.User, error) {
			return &userdomain.User{
				ID: "user-1",
				MfaMethods: []userdomain.UserMfaMethod{
					{MethodType: "totp", Enabled: false},
				},
			}, nil
		},
	}

	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo},
	}

	err := svc.UpdateUserPreferredMfa(context.Background(), UpdateUserPreferredMfaCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		MfaType:        "totp",
	})
	if err == nil {
		t.Fatal("expected error when MFA method not enabled, got nil")
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperrors.Error, got %T", err)
	}
	if appErr.Code != apperrors.CodeUnprocessableEntity {
		t.Errorf("error code = %q, want %q", appErr.Code, apperrors.CodeUnprocessableEntity)
	}
}

// ---------------------------------------------------------------------------
// Validation tests for MFA setup commands
// ---------------------------------------------------------------------------

func Test_validateInitiateUserMfaSetupCommand(t *testing.T) {
	tests := []struct {
		name    string
		command InitiateUserMfaSetupCommand
		wantErr bool
	}{
		{
			name:    "valid command",
			command: InitiateUserMfaSetupCommand{UserID: "user-1", MfaType: "totp"},
			wantErr: false,
		},
		{
			name:    "empty userID",
			command: InitiateUserMfaSetupCommand{MfaType: "totp"},
			wantErr: true,
		},
		{
			name:    "empty mfaType",
			command: InitiateUserMfaSetupCommand{UserID: "user-1"},
			wantErr: true,
		},
		{
			name:    "whitespace userID",
			command: InitiateUserMfaSetupCommand{UserID: "   ", MfaType: "totp"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateInitiateUserMfaSetupCommand(tt.command)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateInitiateUserMfaSetupCommand() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_validateVerifyUserMfaSetupCommand(t *testing.T) {
	tests := []struct {
		name    string
		command VerifyUserMfaSetupCommand
		wantErr bool
	}{
		{
			name:    "valid command",
			command: VerifyUserMfaSetupCommand{UserID: "user-1", MfaType: "totp", Passcode: "123456"},
			wantErr: false,
		},
		{
			name:    "empty userID",
			command: VerifyUserMfaSetupCommand{MfaType: "totp", Passcode: "123456"},
			wantErr: true,
		},
		{
			name:    "empty passcode",
			command: VerifyUserMfaSetupCommand{UserID: "user-1", MfaType: "totp"},
			wantErr: true,
		},
		{
			name:    "blank totp passcode",
			command: VerifyUserMfaSetupCommand{UserID: "user-1", MfaType: "totp", Passcode: "   "},
			wantErr: true,
		},
		{
			name:    "radius passcode preserves whitespace",
			command: VerifyUserMfaSetupCommand{UserID: "user-1", MfaType: " radius ", Passcode: "   "},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateVerifyUserMfaSetupCommand(tt.command)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateVerifyUserMfaSetupCommand() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
