package verifications

import (
	"context"
	"strings"

	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// matchIssuedCode is the single gate every one-time-code proof passes through:
// closed channel set, shared recipient budget, optional per-IP budget, the
// issue-time digest match and the BE-A-20 tenant binding. Every failure records
// against the recipient budget so 「失败 3 次即失效」 holds for every caller,
// including the MFA setup ceremony, which used to bypass this file entirely.
func (s Service) matchIssuedCode(ctx context.Context, organizationID, expectedUserID, verificationType, recipient, code, clientIP, purpose string, expectedApplicationIDs ...string) (*verificationsdomain.Verification, error) {
	expectedApplicationID := ""
	if len(expectedApplicationIDs) > 0 {
		expectedApplicationID = strings.TrimSpace(expectedApplicationIDs[0])
	}
	recipient = strings.TrimSpace(recipient)
	code = strings.TrimSpace(code)
	switch verificationType {
	case VerificationTypeEmail, VerificationTypePhone:
		// valid
	default:
		return nil, apperrors.NewInvalidArgument("verification type must be \"email\" or \"phone\"")
	}
	if recipient == "" || code == "" {
		return nil, apperrors.NewInvalidArgument("recipient and code are required")
	}

	// Per-IP first so a single source cannot grind many recipients.
	if clientIP != "" && s.RateLimiter != nil && !s.RateLimiter.CheckIP(clientIP) {
		return nil, apperrors.NewTooManyRequests("too many attempts from this address, please try again later")
	}
	if s.RateLimiter != nil && !s.RateLimiter.CheckAttempt(verificationType, recipient) {
		return nil, apperrors.NewTooManyRequests("too many failed attempts, please request a new code")
	}

	verification, err := s.findActiveVerification(ctx, organizationID, verificationType, recipient, code, purpose)
	if err != nil || verification == nil ||
		(organizationID != "" && !strings.EqualFold(verification.OrganizationID, organizationID)) ||
		(expectedUserID != "" && verification.UserID != expectedUserID) ||
		(expectedApplicationID != "" && verification.ApplicationID != "" && !strings.EqualFold(verification.ApplicationID, expectedApplicationID)) ||
		!verificationsdomain.PurposeMatches(verification.Purpose, purpose) {
		// A cross-tenant match is indistinguishable from an invalid code so the
		// caller learns nothing about other tenants.
		if s.RateLimiter != nil {
			s.RateLimiter.RecordFailedAttempt(verificationType, recipient)
			if clientIP != "" {
				s.RateLimiter.RecordIPAttempt(clientIP)
			}
		}
		return nil, apperrors.NewInvalidArgument("verification code is invalid or expired")
	}
	return verification, nil
}

// VerifyMfaCode proves possession of a delivered code without retiring it.
//
// The MFA setup ceremony asks for the code twice: 验证 confirms the recipient
// received it, 启用 writes the factor. Only the terminal step consumes the row;
// consuming during 验证 left 启用 with no pending row, so every email/SMS factor
// failed at the last button. A replay after 启用 is still refused because
// ConsumeMfaCode only accepts a pending row.
func (s Service) VerifyMfaCode(ctx context.Context, organizationID, verificationType, recipient, code string) error {
	_, err := s.matchIssuedCode(ctx, strings.TrimSpace(organizationID), "", verificationType, recipient, code, "", verificationsdomain.PurposeMFASetup)
	return err
}

// ConsumeMfaCode is the terminal proof: match the pending code and retire it.
func (s Service) ConsumeMfaCode(ctx context.Context, organizationID, verificationType, recipient, code string) error {
	return s.consumeVerificationCode(ctx, strings.TrimSpace(organizationID), "", verificationType, recipient, code, "", verificationsdomain.PurposeMFASetup)
}
