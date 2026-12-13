package roles

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	domain "github.com/guliangiam/guliangiam/internal/domain/roles"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type PatchRoleCommand struct {
	ID string
	// ActorID is the operator user id (empty for system actions).
	ActorID     string
	DisplayName *string
	Description *string
	GroupIDs    []string
	Users       []string
	RoleIDs     []string
	Domains     []string
	IsEnabled   *bool
	Revision    int64
}

func (s *Service) PatchRole(ctx context.Context, organizationID string, command PatchRoleCommand) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}
	if err := validatePatchRoleCommand(command); err != nil {
		return err
	}

	var updatedRole *domain.Role
	enabledChanged := false
	_, supportsRoleProjection := s.CasbinManager.(interface {
		CleanupDeletedRole(context.Context, string, string, string, bool) error
	})

	err := (s.UOW.(appuow.TxRunner)).WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// The scoped lookup decides ownership before any mutation, so a
		// cross-tenant id leaves no write and no audit record behind.
		role, err := tx.Roles().GetByIDForOrganization(ctx, command.ID, organizationID)
		if err != nil {
			return err
		}
		wasEnabled := role.IsEnabled
		if locker, ok := tx.Roles().(interface {
			LockByIDForOrganization(context.Context, string, string) error
		}); ok {
			if err := locker.LockByIDForOrganization(ctx, role.ID, organizationID); err != nil {
				return err
			}
		}

		if command.Revision > 0 && role.Revision != command.Revision {
			return apperrors.NewRevisionMismatch("role", role.Revision)
		}

		if command.DisplayName != nil {
			role.DisplayName = *command.DisplayName
		}
		if command.Description != nil {
			role.Description = *command.Description
		}
		if command.GroupIDs != nil {
			role.GroupIDs = append([]string(nil), command.GroupIDs...)
		}
		if command.Users != nil {
			role.Users = append([]string(nil), command.Users...)
		}
		if command.RoleIDs != nil {
			role.RoleIDs = append([]string(nil), command.RoleIDs...)
		}
		if command.Domains != nil {
			role.Domains = append([]string(nil), command.Domains...)
		}
		if command.IsEnabled != nil {
			role.IsEnabled = *command.IsEnabled
		}

		role.UpdatedAt = s.Clock.Now()
		role.Revision++

		if err := tx.Roles().Update(ctx, role); err != nil {
			return err
		}
		if wasEnabled != role.IsEnabled && supportsRoleProjection {
			lister, ok := tx.Users().(interface {
				ListActiveUserIDsByRole(context.Context, string) ([]string, error)
			})
			if !ok {
				return apperrors.NewUnavailable("user store does not support role-change projection")
			}
			userIDs, err := lister.ListActiveUserIDsByRole(ctx, role.ID)
			if err != nil {
				return err
			}
			for _, userID := range userIDs {
				if err := appusers.EnqueueUserRoleProjection(ctx, tx, s.UUID, role.OrganizationID, userID); err != nil {
					return err
				}
			}
		}

		if err := s.embedAuditEvent(
			tx, ctx,
			"", "", "", "", "",
			role.OrganizationID, command.ActorID,
			"role.updated", "Role", role.ID,
			"Role", "role.updated",
			map[string]any{},
		); err != nil {
			return err
		}
		enabledChanged = wasEnabled != role.IsEnabled
		updatedRole = role
		return nil
	})
	if err != nil {
		return err
	}

	// Re-sync Casbin policies after the role update.
	// First remove old policies, then add the updated ones.
	if updatedRole != nil && s.CasbinManager != nil {
		legacyPolicyFieldsChanged := command.RoleIDs != nil || command.Users != nil ||
			command.GroupIDs != nil || command.Domains != nil
		if supportsRoleProjection && enabledChanged && !legacyPolicyFieldsChanged {
			// Enabled/disabled transitions were enqueued per bound user. The
			// worker recomputes the enabled role set and invalidates caches;
			// legacy RemoveRole(roleID) cannot remove user→role.name edges.
			return nil
		}
		if syncErr := s.CasbinManager.RemoveRole(ctx, updatedRole.OrganizationID, updatedRole.ID); syncErr != nil {
			return apperrors.WrapInternal(syncErr, "patch role: casbin cleanup failed")
		}
		if syncErr := s.CasbinManager.SyncRole(ctx, updatedRole.OrganizationID, updatedRole); syncErr != nil {
			return apperrors.WrapInternal(syncErr, "patch role: casbin sync failed")
		}
	}

	return nil
}
