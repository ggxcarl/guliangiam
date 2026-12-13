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

	err := (s.UOW.(appuow.TxRunner)).WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		if err := lockRoleMutation(ctx, tx, organizationID); err != nil {
			return err
		}
		// The scoped lookup decides ownership before any mutation, so a
		// cross-tenant id leaves no write and no audit record behind.
		role, err := tx.Roles().GetByIDForOrganization(ctx, command.ID, organizationID)
		if err != nil {
			return err
		}
		if locker, ok := tx.Roles().(interface {
			LockByIDForOrganization(context.Context, string, string) error
		}); ok {
			if err := locker.LockByIDForOrganization(ctx, role.ID, organizationID); err != nil {
				return err
			}
			// The initial ownership read precedes the organization lock. Re-read
			// after row locking so a concurrent update cannot be overwritten by
			// stale collections or a stale revision decision.
			role, err = tx.Roles().GetByIDForOrganization(ctx, command.ID, organizationID)
			if err != nil {
				return err
			}
		}
		wasEnabled := role.IsEnabled
		oldParentIDs := append([]string(nil), role.RoleIDs...)

		if command.Revision > 0 && role.Revision != command.Revision {
			return apperrors.NewRevisionMismatch("role", role.Revision)
		}

		if command.RoleIDs != nil {
			graph, _, graphAvailable, err := loadRoleGraph(ctx, tx, organizationID)
			if err != nil {
				return err
			}
			if err := validateParentIDs(graph, role.ID, command.RoleIDs, graphAvailable); err != nil {
				return err
			}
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
		enabledChanged := wasEnabled != role.IsEnabled
		parentsChanged := command.RoleIDs != nil && !sameStringSet(oldParentIDs, role.RoleIDs)
		if (enabledChanged || parentsChanged) && s.CasbinManager != nil {
			// Build the post-update graph so descendants of this role are also
			// invalidated when a parent edge or enabled state changes.
			graph, _, graphAvailable, err := loadRoleGraph(ctx, tx, organizationID)
			if err != nil {
				return err
			}
			if graphAvailable {
				// The just-updated entity may not be reflected by a test double or
				// read replica; overlay it explicitly in the in-memory graph.
				all := graphRolesForOverlay(graph)
				replaced := false
				for i, candidate := range all {
					if candidate != nil && candidate.ID == role.ID {
						all[i] = role
						replaced = true
						break
					}
				}
				if !replaced {
					all = append(all, role)
				}
				graph = domain.NewGraph(all)
				if err := enqueueAffectedUserProjections(ctx, tx, s.UUID, role.OrganizationID, role.ID, graph); err != nil {
					return err
				}
				if err := appusers.EnqueueRoleLifecycleProjection(ctx, tx, s.UUID, role.OrganizationID, appusers.RoleLifecyclePayload{
					RoleID: role.ID, Action: appusers.RoleLifecycleGraphChanged,
				}); err != nil {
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
		updatedRole = role
		return nil
	})
	if err != nil {
		return err
	}

	// Enabled and parent-edge changes are projected from the committed role
	// graph to every directly bound user (including descendants). The durable
	// outbox event, not the legacy role-ID SyncRole path, is authoritative:
	// role IDs never were the request-time user grouping subjects. Other
	// legacy fields keep their existing compatibility synchronization.
	if updatedRole != nil && s.CasbinManager != nil {
		legacyPolicyFieldsChanged := command.Users != nil ||
			command.GroupIDs != nil || command.Domains != nil
		if legacyPolicyFieldsChanged {
			if syncErr := s.CasbinManager.RemoveRole(ctx, updatedRole.OrganizationID, updatedRole.ID); syncErr != nil {
				return apperrors.WrapInternal(syncErr, "patch role: casbin cleanup failed")
			}
			if syncErr := s.CasbinManager.SyncRole(ctx, updatedRole.OrganizationID, updatedRole); syncErr != nil {
				return apperrors.WrapInternal(syncErr, "patch role: casbin sync failed")
			}
		}
	}

	return nil
}
