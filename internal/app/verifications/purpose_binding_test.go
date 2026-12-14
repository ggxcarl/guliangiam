package verifications

import (
	"context"
	"strings"
	"testing"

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
	require.Equal(t, "verified", repo.active.Status)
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
