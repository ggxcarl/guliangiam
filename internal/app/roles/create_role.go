package roles

import (
	"context"
	"log/slog"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func (s *Service) CreateRole(ctx context.Context, command CreateRoleCommand) error {
	// Transport converges command.OrganizationID through TrustedOrganizationID;
	// Casbin sync below therefore targets the tenant that was actually written.
	if err := validateCreateRoleCommand(command); err != nil {
		return err
	}

	role, err := s.NewRole(command)
	if err != nil {
		return err
	}

	err = (s.UOW.(appuow.TxRunner)).WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		if err := lockRoleMutation(ctx, tx, role.OrganizationID); err != nil {
			return err
		}
		if len(role.RoleIDs) > 0 {
			graph, _, graphAvailable, err := loadRoleGraph(ctx, tx, role.OrganizationID)
			if err != nil {
				return err
			}
			// The new ID is not persisted yet, so cycle detection from it is a
			// no-op; parent ownership and tenant membership are still enforced.
			if err := validateParentIDs(graph, role.ID, role.RoleIDs, graphAvailable); err != nil {
				return err
			}
		}
		if s.CasbinManager != nil {
			checker, ok := tx.Roles().(interface {
				ExistsByNameForOrganization(context.Context, string, string) (bool, error)
			})
			if !ok {
				return apperrors.NewUnavailable("role store does not support name-reuse checks")
			}
			nameExists, err := checker.ExistsByNameForOrganization(ctx, role.OrganizationID, role.Name)
			if err != nil {
				return err
			}
			if !nameExists {
				cleaner, ok := tx.Roles().(interface {
					DeleteStaleRoleNameGroupings(context.Context, string, string) error
				})
				if !ok {
					return apperrors.NewUnavailable("role store does not support stale grouping cleanup")
				}
				if err := cleaner.DeleteStaleRoleNameGroupings(ctx, role.OrganizationID, role.Name); err != nil {
					return err
				}
			}
		}
		if err := tx.Roles().Create(ctx, role); err != nil {
			return err
		}
		if s.CasbinManager != nil && (len(role.RoleIDs) > 0 || len(role.Users) > 0) {
			// Creating a parent edge changes the graph even before any user is
			// bound. Legacy role.Users are not authoritative bindings, but the
			// graph event is harmless and keeps compatibility behavior.
			if err := appusers.EnqueueRoleLifecycleProjection(ctx, tx, s.UUID, role.OrganizationID, appusers.RoleLifecyclePayload{
				RoleID: role.ID, Action: appusers.RoleLifecycleGraphChanged,
			}); err != nil {
				return err
			}
		}
		if err := s.embedAuditEvent(
			tx, ctx,
			"", "", "", "", "",
			role.OrganizationID, "",
			"role.created", "Role", role.ID,
			"Role", "role.created",
			map[string]any{},
		); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}

	if s.CasbinManager != nil {
		if cleaner, ok := s.CasbinManager.(interface {
			CleanupDeletedRole(context.Context, string, string, string, bool) error
		}); ok {
			// The transaction already removed stale name rows. This also
			// invalidates cached enforcers when the new role is disabled and
			// SyncRole returns before its normal invalidation path.
			if syncErr := cleaner.CleanupDeletedRole(ctx, role.OrganizationID, role.ID, role.Name, false); syncErr != nil {
				slog.WarnContext(ctx, "post-commit role creation cache invalidation failed",
					"role_id", role.ID, "organization_id", role.OrganizationID, "error", syncErr)
			}
		}
		if syncErr := s.CasbinManager.SyncRole(ctx, role.OrganizationID, role); syncErr != nil {
			return apperrors.WrapInternal(syncErr, "create role: casbin sync failed")
		}
	}

	return nil
}
