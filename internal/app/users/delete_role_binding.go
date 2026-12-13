package users

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// DeleteUserRoleBinding removes a role binding from a user.
func (s *Service) DeleteUserRoleBinding(ctx context.Context, organizationID, userID, roleID string) error {
	if strings.TrimSpace(userID) == "" {
		return apperrors.NewInvalidArgument("userID is required")
	}
	if strings.TrimSpace(roleID) == "" {
		return apperrors.NewInvalidArgument("roleID is required")
	}

	authorizedUser, err := s.mutateUserLinksWithUser(ctx, organizationID, userID, "user.role_binding.removed",
		func(user *userdomain.User) bool {
			bindings := make([]userdomain.UserRoleBinding, 0, len(user.RoleBindings))
			found := false
			for _, b := range user.RoleBindings {
				if b.RoleID == roleID {
					found = true
					continue
				}
				bindings = append(bindings, b)
			}
			user.RoleBindings = bindings
			return found
		},
		func(ctx context.Context, tx appuow.UnitOfWork, user *userdomain.User) error {
			if err := tx.Users().ReplaceRoleBindings(ctx, userID, user.RoleBindings); err != nil {
				return err
			}
			// The binding replacement and its durable projection request must
			// commit or roll back together.
			return s.enqueueRoleProjection(ctx, tx, user.OrganizationID, user.ID)
		},
		func(ctx context.Context, tx appuow.UnitOfWork, user *userdomain.User) error {
			if locker, ok := tx.Users().(interface {
				LockByID(context.Context, string) error
			}); ok {
				if err := locker.LockByID(ctx, userID); err != nil {
					return err
				}
				fresh, err := tx.Users().GetByIDForOrganization(ctx, userID, organizationID)
				if err != nil {
					return err
				}
				*user = *fresh
				if binder, ok := tx.Users().(interface {
					ListRoleBindingsByUser(context.Context, string) ([]userdomain.UserRoleBinding, error)
				}); ok {
					bindings, err := binder.ListRoleBindingsByUser(ctx, userID)
					if err != nil {
						return err
					}
					user.RoleBindings = bindings
				}
			}
			// MySQL aggregates do not eager-load role bindings, so check the
			// source row before the generic collection filter returns 404.
			reader, ok := tx.Users().(interface {
				ListJITRoleBindingIDs(context.Context, string) ([]string, error)
			})
			if !ok {
				return nil
			}
			jitRoleIDs, err := reader.ListJITRoleBindingIDs(ctx, userID)
			if err != nil {
				return err
			}
			for _, jitRoleID := range jitRoleIDs {
				if jitRoleID == roleID {
					return apperrors.NewConflict("role binding is a time-boxed JIT grant; revoke its access lifecycle instead")
				}
			}
			return nil
		})
	if err != nil {
		// The database deletion and audit may already have committed before a
		// failed Casbin projection. A retry finds no binding, but that is also
		// indistinguishable from a foreign roleID on the first request. Keep
		// the original 404 contract and opportunistically re-project the
		// authorized existing user's current roles; never turn a missing child
		// into success or let a policy-store outage mask the 404.
		if errors.Is(err, errUserLinkNotFound) && authorizedUser != nil {
			if syncErr := s.resyncUserRoles(ctx, userID); syncErr != nil {
				slog.WarnContext(ctx, "delete role binding: policy resync after missing link failed",
					"user_id", userID, "organization_id", organizationID, "error", syncErr)
			}
		}
		return err
	}
	s.projectUserRolesAfterCommit(ctx, userID)
	return nil
}
