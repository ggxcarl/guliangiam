package users

import (
	"context"

	roledomain "github.com/guliangiam/guliangiam/internal/domain/roles"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
)

// ListOrdinaryRoleIDsLister is the narrow storage capability needed for
// graph-based projection. It deliberately excludes iga_jit bindings: JIT
// grants have their own scoped policy and lifecycle and must never become
// ordinary inherited role names.
type ListOrdinaryRoleIDsLister interface {
	ListOrdinaryRoleIDs(ctx context.Context, userID string) ([]string, error)
}

// ExpandRoleGraph loads the complete tenant graph and returns the enabled
// roles reachable from directRoleIDs. The caller derives direct IDs from a
// trusted user's non-JIT bindings.
func ExpandRoleGraph(
	ctx context.Context,
	roles roledomain.Repository,
	organizationID string,
	directRoleIDs []string,
) ([]*roledomain.Role, error) {
	graphStore, ok := roles.(roledomain.GraphRepository)
	if !ok {
		return nil, nil
	}
	if err := graphStore.LockRoleGraphForOrganization(ctx, organizationID); err != nil {
		return nil, err
	}
	all, err := graphStore.ListAllForOrganization(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	return roledomain.NewGraph(all).ExpandEnabledRoles(directRoleIDs), nil
}

// ResolveEffectiveRoles returns the user's enabled direct and inherited roles.
// Production PG/MySQL stores implement the graph capabilities. Lightweight
// test doubles or alternative mirrors without them retain the previous
// ListRoleNames behavior; no SQL is synthesized in the application layer.
func ResolveEffectiveRoles(
	ctx context.Context,
	roles roledomain.Repository,
	users userdomain.Repository,
	organizationID, userID string,
) ([]*roledomain.Role, error) {
	if direct, ok := users.(ListOrdinaryRoleIDsLister); ok {
		if _, graphOK := roles.(roledomain.GraphRepository); graphOK {
			directIDs, err := direct.ListOrdinaryRoleIDs(ctx, userID)
			if err != nil {
				return nil, err
			}
			return ExpandRoleGraph(ctx, roles, organizationID, directIDs)
		}
	}
	names, err := users.ListRoleNames(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]*roledomain.Role, 0, len(names))
	for _, name := range names {
		result = append(result, &roledomain.Role{Name: name, IsEnabled: true})
	}
	return result, nil
}

// ResolveEffectiveRoleNames is the name-only form used by the account
// permission query, which expands policies for inherited roles.
func ResolveEffectiveRoleNames(
	ctx context.Context,
	roles roledomain.Repository,
	users userdomain.Repository,
	organizationID, userID string,
) ([]string, error) {
	effective, err := ResolveEffectiveRoles(ctx, roles, users, organizationID, userID)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(effective))
	for _, role := range effective {
		names = append(names, role.Name)
	}
	return names, nil
}

// ResolveDirectRoleNames returns only enabled roles directly bound to the
// user. Casbin user g rows use this set; role-to-role g rows own inheritance.
// Expanding ancestors into both layers would leave stale user→ancestor edges
// after a parent is disabled or detached because later replacement only knows
// the user's direct bindings.
func ResolveDirectRoleNames(
	ctx context.Context,
	roles roledomain.Repository,
	users userdomain.Repository,
	organizationID, userID string,
) ([]string, error) {
	if direct, ok := users.(ListOrdinaryRoleIDsLister); ok {
		if graphStore, ok := roles.(roledomain.GraphRepository); ok {
			directIDs, err := direct.ListOrdinaryRoleIDs(ctx, userID)
			if err != nil {
				return nil, err
			}
			if err := graphStore.LockRoleGraphForOrganization(ctx, organizationID); err != nil {
				return nil, err
			}
			all, err := graphStore.ListAllForOrganization(ctx, organizationID)
			if err != nil {
				return nil, err
			}
			graph := roledomain.NewGraph(all)
			names := make([]string, 0, len(directIDs))
			seen := make(map[string]struct{}, len(directIDs))
			for _, roleID := range directIDs {
				role, ok := graph.Role(roleID)
				if !ok || role == nil || !role.IsEnabled || role.Name == "" {
					continue
				}
				if _, duplicate := seen[role.Name]; duplicate {
					continue
				}
				seen[role.Name] = struct{}{}
				names = append(names, role.Name)
			}
			return names, nil
		}
	}
	return users.ListRoleNames(ctx, userID)
}
