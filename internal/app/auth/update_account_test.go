package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	verifmock "github.com/guliangiam/guliangiam/internal/domain/verifications/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// 自助资料更新/绑定（PATCH /api/v1/auth/account）：会话主体只能改自己，绑定联系方式
// 必须先验证发给该联系方式的验证码。

func TestUpdateAccount_BindsVerifiedContact(t *testing.T) {
	ctrl := gomock.NewController(t)
	user := newTestUser()
	users := newQRTestUserRepository(user)
	verifRepo := verifmock.NewMockRepository(ctrl)
	verifRepo.EXPECT().
		GetActiveByRecipientAndCode(gomock.Any(), testOrgID, "13800000000", "123456", "phone").
		Return(&verificationsdomain.Verification{ID: "verification-1", OrganizationID: testOrgID, Purpose: verificationsdomain.PurposeContactBinding, UserID: user.ID}, nil)
	verifRepo.EXPECT().UpdateStatus(gomock.Any(), "verification-1", "consumed").Return(nil)

	svc := newTestService(&loginTestUnitOfWork{
		orgRepo:   newQRTestOrgRepository(newTestOrg()),
		userRepo:  users,
		verifRepo: verifRepo,
	})

	phone := "13800000000"
	displayName := "Guest Renamed"
	account, err := svc.UpdateAccount(context.Background(), UpdateAccountCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Phone:            &phone,
		DisplayName:      &displayName,
		VerificationCode: "123456",
	})
	require.NoError(t, err)
	require.NotNil(t, account)
	assert.Equal(t, phone, users.users[user.ID].Profile.Phone)
	assert.True(t, users.users[user.ID].Profile.PhoneVerified, "consumed contact code must mark the new phone verified")
	assert.Equal(t, displayName, users.users[user.ID].Profile.DisplayName)
}

func TestUpdateAccount_BindsVerifiedEmailAndPreservesOtherFlag(t *testing.T) {
	ctrl := gomock.NewController(t)
	user := newTestUser()
	user.Profile.Email = "old@example.com"
	user.Profile.EmailVerified = true
	user.Profile.Phone = "+8613800000000"
	user.Profile.PhoneVerified = true
	users := newQRTestUserRepository(user)
	verifRepo := verifmock.NewMockRepository(ctrl)
	verifRepo.EXPECT().
		GetActiveByRecipientAndCode(gomock.Any(), testOrgID, "new@example.com", "654321", "email").
		Return(&verificationsdomain.Verification{ID: "verification-2", OrganizationID: testOrgID, Purpose: verificationsdomain.PurposeContactBinding, UserID: user.ID}, nil)
	verifRepo.EXPECT().UpdateStatus(gomock.Any(), "verification-2", "consumed").Return(nil)

	svc := newTestService(&loginTestUnitOfWork{
		orgRepo:   newQRTestOrgRepository(newTestOrg()),
		userRepo:  users,
		verifRepo: verifRepo,
	})

	email := "new@example.com"
	_, err := svc.UpdateAccount(context.Background(), UpdateAccountCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Email:            &email,
		VerificationCode: "654321",
	})
	require.NoError(t, err)
	profile := users.users[user.ID].Profile
	assert.Equal(t, email, profile.Email)
	assert.True(t, profile.EmailVerified)
	assert.Equal(t, user.Profile.Phone, profile.Phone)
	assert.True(t, profile.PhoneVerified, "email binding must not clear phone verification")
}

func TestUpdateAccount_StaleAggregateDoesNotOverwriteConcurrentProfile(t *testing.T) {
	ctrl := gomock.NewController(t)
	user := newTestUser()
	users := newQRTestUserRepository(user)
	users.updateForOrganizationErr = apperrors.NewRevisionMismatch("user", 2)
	verifRepo := verifmock.NewMockRepository(ctrl)
	svc := newTestService(&loginTestUnitOfWork{
		orgRepo:   newQRTestOrgRepository(newTestOrg()),
		userRepo:  users,
		verifRepo: verifRepo,
	})

	displayName := "stale overwrite"
	_, err := svc.UpdateAccount(context.Background(), UpdateAccountCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		DisplayName:      &displayName,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodePreconditionFailed, apperrors.FromError(err).Code)
}

func TestUpdateAccount_RequiresVerificationCodeForContactBinding(t *testing.T) {
	ctrl := gomock.NewController(t)
	user := newTestUser()
	users := newQRTestUserRepository(user)
	// 验证码缺失时不得触碰验证码仓储，也不得写入资料。
	verifRepo := verifmock.NewMockRepository(ctrl)

	svc := newTestService(&loginTestUnitOfWork{
		orgRepo:   newQRTestOrgRepository(newTestOrg()),
		userRepo:  users,
		verifRepo: verifRepo,
	})

	email := "guest@example.com"
	_, err := svc.UpdateAccount(context.Background(), UpdateAccountCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Email:            &email,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.Empty(t, users.users[user.ID].Profile.Email == email)
}

func TestUpdateAccount_RejectsAnonymousCaller(t *testing.T) {
	ctrl := gomock.NewController(t)
	verifRepo := verifmock.NewMockRepository(ctrl)
	svc := newTestService(&loginTestUnitOfWork{verifRepo: verifRepo})

	displayName := "Nobody"
	_, err := svc.UpdateAccount(context.Background(), UpdateAccountCommand{DisplayName: &displayName})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
}

func TestUpdateAccount_RejectsEmptyPatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	verifRepo := verifmock.NewMockRepository(ctrl)
	svc := newTestService(&loginTestUnitOfWork{verifRepo: verifRepo})

	_, err := svc.UpdateAccount(context.Background(), UpdateAccountCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}
