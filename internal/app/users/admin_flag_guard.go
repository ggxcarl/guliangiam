package users

import (
	"context"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/actorctx"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func effectiveActorID(ctx context.Context, actorID string) string {
	if actorID = strings.TrimSpace(actorID); actorID != "" {
		return actorID
	}
	return strings.TrimSpace(actorctx.FromContext(ctx))
}

// lockAdminFlagMutation obtains the tenant-wide serialization anchor. The
// capability is mandatory for every admin-flag or active-admin transition:
// silently continuing with a non-locking repository would reopen the
// concurrent last-admin race.
func lockAdminFlagMutation(ctx context.Context, tx appuow.UnitOfWork, organizationID string) (userdomain.AdminFlagMutationGuard, error) {
	guard, ok := tx.Users().(userdomain.AdminFlagMutationGuard)
	if !ok {
		return nil, apperrors.NewUnavailable("admin flag mutation guard is not configured")
	}
	if err := guard.LockAdminFlagMutations(ctx, organizationID); err != nil {
		return nil, err
	}
	return guard, nil
}

// rejectIfLastActiveAdmin runs while the organization lock is held and before
// the current transaction changes the target row. The target is still an
// active administrator in the database, so a count of one means this mutation
// would leave the organization with no available administrator.
func rejectIfLastActiveAdmin(ctx context.Context, guard userdomain.AdminFlagMutationGuard, user *userdomain.User) error {
	if user == nil || !user.IsAdmin || userDeactivated(user) {
		return nil
	}
	count, err := guard.CountActiveAdmins(ctx, user.OrganizationID)
	if err != nil {
		return err
	}
	if count <= 1 {
		return apperrors.NewWithMeta(apperrors.CodeConflict,
			"cannot remove or deactivate the last active administrator",
			map[string]any{"reason": "last_active_admin"})
	}
	return nil
}

// RejectLastActiveAdminDeactivation is the shared guard for every management
// or provisioning path that is about to deactivate/delete a currently active
// administrator. The caller must invoke it inside the same transaction as the
// write, after loading the target and before mutating it. Non-admins and
// already-inactive admins return immediately.
func RejectLastActiveAdminDeactivation(ctx context.Context, tx appuow.UnitOfWork, user *userdomain.User) error {
	if user == nil || !user.IsAdmin {
		return nil
	}
	guard, err := lockAdminFlagMutation(ctx, tx, user.OrganizationID)
	if err != nil {
		return err
	}
	// The caller's aggregate may already contain the requested deactivation,
	// and its first read may predate the lock. Reload the persisted target
	// after acquiring the organization lock before deciding whether this is
	// still an active-administrator transition.
	current, err := tx.Users().GetByIDForOrganization(ctx, user.ID, user.OrganizationID)
	if err != nil {
		return err
	}
	return rejectIfLastActiveAdmin(ctx, guard, current)
}

// patchDeactivatesActiveAdmin reports whether the patch changes an active
// administrator into a non-loginable state. This closes the trivial bypass of
// the last-admin guard through status=disabled, forbidden or isDeleted.
func patchDeactivatesActiveAdmin(user *userdomain.User, command PatchUserCommand) bool {
	if user == nil || !user.IsAdmin || userDeactivated(user) {
		return false
	}
	if command.IsForbidden != nil && *command.IsForbidden {
		return true
	}
	if command.IsDeleted != nil && *command.IsDeleted {
		return true
	}
	if command.Status != nil {
		prospective := *user
		prospective.Status = *command.Status
		return userDeactivated(&prospective)
	}
	return false
}
