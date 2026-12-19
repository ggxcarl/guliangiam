package roles

import (
	"context"
	"log/slog"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	domain "github.com/guliangiam/guliangiam/internal/domain/roles"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func (s *Service) DeleteRole(ctx context.Context, organizationID, id string) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}

	var deletedRole *domain.Role
	err := (s.UOW.(appuow.TxRunner)).WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Ownership is decided before deletion, so a cross-tenant id leaves no
		// delete and no audit record behind.
		role, err := tx.Roles().GetByIDForOrganization(ctx, id, organizationID)
		if err != nil {
			return err
		}

		if err := lockRoleMutation(ctx, tx, role.OrganizationID); err != nil {
			return err
		}
		graph, _, graphAvailable, err := loadRoleGraph(ctx, tx, role.OrganizationID)
		if err != nil {
			return err
		}
		if locker, ok := tx.Roles().(interface {
			LockByIDForOrganization(context.Context, string, string) error
		}); ok {
			if err := locker.LockByIDForOrganization(ctx, role.ID, organizationID); err != nil {
				return err
			}
			role, err = tx.Roles().GetByIDForOrganization(ctx, id, organizationID)
			if err != nil {
				return err
			}
		}
		if guard, ok := any(tx).(interface {
			CountActiveJITGrantsForRole(context.Context, string, string) (int64, error)
		}); ok {
			active, err := guard.CountActiveJITGrantsForRole(ctx, organizationID, role.ID)
			if err != nil {
				return apperrors.WrapInternal(err, "delete role: count active JIT grants")
			}
			if active > 0 {
				return apperrors.NewConflict("role has active JIT grants; revoke or wait for lifecycle expiry before deletion")
			}
		}
		// Remove the deleted parent from every child's persisted RoleIDs. This
		// avoids dangling IDs and makes the next graph expansion deterministic.
		for _, child := range graph.Roles() {
			if child == nil || child.ID == role.ID || len(child.RoleIDs) == 0 {
				continue
			}
			updated := domain.WithoutParent(child, role.ID)
			if sameStringSet(child.RoleIDs, updated.RoleIDs) {
				continue
			}
			updated.UpdatedAt = s.Clock.Now()
			updated.Revision++
			if err := tx.Roles().Update(ctx, updated); err != nil {
				return apperrors.WrapInternal(err, "delete role: remove parent from child "+child.ID)
			}
		}
		if err := tx.Roles().Delete(ctx, id, organizationID); err != nil {
			return err
		}
		if s.CasbinManager != nil {
			if graphAvailable {
				// Reproject direct subjects of the deleted role and all descendants
				// after the row and child edges have been removed.
				graphWithoutDeleted := domain.NewGraph(filterRole(graph.Roles(), role.ID))
				if err := enqueueAffectedUserProjections(ctx, tx, s.UUID, role.OrganizationID, role.ID, graphWithoutDeleted); err != nil {
					return apperrors.WrapInternal(err, "delete role: enqueue affected user projections")
				}
				if err := appusers.EnqueueRoleLifecycleProjection(ctx, tx, s.UUID, role.OrganizationID, appusers.RoleLifecyclePayload{
					RoleID: role.ID, Action: appusers.RoleLifecycleGraphChanged,
				}); err != nil {
					return err
				}
			}
			if err := appusers.EnqueueRoleLifecycleProjection(ctx, tx, s.UUID, role.OrganizationID, appusers.RoleLifecyclePayload{
				RoleID: role.ID, RoleName: role.Name, Action: appusers.RoleLifecycleDeleted,
			}); err != nil {
				return err
			}
		}

		if err := s.embedAuditEvent(
			tx, ctx,
			"", "", "", "", "",
			role.OrganizationID, "",
			"role.deleted", "Role", id,
			"Role", "role.deleted",
			map[string]any{},
		); err != nil {
			return err
		}
		deletedRole = role
		return nil
	})
	if err != nil {
		return err
	}

	if deletedRole != nil && s.CasbinManager != nil {
		if cleaner, ok := s.CasbinManager.(interface {
			CleanupDeletedRole(context.Context, string, string, string, bool) error
		}); ok {
			if syncErr := cleaner.CleanupDeletedRole(ctx, deletedRole.OrganizationID, deletedRole.ID, deletedRole.Name, false); syncErr != nil {
				slog.WarnContext(ctx, "post-commit deleted role cleanup failed; outbox will retry",
					"role_id", deletedRole.ID, "organization_id", deletedRole.OrganizationID, "error", syncErr)
			}
		} else if syncErr := s.CasbinManager.RemoveRole(ctx, deletedRole.OrganizationID, deletedRole.ID); syncErr != nil {
			return apperrors.WrapInternal(syncErr, "delete role: casbin cleanup failed")
		}
	}

	return nil
}
