package auth

import (
	"context"

	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// VerifyCodeCommand is the input for standalone verification code checking.
type VerifyCodeCommand struct {
	Dest        string `json:"dest"`
	Code        string `json:"code"`
	Type        string `json:"type"` // "email" or "sms"
	Phone       string `json:"phone,omitempty"`
	CountryCode string `json:"countryCode,omitempty"`
}

// VerifyCode checks a verification code independently (not tied to a login flow).
func (s *Service) VerifyCode(ctx context.Context, cmd VerifyCodeCommand) error {
	// This endpoint is anonymous, so tenant resolution (if the deployment
	// resolved an organization from the login domain/path) is the only trusted
	// binding available. An absent scope keeps the legacy unscoped behavior for
	// deployments that verify contact codes outside a tenant login surface.
	organizationID := tenantctx.TenantScopeFromContext(ctx).OrganizationID
	if organizationID != "" && !platformuuid.IsValid(organizationID) && s.UOW != nil && s.UOW.Organizations() != nil {
		organization, err := s.UOW.Organizations().GetBySlugPublic(ctx, organizationID)
		if err != nil {
			return apperrors.NewInvalidArgument("verification code is invalid or expired")
		}
		organizationID = organization.ID
	}
	switch cmd.Type {
	case contactEmail:
		if err := verifyEmailCode(ctx, organizationID, cmd.Dest, cmd.Code, verificationsdomain.PurposeGeneral, ""); err != nil {
			return err
		}
	case contactSMS:
		if err := verifySmsCode(ctx, organizationID, cmd.Phone, cmd.CountryCode, cmd.Code, verificationsdomain.PurposeGeneral, ""); err != nil {
			return err
		}
	default:
		return apperrors.NewInvalidArgument("verification type must be \"email\" or \"sms\"")
	}
	return nil
}
