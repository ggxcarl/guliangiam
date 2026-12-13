package roles

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	roledomain "github.com/guliangiam/guliangiam/internal/domain/roles"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// lockRoleMutation serializes role graph changes with projections, which hold
// the same organization row FOR SHARE while reading the complete graph.
func lockRoleMutation(ctx context.Context, tx appuow.UnitOfWork, organizationID string) error {
	locker, ok := tx.Roles().(interface {
		LockOrganizationForRoleMutations(context.Context, string) error
	})
	if !ok {
		return nil
	}
	return locker.LockOrganizationForRoleMutations(ctx, organizationID)
}

func loadRoleGraph(ctx context.Context, tx appuow.UnitOfWork, organizationID string) (*roledomain.Graph, []*roledomain.Role, bool, error) {
	store, ok := tx.Roles().(roledomain.GraphRepository)
	if !ok {
		// Legacy mirrors and narrow test doubles do not expose the complete
		// graph. Preserve their historical CRUD behavior; production PG/MySQL
		// implement GraphRepository and therefore enforce all parent rules.
		return roledomain.NewGraph(nil), nil, false, nil
	}
	all, err := store.ListAllForOrganization(ctx, organizationID)
	if err != nil {
		return nil, nil, false, err
	}
	return roledomain.NewGraph(all), all, true, nil
}

func validateParentIDs(graph *roledomain.Graph, roleID string, parentIDs []string, graphAvailable bool) error {
	if len(parentIDs) == 0 || !graphAvailable {
		return nil
	}
	missing, cycle := graph.ValidateParents(roleID, parentIDs)
	if missing {
		// Do not distinguish a foreign-tenant ID from a missing one: both are
		// outside this trusted organization's graph and leave no writes.
		return apperrors.NewUnprocessableEntity("roleIds contains a role that does not exist in this organization")
	}
	if cycle {
		return apperrors.NewUnprocessableEntity("roleIds would create a role inheritance cycle")
	}
	return nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]struct{}, len(a))
	for _, id := range a {
		seen[id] = struct{}{}
	}
	for _, id := range b {
		if _, ok := seen[id]; !ok {
			return false
		}
	}
	return true
}

func filterRole(roles []*roledomain.Role, removedID string) []*roledomain.Role {
	filtered := make([]*roledomain.Role, 0, len(roles))
	for _, role := range roles {
		if role == nil || role.ID == removedID {
			continue
		}
		filtered = append(filtered, role)
	}
	return filtered
}

func graphRolesForOverlay(graph *roledomain.Graph) []*roledomain.Role {
	if graph == nil {
		return nil
	}
	return graph.Roles()
}

// enqueueAffectedUserProjections finds users directly bound to the changed
// role or any descendant and persists one latest-state projection per user.
// The worker recomputes the closure, so duplicate events are harmless.
func enqueueAffectedUserProjections(
	ctx context.Context,
	tx appuow.UnitOfWork,
	uuidGenerator platformuuid.Generator,
	organizationID, changedRoleID string,
	graph *roledomain.Graph,
) error {
	if graph == nil {
		return apperrors.NewInternal("role graph is required for projection fan-out")
	}
	roleIDs := graph.AffectedBy(changedRoleID)
	lister, ok := tx.Users().(interface {
		ListActiveUserIDsByRoleIDs(context.Context, []string) ([]string, error)
	})
	if !ok {
		return apperrors.NewUnavailable("user store does not support role-change projection fan-out")
	}
	userIDs, err := lister.ListActiveUserIDsByRoleIDs(ctx, roleIDs)
	if err != nil {
		return err
	}
	for _, userID := range userIDs {
		if err := appusers.EnqueueUserRoleProjection(ctx, tx, uuidGenerator, organizationID, userID); err != nil {
			return err
		}
	}
	return nil
}
