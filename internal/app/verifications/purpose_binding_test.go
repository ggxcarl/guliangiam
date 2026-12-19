package verifications

import (
	"context"
	"strings"
	"testing"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/stretchr/testify/require"
)

func issueBoundCode(t *testing.T, purpose, userID string) (*Service, *fakeVerificationRepo, string) {
	t.Helper()
	service, repo := newTestService(nil)
	sender := &captureEmailSender{}
	service.SenderResolver = &fakeSenderResolver{email: sender}
	_, err := service.SendVerification(context.Background(), SendVerificationCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypeEmail,
		Purpose:        purpose,
		UserID:         userID,
		Recipient:      "shared@example.com",
	})
	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	repo.active = repo.created[0]
	return &service, repo, strings.TrimPrefix(sender.body, "Your verification code is: ")
}

func TestPublicVerifyStatusDependsOnPurposeOwnership(t *testing.T) {
	for _, purpose := range []string{
		verificationsdomain.PurposeLogin,
		verificationsdomain.PurposeMFA,
		verificationsdomain.PurposePasswordReset,
		verificationsdomain.PurposeSignup,
		verificationsdomain.PurposeContactBinding,
	} {
		t.Run(purpose, func(t *testing.T) {
			service, repo, code := issueBoundCode(t, purpose, "user-a")
			err := service.VerifyCode(context.Background(), VerifyCodeCommand{
				OrganizationID: testOrganizationID,
				Type:           VerificationTypeEmail,
				Recipient:      "shared@example.com",
				Code:           code,
				Purpose:        purpose,
			})
			require.NoError(t, err)
			require.Equal(t, "pending", repo.active.Status,
				"the owning business flow must still be able to consume the proof")
		})
	}

	t.Run(verificationsdomain.PurposeGeneral, func(t *testing.T) {
		service, repo, code := issueBoundCode(t, verificationsdomain.PurposeGeneral, "user-a")
		require.NoError(t, service.VerifyCode(context.Background(), VerifyCodeCommand{
			OrganizationID: testOrganizationID,
			Type:           VerificationTypeEmail,
			Recipient:      "shared@example.com",
			Code:           code,
			Purpose:        verificationsdomain.PurposeGeneral,
		}))
		require.Equal(t, "verified", repo.active.Status)
	})
}

func TestConsumeCodeForPurposeRejectsCrossPurpose(t *testing.T) {
	service, repo, code := issueBoundCode(t, verificationsdomain.PurposeLogin, "user-a")

	err := service.ConsumeVerificationCodeForPurpose(
		context.Background(), testOrganizationID, VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposePasswordReset,
	)
	require.Error(t, err)
	require.Equal(t, "pending", repo.active.Status)

	require.NoError(t, service.ConsumeVerificationCodeForPurpose(
		context.Background(), testOrganizationID, VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposeLogin,
	))
	require.Equal(t, "consumed", repo.active.Status)
}

func TestConsumeContactVerificationRejectsOtherUser(t *testing.T) {
	service, repo, code := issueBoundCode(t, verificationsdomain.PurposeContactVerification, "user-a")

	err := service.ConsumeVerificationCodeForPurposeAndUser(
		context.Background(), testOrganizationID, "user-b", VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposeContactVerification,
	)
	require.Error(t, err)
	require.Equal(t, "pending", repo.active.Status, "a rejected cross-user attempt must not consume the code")

	require.NoError(t, service.ConsumeVerificationCodeForPurposeAndUser(
		context.Background(), testOrganizationID, "user-a", VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposeContactVerification,
	))
}

func TestVerifyCodeForUserRejectsOtherUserWithoutVerifiedStatus(t *testing.T) {
	service, repo, code := issueBoundCode(t, verificationsdomain.PurposeContactBinding, "user-a")
	command := VerifyCodeCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypeEmail,
		Recipient:      "shared@example.com",
		Code:           code,
		Purpose:        verificationsdomain.PurposeContactBinding,
	}

	require.Error(t, service.VerifyCodeForUser(context.Background(), command, "user-b"))
	require.Equal(t, "pending", repo.active.Status)

	require.NoError(t, service.VerifyCodeForUser(context.Background(), command, "user-a"))
	require.Equal(t, "pending", repo.active.Status,
		"contact-binding preflight must leave the proof for the profile transaction")

	require.NoError(t, service.ConsumeVerificationCodeForPurposeAndUser(
		context.Background(), testOrganizationID, "user-a", VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposeContactBinding,
	))
	require.Equal(t, "consumed", repo.active.Status)
}

func TestConsumeCodeRejectsOtherUserAndReplay(t *testing.T) {
	service, repo, code := issueBoundCode(t, verificationsdomain.PurposeContactBinding, "user-a")

	err := service.ConsumeVerificationCodeForPurposeAndUser(
		context.Background(), testOrganizationID, "user-b", VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposeContactBinding,
	)
	require.Error(t, err)
	require.Equal(t, "pending", repo.active.Status)

	require.NoError(t, service.ConsumeVerificationCodeForPurposeAndUser(
		context.Background(), testOrganizationID, "user-a", VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposeContactBinding,
	))
	require.Equal(t, "consumed", repo.active.Status)
	err = service.ConsumeVerificationCodeForPurposeAndUser(
		context.Background(), testOrganizationID, "user-a", VerificationTypeEmail,
		"shared@example.com", code, "", verificationsdomain.PurposeContactBinding,
	)
	require.Error(t, err)
}

func TestEmptyOrganizationUsesLegacyScopedRepositoryWithoutOrganizationTransaction(t *testing.T) {
	service, repo, code := issueBoundCode(t, verificationsdomain.PurposeGeneral, "user-a")
	repo.active.OrganizationID = ""
	// Historical org-agnostic rows predate tenant-scoped digest binding; use
	// the legacy plaintext compatibility representation for this path.
	repo.active.Code = code
	transactions := 0
	service.WithOrganizationTransaction = func(_ context.Context, orgID string, fn func(context.Context, appuow.AuthUoW) error) error {
		transactions++
		require.Empty(t, orgID)
		return fn(context.Background(), service.UOW)
	}

	err := service.ConsumeVerificationCode(context.Background(), VerificationTypeEmail, "shared@example.com", code)
	require.NoError(t, err)
	require.Equal(t, "consumed", repo.active.Status)
	require.Zero(t, transactions, "empty TenantScope must retain the embedded legacy path")
}

func TestVerifyCodeRejectsLegacyEmptyPurposeForInternalFlow(t *testing.T) {
	service, repo := newTestService(nil)
	repo.active = &verificationsdomain.Verification{
		ID:             "legacy",
		OrganizationID: testOrganizationID,
		Type:           VerificationTypeEmail,
		Recipient:      "legacy@example.com",
		Code:           "123456",
		Status:         "pending",
		Purpose:        "",
	}

	err := service.ConsumeVerificationCodeForPurpose(
		context.Background(), testOrganizationID, VerificationTypeEmail,
		"legacy@example.com", "123456", "", verificationsdomain.PurposePasswordReset,
	)
	require.Error(t, err)
	require.Equal(t, "pending", repo.active.Status)
}
