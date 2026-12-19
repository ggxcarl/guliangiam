package auth

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
)

// UserRoleProjectionManager is the narrow Casbin grouping port needed by the
// signup/invitation transaction. *casbin.Manager satisfies both this and the
// broader policy-query interface used by permissions_query.go.
type UserRoleProjectionManager interface {
	SyncUserRoles(ctx context.Context, orgID, orgSlug, username string, roleNames []string) error
}

func enqueueSignupRoleProjection(
	ctx context.Context,
	tx appuow.UnitOfWork,
	svc *Service,
	organizationID, userID string,
) error {
	if svc.UserRolePolicies == nil {
		return nil
	}
	return appusers.EnqueueUserRoleProjection(
		ctx, tx, svc.UUIDGenerator, organizationID, userID,
	)
}
