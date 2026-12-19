package mfa

import (
	"context"
	"encoding/json"
	"strings"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const policyKeyMFAItems = "mfaItems"

// NormalizePolicyMethod maps the setup alias "app" and legacy "totp" to the
// organization-settings vocabulary. Other supported methods use lower-case
// canonical names; unknown values remain normalized but cannot match a known
// organization row.
func NormalizePolicyMethod(method string) string {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "app", "totp":
		return "totp"
	default:
		return strings.ToLower(strings.TrimSpace(method))
	}
}

// EnsureMethodEnabled enforces the Disabled side of organization mfaItems at
// the actual enrollment/enablement nodes. It deliberately does not implement
// per-type Required: that policy needs a separate login/enrollment decision.
//
// An empty list means "no Disabled restriction", preserving existing clients.
// A configured method is denied when any effective row for that method is
// Disabled, so duplicate/conflicting rows cannot turn an explicit denial into
// an accidental allow. Existing enabled factors are handled by callers: they
// may be disabled/removed and are not retroactively deleted here.
func EnsureMethodEnabled(
	ctx context.Context,
	organizations orgdomain.Repository,
	inheritance orgdomain.PolicyInheritanceRepository,
	organizationID, method string,
) error {
	disabled, err := DisabledMethods(ctx, organizations, inheritance, organizationID)
	if err != nil {
		return err
	}
	canonical := NormalizePolicyMethod(method)
	if _, denied := disabled[canonical]; denied {
		return apperrors.NewWithMeta(
			apperrors.CodeForbidden,
			"mfa method is disabled by organization policy",
			map[string]any{
				"field":   "mfaType",
				"reason":  "mfa_method_disabled",
				"mfaType": canonical,
			},
		)
	}
	return nil
}

// DisabledMethods resolves the effective mfaItems value through the same
// domain policy evaluator used by the inheritance preview. Parent chains are
// never truncated silently. When a chain has ancestors but no inheritance
// reader, runtime cannot prove the absence of a lock/override and fails closed.
func DisabledMethods(
	ctx context.Context,
	organizations orgdomain.Repository,
	inheritance orgdomain.PolicyInheritanceRepository,
	organizationID string,
) (map[string]struct{}, error) {
	disabled, _, err := ResolveDisabledMethods(ctx, organizations, inheritance, organizationID)
	return disabled, err
}

