package organizations

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// ParentMoveConstraints exposes topology facts needed by the organization form
// before a user attempts a parent change. It contains no ancestor policy values.
type ParentMoveConstraints struct {
	OrganizationID     string                   `json:"organizationId"`
	RootOrganizationID string                   `json:"rootOrganizationId"`
	ParentChangeLocked bool                     `json:"parentChangeLocked"`
	AllowCrossRoot     bool                     `json:"allowCrossRoot"`
	LockedPolicyKeys   []string                 `json:"lockedPolicyKeys"`
	TreeOrganizations  []ParentMoveOrganization `json:"treeOrganizations"`
}

// ParentMoveOrganization is the minimum option metadata for the same-root
// parent picker. It intentionally excludes all settings/secrets.
type ParentMoveOrganization struct {
	ID          string `json:"id"`
	ParentID    string `json:"parentId"`
	Slug        string `json:"slug"`
	DisplayName string `json:"displayName"`
}

type organizationPolicyChain struct {
	nodes  []orgdomain.PolicyChainNode
	rootID string
}

func canonicalOrganizationID(value string) string {
	value = strings.TrimSpace(value)
	if parsed, err := uuid.Parse(value); err == nil {
		return parsed.String()
	}
	return value
}

func (s *Service) buildOrganizationPolicyChain(ctx context.Context, repo orgdomain.Repository, organizationID string) (*organizationPolicyChain, error) {
	organizationID = canonicalOrganizationID(organizationID)
	type snapshot struct {
		id       string
		parentID string
	}
	var reader interface {
		GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*orgdomain.MFAPolicyOrganization, error)
	}
	if candidate, ok := s.PolicyInheritance.(interface {
		GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*orgdomain.MFAPolicyOrganization, error)
	}); ok {
		reader = candidate
	}

	reversed := make([]snapshot, 0, orgdomain.MaxOrganizationTreeDepth)
	seen := make(map[string]struct{}, orgdomain.MaxOrganizationTreeDepth)
	currentID := organizationID
	for currentID != "" {
		if len(reversed) >= orgdomain.MaxOrganizationTreeDepth {
			return nil, apperrors.NewInternal("organization tree exceeds the maximum depth")
		}
		var current snapshot
		var item *orgdomain.MFAPolicyOrganization
		if reader != nil {
			var readErr error
			item, readErr = reader.GetMFAPolicyOrganization(ctx, currentID)
			if readErr != nil {
				return nil, readErr
			}
		} else {
			// Compatibility for lightweight tests/embedders: the ordinary repo
			// remains the fallback. Production PostgreSQL/MySQL wire the narrow
			// system-scoped reader above.
			ancestor, readErr := repo.GetByID(ctx, currentID)
			if readErr != nil {
				return nil, readErr
			}
			if ancestor != nil {
				item = &orgdomain.MFAPolicyOrganization{ID: ancestor.ID, ParentID: ancestor.ParentID}
			}
		}
		if item == nil || item.ID != currentID {
			return nil, apperrors.NewInternal("organization policy chain returned a mismatched node")
		}
		current = snapshot{id: item.ID, parentID: item.ParentID}
		if _, exists := seen[current.id]; exists {
			return nil, apperrors.NewInternal("organization tree contains a cycle")
		}
		seen[current.id] = struct{}{}
		reversed = append(reversed, current)
		currentID = strings.TrimSpace(current.parentID)
	}

	chain := &organizationPolicyChain{rootID: reversed[len(reversed)-1].id}
	for index := len(reversed) - 1; index >= 0; index-- {
		item := reversed[index]
		rules := make(map[string]orgdomain.PolicyInheritanceRule)
		if s.PolicyInheritance != nil {
			loaded, ruleErr := s.PolicyInheritance.ListPolicyInheritance(ctx, item.id)
			if ruleErr != nil {
				return nil, ruleErr
			}
			for _, rule := range loaded {
				rules[rule.PolicyKey] = rule
			}
		}
		chain.nodes = append(chain.nodes, orgdomain.PolicyChainNode{
			OrganizationID: item.id,
			Rules:          rules,
			Values:         map[string]any{},
		})
	}
	return chain, nil
}

func (c *organizationPolicyChain) lockedByAncestor(organizationID string) []string {
	locked := make([]string, 0)
	for key := range supportedPolicyKeys {
		resolution, err := orgdomain.ResolvePolicy(c.nodes, key)
		if err == nil && resolution.Locked && resolution.LockedByOrganizationID != "" &&
			resolution.LockedByOrganizationID != organizationID {
			locked = append(locked, key)
		}
	}
	sort.Strings(locked)
	return locked
}

