package users

import (
	"context"
	"strings"

	appmfa "github.com/guliangiam/guliangiam/internal/app/mfa"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// ensureMfaEnrollmentAllowed gates every new setup ceremony and proof step.
// Existing enabled factors intentionally bypass this check only when a PUT
// leaves their prior enabled state untouched; see ReplaceUserMfaMethods.
func effectiveUserOrganizationID(userOrganizationID, trustedOrganizationID string) string {
	if organizationID := strings.TrimSpace(userOrganizationID); organizationID != "" {
		return organizationID
	}
	return strings.TrimSpace(trustedOrganizationID)
}

func (s *Service) ensureMfaEnrollmentAllowedWith(
	ctx context.Context,
	organizations orgdomain.Repository,
	organizationID, method string,
) error {
	return appmfa.EnsureMethodEnabled(ctx, organizations, s.PolicyInheritance, organizationID, method)
}

func (s *Service) resolveMfaPolicyWith(
	ctx context.Context,
	organizations orgdomain.Repository,
	organizationID string,
) (map[string]struct{}, *orgdomain.Organization, error) {
	return appmfa.ResolveDisabledMethods(ctx, organizations, s.PolicyInheritance, organizationID)
}

func (s *Service) disabledMfaMethodsWith(
	ctx context.Context,
	organizations orgdomain.Repository,
	organizationID string,
) (map[string]struct{}, error) {
	return appmfa.DisabledMethods(ctx, organizations, s.PolicyInheritance, organizationID)
}

func ensureMfaMethodNotDisabled(method string, disabled map[string]struct{}) error {
	if _, denied := disabled[appmfa.NormalizePolicyMethod(method)]; denied {
		return mfaPolicyDisabledError(method)
	}
	return nil
}

func mfaPolicyDisabledError(method string) error {
	return apperrors.NewWithMeta(
		apperrors.CodeForbidden,
		"mfa method is disabled by organization policy",
		map[string]any{
			"field":   "mfaType",
			"reason":  "mfa_method_disabled",
			"mfaType": appmfa.NormalizePolicyMethod(method),
		},
	)
}