// ResolveDisabledMethods also returns the target organization loaded at the
// end of the chain so callers can reuse it for display metadata.
func ResolveDisabledMethods(
	ctx context.Context,
	organizations orgdomain.Repository,
	inheritance orgdomain.PolicyInheritanceRepository,
	organizationID string,
) (map[string]struct{}, *orgdomain.Organization, error) {
	organizationID = strings.TrimSpace(organizationID)
	if organizationID == "" {
		return nil, nil, apperrors.NewInvalidArgument("organizationId is required")
	}
	if organizations == nil {
		return nil, nil, apperrors.NewInternal("organization repository is unavailable for mfa policy")
	}
	// The target was already authorized by the caller. Load its full aggregate
	// once for display/TTL metadata and reuse it as the first chain node.
	target, err := organizations.GetByID(ctx, organizationID)
	if err != nil {
		return nil, nil, err
	}
	if target == nil || target.ID != organizationID {
		return nil, nil, apperrors.NewInternal("organization repository returned an invalid target during mfa policy resolution")
	}

	// Prefer the narrow chain reader. PostgreSQL implements it with a
	// system-scoped root connection; calling the ordinary aggregate GetByID
	// for ancestors would fail RLS for member requests and turn every child
	// enrollment into a false internal error.
	var chainReader interface {
		GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*orgdomain.MFAPolicyOrganization, error)
	}
	if candidate, ok := inheritance.(interface {
		GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*orgdomain.MFAPolicyOrganization, error)
	}); ok {
		chainReader = candidate
	}
	if chainReader == nil {
		// Lightweight test doubles and single-organization deployments keep
		// using the aggregate repository. A real parent chain without the
		// dedicated reader fails closed below.
		chainReader = legacyMFAPolicyChain{organizations: organizations}
	}

	type policyNode struct {
		id       string
		parentID string
		items    []orgdomain.MfaItem
	}
	chain := make([]policyNode, 0, orgdomain.MaxOrganizationTreeDepth)
	seen := make(map[string]struct{}, orgdomain.MaxOrganizationTreeDepth)
	currentID := organizationID
	for currentID != "" {
		if len(chain) >= orgdomain.MaxOrganizationTreeDepth {
			return nil, nil, apperrors.NewInternal("organization tree exceeds the maximum depth for mfa policy resolution")
		}
		var snapshot *orgdomain.MFAPolicyOrganization
		if currentID == target.ID {
			snapshot = &orgdomain.MFAPolicyOrganization{
				ID: target.ID, ParentID: target.ParentID, MfaItems: target.Settings.MfaItems,
			}
		} else {
			if chainReader == nil {
				return nil, nil, apperrors.NewInternal("mfa policy chain repository is unavailable for ancestor resolution")
			}
			snapshot, err = chainReader.GetMFAPolicyOrganization(ctx, currentID)
			if err != nil {
				return nil, nil, err
			}
		}
		if snapshot == nil {
			return nil, nil, apperrors.NewInternal("organization not found while resolving mfa policy")
		}
		if snapshot.ID != currentID {
			return nil, nil, apperrors.NewInternal("organization repository returned a mismatched tenant during mfa policy resolution")
		}
		if _, exists := seen[snapshot.ID]; exists {
			return nil, nil, apperrors.NewInternal("organization tree contains a cycle")
		}
		seen[snapshot.ID] = struct{}{}
		chain = append([]policyNode{{id: snapshot.ID, parentID: snapshot.ParentID, items: snapshot.MfaItems}}, chain...)
		currentID = strings.TrimSpace(snapshot.ParentID)
	}

	nodes := make([]orgdomain.PolicyChainNode, 0, len(chain))
	for _, organization := range chain {
		rules := make(map[string]orgdomain.PolicyInheritanceRule)
		if inheritance != nil {
			loaded, err := inheritance.ListPolicyInheritance(ctx, organization.id)
			if err != nil {
				return nil, nil, err
			}
			for _, rule := range loaded {
				rules[rule.PolicyKey] = rule
			}
		}
		values := make(map[string]any)
		if len(organization.items) > 0 {
			values[policyKeyMFAItems] = organization.items
		}
		nodes = append(nodes, orgdomain.PolicyChainNode{
			OrganizationID: organization.id,
			Rules:          rules,
			Values:         values,
		})
	}
	if len(chain) > 1 && inheritance == nil {
		return nil, nil, apperrors.NewInternal("organization policy inheritance repository is unavailable")
	}
	resolution, err := orgdomain.ResolvePolicy(nodes, policyKeyMFAItems)
	if err != nil {
		return nil, nil, err
	}
	items, err := decodeMFAItems(resolution.EffectiveValue)
	if err != nil {
		return nil, nil, apperrors.WrapInternal(err, "decode effective mfa policy")
	}
	disabled := make(map[string]struct{})
	for _, item := range items {
		if !strings.EqualFold(strings.TrimSpace(item.Rule), "disabled") {
			continue
		}
		name := NormalizePolicyMethod(item.Name)
		if name != "" {
			disabled[name] = struct{}{}
		}
	}
	// The target aggregate was loaded through the caller's tenant scope above;
	// ancestors remain limited to the narrow policy snapshot.
	return disabled, target, nil
}

// legacyMFAPolicyChain preserves the original aggregate-based resolution for
// test doubles and repositories without the narrow extension. It intentionally
// has no special RLS privileges; production PostgreSQL uses its system-scoped
// implementation.
type legacyMFAPolicyChain struct {
	organizations orgdomain.Repository
}

func (r legacyMFAPolicyChain) GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*orgdomain.MFAPolicyOrganization, error) {
	organization, err := r.organizations.GetByID(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	if organization == nil {
		return nil, nil
	}
	return &orgdomain.MFAPolicyOrganization{
		ID:       organization.ID,
		ParentID: organization.ParentID,
		MfaItems: organization.Settings.MfaItems,
	}, nil
}

func decodeMFAItems(value any) ([]orgdomain.MfaItem, error) {
	if value == nil {
		return nil, nil
	}
	if items, ok := value.([]orgdomain.MfaItem); ok {
		return items, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var items []orgdomain.MfaItem
	if err := json.Unmarshal(encoded, &items); err != nil {
		return nil, err
	}
	return items, nil
}
