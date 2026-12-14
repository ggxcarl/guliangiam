package verifications

import (
	"context"
	"testing"

	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const mfaCodeRecipient = "+8613800000002"
const mfaCodeUserID = "00000000-0000-0000-0000-000000000101"

// issuedMfaCode runs the real delivery path and adopts the row it stored, so the
// match below exercises the same digest the code was issued with.
func issuedMfaCode(t *testing.T, service *Service, repo *fakeVerificationRepo) string {
	t.Helper()
	sender := &captureSmsSender{}
	service.SenderResolver = &fakeSenderResolver{sms: sender}
	_, err := service.SendVerification(context.Background(), SendVerificationCommand{
		OrganizationID: testOrganizationID,
		Type:           VerificationTypePhone,
		Purpose:        verificationsdomain.PurposeMFASetup,
		UserID:         mfaCodeUserID,
		Recipient:      mfaCodeRecipient,
	})
	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	repo.active = repo.created[0]
	return sender.code
}

// The setup ceremony proves the code twice (验证 then 启用). Only the terminal
// step may retire the row, otherwise a correctly received code can never finish.
func TestVerifyMfaCode_LeavesCodeRedeemableForEnable(t *testing.T) {
	service, repo := newTestService(nil)
	code := issuedMfaCode(t, &service, repo)

	require.NoError(t, service.VerifyMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, code, mfaCodeUserID))
	require.Equal(t, "pending", repo.active.Status, "验证 must not consume the issued code")

	require.NoError(t, service.ConsumeMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, code, mfaCodeUserID))
	assert.Equal(t, "consumed", repo.active.Status)

	err := service.ConsumeMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, code, mfaCodeUserID)
	require.Error(t, err, "a consumed code must never redeem twice")
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

// A wrong answer must burn the shared recipient budget: the MFA ceremony used to
// call the matcher directly and was therefore unlimited.
func TestVerifyMfaCode_WrongAnswersExhaustRecipientBudget(t *testing.T) {
	service, repo := newTestService(nil)
	limiter := NewRateLimiter()
	t.Cleanup(limiter.Stop)
	service.RateLimiter = limiter
	code := issuedMfaCode(t, &service, repo)

	for i := 0; i < MaxVerifyAttempts; i++ {
		err := service.VerifyMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, "000000", mfaCodeUserID)
		require.Error(t, err)
	}

	err := service.VerifyMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, code, mfaCodeUserID)
	require.Error(t, err, "an exhausted budget must refuse before matching")
	assert.Equal(t, apperrors.CodeTooManyRequests, apperrors.FromError(err).Code)
	assert.Equal(t, "pending", repo.active.Status, "a refused attempt must not consume the row")
}

// Tenant binding: a code issued for another organization is indistinguishable
// from an invalid one (BE-A-20).
func TestVerifyMfaCode_RejectsForeignOrganization(t *testing.T) {
	service, repo := newTestService(nil)
	code := issuedMfaCode(t, &service, repo)
	repo.active = &verificationsdomain.Verification{
		ID:             repo.active.ID,
		OrganizationID: "00000000-0000-0000-0000-000000000009",
		Type:           repo.active.Type,
		Recipient:      repo.active.Recipient,
		Code:           repo.active.Code,
		UserID:         repo.active.UserID,
		Status:         "pending",
		ExpiresAt:      repo.active.ExpiresAt,
	}

	err := service.VerifyMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, code, mfaCodeUserID)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

// The verification table speaks "phone"; the MFA factor is "sms". A caller that
// forwards the factor type must be refused instead of silently never matching.
func TestVerifyMfaCode_RejectsChannelOutsideClosedSet(t *testing.T) {
	service, _ := newTestService(nil)
	err := service.VerifyMfaCode(context.Background(), testOrganizationID, "sms", mfaCodeRecipient, "123456", mfaCodeUserID)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

func TestVerifyMfaCode_RejectsOtherAndMissingSubject(t *testing.T) {
	service, repo := newTestService(nil)
	code := issuedMfaCode(t, &service, repo)

	err := service.VerifyMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, code, "another-user")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	require.Equal(t, "pending", repo.active.Status)

	err = service.ConsumeMfaCode(context.Background(), testOrganizationID, VerificationTypePhone, mfaCodeRecipient, code, "")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
	require.Equal(t, "pending", repo.active.Status)
}
