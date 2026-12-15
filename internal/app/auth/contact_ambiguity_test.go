package auth

import (
	"context"
	"errors"
	"testing"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func TestLoginContactIsUniqueRejectsSharedPhoneAndDBFailure(t *testing.T) {
	repo := &loginTestUserRepository{contactCount: 2}
	user := newTestUser(func(u *userdomain.User) {
		u.Profile.Phone = "+8613800000000"
		u.Profile.CountryCode = "CN"
	})

	unique, err := loginContactIsUnique(context.Background(), repo, testOrgID, verificationTypePhone, "+8613800000000", user)
	require.NoError(t, err)
	require.False(t, unique)

	repo.contactCount = 1
	unique, err = loginContactIsUnique(context.Background(), repo, testOrgID, verificationTypePhone, "13800000000", user)
	require.NoError(t, err)
	require.True(t, unique, "a single account remains usable across equivalent phone spellings")

	repo.contactCountErr = errors.New("user count unavailable")
	_, err = loginContactIsUnique(context.Background(), repo, testOrgID, verificationTypeEmail, "user@example.com", user)
	require.Error(t, err, "infrastructure failure must not fail open")
}

type staleContactGuardRepository struct {
	*loginTestUserRepository
	matches bool
}

func (r *staleContactGuardRepository) LockContactMutations(context.Context, string) error { return nil }
func (r *staleContactGuardRepository) LoginContactBelongsToUser(context.Context, string, string, string, string, []string) (bool, error) {
	return r.matches, nil
}

func TestLoginContactIsUniqueRejectsStaleUserAfterLock(t *testing.T) {
	repo := &staleContactGuardRepository{loginTestUserRepository: &loginTestUserRepository{contactCount: 1}, matches: false}
	user := newTestUser(func(u *userdomain.User) {
		u.ID = "user-1"
		u.Profile.Email = "old@example.com"
	})
	unique, err := loginContactIsUnique(context.Background(), repo, testOrgID, verificationTypeEmail, "old@example.com", user)
	require.NoError(t, err)
	require.False(t, unique, "a rebind committed before the lock must invalidate the stale aggregate")
}

type lockErrorContactRepository struct {
	*loginTestUserRepository
	lockCalls int
}

func (r *lockErrorContactRepository) LockContactMutations(context.Context, string) error {
	r.lockCalls++
	return apperrors.NewUnavailable("contact lock unavailable")
}

func TestLoginContactIsUniqueFailsClosedWhenContactLockFails(t *testing.T) {
	repo := &lockErrorContactRepository{loginTestUserRepository: &loginTestUserRepository{contactCount: 1}}
	_, err := loginContactIsUnique(context.Background(), repo, testOrgID, verificationTypeEmail, "user@example.com", nil)
	require.Error(t, err)
	require.Equal(t, 1, repo.lockCalls)
	require.Equal(t, apperrors.CodeUnavailable, apperrors.FromError(err).Code)
}

func TestVerifyLoginOtpRejectsAmbiguousContactBeforeConsumption(t *testing.T) {
	repo := &loginTestUserRepository{contactCount: 2}
	user := newTestUser(func(u *userdomain.User) {
		u.Profile.Email = "shared@example.com"
	})
	consumed := false
	original := consumeLoginVerificationCode
	t.Cleanup(func() { consumeLoginVerificationCode = original })
	consumeLoginVerificationCode = func(context.Context, string, string, string, string, string, string, string) error {
		consumed = true
		return nil
	}

	err := verifyLoginOtp(context.Background(), repo, testOrgID, testAppID, user, LoginCommand{
		Username:         "shared@example.com",
		VerificationType: "email",
		VerificationCode: "123456",
	}, nil)
	require.Error(t, err)
	require.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
	require.False(t, consumed, "an ambiguous contact must not consume the code or authenticate")
}

func TestResetPasswordRejectsAmbiguousContactBeforePasswordWrite(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.verifications.verification.Purpose = "password_reset"
	uow.users.contactCount = 2
	originalHash := uow.users.user.Credentials.PasswordHash

	_, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		VerificationCode: "123456",
		NewPassword:      "Reset!A2026Lp4$Q",
	})
	require.NoError(t, err, "credential-level reset rejection keeps the generic success response")
	require.Equal(t, originalHash, uow.users.user.Credentials.PasswordHash)
	require.Zero(t, uow.verifications.statusUpdates)
}

func TestVerifyEmailPasscodeRejectsAmbiguousContactBeforeAdapter(t *testing.T) {
	original := verifyEmailCode
	t.Cleanup(func() { verifyEmailCode = original })
	called := false
	verifyEmailCode = func(context.Context, string, string, string, string, string) error {
		called = true
		return nil
	}
	repo := &loginTestUserRepository{contactCount: 2}
	user := &userdomain.User{Profile: userdomain.UserProfile{Email: "shared@example.com"}}

	err := verifyEmailPasscode(context.Background(), repo, newTestOrg(), user, "123456", "")
	require.Error(t, err)
	require.False(t, called)
}
