package verifications

import (
	"context"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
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
	if s.RateLimiter != nil && !s.RateLimiter.CheckAttemptScoped(organizationID, verificationType, recipient) {
		return nil, apperrors.NewTooManyRequests("too many failed attempts, please request a new code")
	}

	verification, err := s.findActiveVerification(ctx, organizationID, verificationType, recipient, code, purpose, expectedUserID, expectedApplicationID)
	if err != nil || verification == nil ||
		(organizationID != "" && !strings.EqualFold(verification.OrganizationID, organizationID)) ||
		(expectedUserID != "" && verification.UserID != expectedUserID) ||
		(expectedApplicationID != "" && verification.ApplicationID != "" && !strings.EqualFold(verification.ApplicationID, expectedApplicationID)) ||
		!verificationsdomain.PurposeMatches(verification.Purpose, purpose) {
		// A cross-tenant match is indistinguishable from an invalid code so the
		// caller learns nothing about other tenants.
		if s.RateLimiter != nil {
			s.RateLimiter.RecordFailedAttemptScoped(organizationID, verificationType, recipient)
			if clientIP != "" {
				s.RateLimiter.RecordIPAttempt(clientIP)
			}
		}
		return nil, apperrors.NewInvalidArgument("verification code is invalid or expired")
	}
	return verification, nil
}

// VerifyMfaCode proves possession of a delivered code without retiring it.
// expectedUserID is mandatory for setup ceremonies: a code issued for one
// account/recipient must not enroll a factor on another account sharing that
// recipient. Empty stored subjects (pre-V30 rows) therefore fail closed.
func (s Service) VerifyMfaCode(ctx context.Context, organizationID, verificationType, recipient, code, expectedUserID string) error {
	if strings.TrimSpace(expectedUserID) == "" {
		return apperrors.NewInternal("mfa setup user binding is required")
	}
	return s.runInOrganization(ctx, organizationID, func(ctx context.Context, scoped Service) error {
		_, err := scoped.matchIssuedCode(ctx, strings.TrimSpace(organizationID), expectedUserID, verificationType, recipient, code, "", verificationsdomain.PurposeMFASetup)
		return err
	})
}

// ConsumeMfaCodeTx performs the terminal proof inside the caller's business
// transaction. A failed user/profile/factor write therefore rolls back the
// code claim with the rest of the enrollment.
func (s Service) ConsumeMfaCodeTx(ctx context.Context, tx appuow.AuthUoW, organizationID, verificationType, recipient, code, expectedUserID string) error {
	if tx == nil {
		return s.ConsumeMfaCode(ctx, organizationID, verificationType, recipient, code, expectedUserID)
	}
	scoped := s
	scoped.UOW = tx
	scoped.organizationTxActive = true
	verification, err := scoped.matchIssuedCode(ctx, strings.TrimSpace(organizationID), expectedUserID, verificationType, recipient, code, "", verificationsdomain.PurposeMFASetup)
	if err != nil {
		return err
	}
	return tx.Verifications().UpdateStatus(ctx, verification.ID, "consumed")
}

// ConsumeMfaCode is the terminal proof: match the pending code and retire it.
func (s Service) ConsumeMfaCode(ctx context.Context, organizationID, verificationType, recipient, code, expectedUserID string) error {
	if strings.TrimSpace(expectedUserID) == "" {
		return apperrors.NewInternal("mfa setup user binding is required")
	}
	return s.consumeVerificationCode(ctx, strings.TrimSpace(organizationID), expectedUserID, verificationType, recipient, code, "", verificationsdomain.PurposeMFASetup)
}
