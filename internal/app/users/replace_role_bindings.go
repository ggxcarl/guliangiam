package users

import (
	"context"

	"github.com/guliangiam/guliangiam/internal/app/jml"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// diffRoleIDs 计算替换前后的角色差集（Mover 出站事件用）。
func diffRoleIDs(oldIDs, newIDs []string) (added, removed []string) {
	oldSet := make(map[string]struct{}, len(oldIDs))
	for _, id := range oldIDs {
		oldSet[id] = struct{}{}
	}
	newSet := make(map[string]struct{}, len(newIDs))
	for _, id := range newIDs {
		newSet[id] = struct{}{}
	}
	for _, id := range newIDs {
		if _, ok := oldSet[id]; !ok {
			added = append(added, id)
		}
	}
	for _, id := range oldIDs {
		if _, ok := newSet[id]; !ok {
			removed = append(removed, id)
		}
	}
	return added, removed
}

type ReplaceUserRoleBindingCommand struct {
	RoleID string
}

func (s *Service) ReplaceUserRoleBindings(ctx context.Context, organizationID, userID string, commands []ReplaceUserRoleBindingCommand) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}
	if err := validateReplaceUserRoleBindingCommands(commands); err != nil {
		return err
	}

	if err := runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// {id} comes from the URL: resolve the aggregate through the trusted
		// tenant before replacing any child binding.
		user, err := tx.Users().GetByIDForOrganization(ctx, userID, organizationID)
		if err != nil {
			return err
		}
		locked, err := lockRoleBindingOwner(ctx, tx, userID)
		if err != nil {
			return err
		}
		if locked {
			fresh, err := tx.Users().GetByIDForOrganization(ctx, userID, organizationID)
			if err != nil {
				return err
			}
			user = fresh
			binder, ok := tx.Users().(interface {
				ListRoleBindingsByUser(context.Context, string) ([]userdomain.UserRoleBinding, error)
			})
			if !ok {
				return apperrors.NewUnavailable("user store does not support locked role-binding reads")
			}
			bindings, err := binder.ListRoleBindingsByUser(ctx, userID)
			if err != nil {
				return err
			}
			user.RoleBindings = bindings
		}

		// Role ids are tenant resources: a foreign or missing role must reject
		// the whole replacement before any write or audit.
		for _, command := range commands {
			if _, err := tx.Roles().GetByIDForOrganization(ctx, command.RoleID, organizationID); err != nil {
				return err
			}
		}

		bindings := make([]userdomain.UserRoleBinding, 0, len(commands))
		requested := make(map[string]struct{}, len(commands))
		for _, command := range commands {
			requested[command.RoleID] = struct{}{}
			bindings = append(bindings, userdomain.UserRoleBinding{UserID: userID, RoleID: command.RoleID})
		}
		// The SQL replacement preserves lifecycle-owned JIT rows. Include them
		// in the aggregate used for Mover diffing so saving the ordinary role
		// set does not emit a false role.removed event for a protected grant.
		if locked {
			jitReader, ok := tx.Users().(interface {
				ListJITRoleBindingIDs(context.Context, string) ([]string, error)
			})
			if !ok {
				return apperrors.NewUnavailable("user store does not support JIT role-binding provenance")
			}
			jitRoleIDs, err := jitReader.ListJITRoleBindingIDs(ctx, userID)
			if err != nil {
				return err
			}
			for _, roleID := range jitRoleIDs {
				if _, exists := requested[roleID]; exists {
					continue
				}
				requested[roleID] = struct{}{}
				bindings = append(bindings, userdomain.UserRoleBinding{UserID: userID, RoleID: roleID})
			}
		}

		oldRoleIDs := make([]string, 0, len(user.RoleBindings))
		for _, binding := range user.RoleBindings {
			oldRoleIDs = append(oldRoleIDs, binding.RoleID)
		}
		newRoleIDs := make([]string, 0, len(bindings))
		for _, binding := range bindings {
			newRoleIDs = append(newRoleIDs, binding.RoleID)
		}

		user.RoleBindings = bindings
		user.UpdatedAt = s.Clock.Now()
		user.Revision++

		if err := tx.Users().UpdateForOrganization(ctx, user, organizationID); err != nil {
			return err
		}

		if err := tx.Users().ReplaceRoleBindings(ctx, userID, bindings); err != nil {
			return err
		}

		if err := s.enqueueRoleProjection(ctx, tx, user.OrganizationID, userID); err != nil {
			return err
		}

		if err := s.embedAuditEvent(
			tx,
			ctx,
			user.OrganizationID,
			"",
			"user.role_binding.replaced",
			"User",
			user.ID,
			"user",
			"user.role_binding.replaced",
			map[string]any{},
		); err != nil {
			return err
		}

		if s.JML != nil {
			// Mover（ADR-030）：绑定已落库，JML 做 SoD 双时机复检；
			// 冲突返回 SoDError → 调用方回滚整个替换事务。
			added, removed := diffRoleIDs(oldRoleIDs, newRoleIDs)
			if err := s.JML.OnRoleBindingChanged(ctx, tx, userID, user.OrganizationID, added, removed, jml.SafeUserPayload(user)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}

	s.projectUserRolesAfterCommit(ctx, userID)
	return nil
}
