package users

import (
	"context"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// SendUserMfaSetupCodeCommand asks the server to deliver an mfa_setup code to
// the target user's stored contact or an explicitly supplied setup destination.
// The caller cannot choose the verification purpose or subject.
type SendUserMfaSetupCodeCommand struct {
	OrganizationID string
	UserID         string
	MfaType        string
	Dest           string
	CountryCode    string
	CaptchaID      string
	CaptchaToken   string
}

// SendUserMfaSetupCode is the management-side delivery entry. Route-level
// users:write and the scoped user read both gate this operation.
func (s *Service) SendUserMfaSetupCode(ctx context.Context, command SendUserMfaSetupCodeCommand) (*ContactVerificationTicket, error) {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(command.UserID) == "" {
		return nil, apperrors.NewInvalidArgument("userId is required")
	}
	setupType, _, err := normalizeUserMfaSetupType(command.MfaType)
	if err != nil {
		return nil, err
	}
	if setupType != mfaMethodEmail && setupType != mfaMethodSMS {
		return nil, apperrors.NewUnprocessableEntity("mfaType must be email or sms")
	}
	if s.MfaSetupCodeSender == nil {
		return nil, apperrors.NewUnavailable("mfa verification code sender is not configured")
	}
	user, err := s.UOW.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureMfaEnrollmentAllowedWith(ctx, s.UOW.Organizations(), effectiveUserOrganizationID(user.OrganizationID, command.OrganizationID), setupType); err != nil {
		return nil, err
	}
	recipient, err := resolveMfaSetupRecipient(user, setupType, command.Dest, command.CountryCode)
	if err != nil {
		return nil, err
	}
	channel := verificationChannelForMfaType(setupType)
	ticket, err := s.MfaSetupCodeSender.SendMfaSetupCode(ctx, user.OrganizationID, user.ID, channel, recipient, command.CaptchaID, command.CaptchaToken)
	if err != nil {
		return nil, err
	}
	ticket.Channel = channel
	ticket.Recipient = maskContact(channel, recipient)
	return &ticket, nil
}

// SendSelfMfaSetupCode sends to the session subject. It intentionally reuses
// the same scoped read and fixed purpose as the management entry, but the
// transport supplies the trusted session user ID.
func (s *Service) SendSelfMfaSetupCode(ctx context.Context, command SendUserMfaSetupCodeCommand) (*ContactVerificationTicket, error) {
	if strings.TrimSpace(command.UserID) == "" {
		return nil, apperrors.NewUnauthorized("authentication required")
	}
	return s.SendUserMfaSetupCode(ctx, command)
}