// GetParentMoveConstraints returns topology/lock metadata for an already
// authorized target organization. Ancestor policy values are never returned.
func (s *Service) GetParentMoveConstraints(ctx context.Context, organizationID string) (*ParentMoveConstraints, error) {
	chain, err := s.buildOrganizationPolicyChain(ctx, s.UOW.Organizations(), organizationID)
	if err != nil {
		return nil, err
	}
	locked := chain.lockedByAncestor(organizationID)
	platformScope := isPlatformOrganizationScope(ctx)
	result := &ParentMoveConstraints{
		OrganizationID:     organizationID,
		RootOrganizationID: chain.rootID,
		ParentChangeLocked: !platformScope && len(locked) > 0,
		AllowCrossRoot:     platformScope,
		LockedPolicyKeys:   locked,
		TreeOrganizations:  []ParentMoveOrganization{},
	}
	// Platform pickers already use the general scoped organization list and
	// may intentionally cross roots; only ordinary tenants need a same-root
	// topology projection.
	if platformScope {
		return result, nil
	}
	lister, ok := s.PolicyInheritance.(orgdomain.OrganizationTopologyLister)
	if !ok {
		return result, nil
	}
	nodes, err := lister.ListOrganizationTopology(ctx, chain.rootID)
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		result.TreeOrganizations = append(result.TreeOrganizations, ParentMoveOrganization{
			ID: node.ID, ParentID: node.ParentID, Slug: node.Slug, DisplayName: node.DisplayName,
		})
	}
	return result, nil
}

func isPlatformOrganizationScope(ctx context.Context) bool {
	mode := tenantctx.TenantScopeFromContext(ctx).Mode
	return mode == tenantctx.TenantFilterSuperAdmin || mode == tenantctx.TenantFilterSystem
}

// validateParentMove enforces same-root remounting for ordinary tenant
// administrators. Platform/system operators may intentionally move tenants
// across roots. The new parent must first be visible through the caller's own
// tenant scope; the narrow chain reader is only used after that authorization
// check to compare roots and validate topology.
func (s *Service) validateParentMove(ctx context.Context, tx orgdomain.Repository, organization *orgdomain.Organization, requestedParentID string) error {
	if isPlatformOrganizationScope(ctx) {
		return validateOrganizationParentChain(ctx, tx, organization.ID, requestedParentID)
	}

	oldChain, err := s.buildOrganizationPolicyChain(ctx, tx, organization.ID)
	if err != nil {
		return err
	}
	if locked := oldChain.lockedByAncestor(organization.ID); len(locked) > 0 {
		return apperrors.NewWithMeta(apperrors.CodeForbidden,
			"organization parent is locked by an ancestor policy",
			map[string]any{"field": "parentId", "reason": "parent_change_locked", "lockedPolicyKeys": locked})
	}

	requestedParentID = strings.TrimSpace(requestedParentID)
	if requestedParentID == "" {
		if oldChain.rootID != organization.ID {
			return parentMoveUnprocessable("cross_root_parent", "moving a child organization to a new root is not allowed")
		}
		return nil
	}

	// Resolve the candidate's exact parent chain through the narrow policy
	// reader and require the same authorized root. A foreign root therefore
	// fails the same-root predicate even when its row is not visible through
	// the member's ordinary aggregate repository.
	newChain, err := s.buildOrganizationPolicyChain(ctx, tx, requestedParentID)
	if err != nil {
		if apperrors.FromError(err).Code == apperrors.CodeNotFound {
			// Same outward reason for absent and foreign candidates: do not
			// let the parent-move endpoint enumerate other tenant roots.
			return parentMoveUnprocessable("parent_not_found", "parent organization is not available in the current organization tree")
		}
		return err
	}
	if newChain.rootID != oldChain.rootID {
		return parentMoveUnprocessable("parent_not_found", "parent organization is not available in the current organization tree")
	}

	ancestorIDs := make([]string, 0, len(newChain.nodes))
	for _, node := range newChain.nodes {
		ancestorIDs = append(ancestorIDs, node.OrganizationID)
	}
	if err := orgdomain.ValidateOrganizationParent(organization.ID, requestedParentID, ancestorIDs); err != nil {
		return err
	}
	return nil
}

func parentMoveUnprocessable(reason, message string) error {
	return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, message,
		map[string]any{"field": "parentId", "reason": reason})
}
