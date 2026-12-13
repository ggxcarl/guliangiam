package users

import (
	"context"
	"encoding/json"
	"log/slog"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	roleprojection "github.com/guliangiam/guliangiam/internal/app/users/roleprojection"
	roledomain "github.com/guliangiam/guliangiam/internal/domain/roles"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// RolePolicyManager keeps Casbin role-inheritance rows aligned with the
// persisted user → role bindings.
//
// Authorization evaluates `g(user, role, org)` from Casbin, not the
// `user_role_bindings` table, so every binding write must re-project the
// user's current role set into the policy store.
type RolePolicyManager interface {
	SyncUserRoles(ctx context.Context, orgID, orgSlug, username string, roleNames []string) error
	CleanupDeletedRole(ctx context.Context, orgID, roleID, roleName string, includeRoleName bool) error
}

// RoleInheritancePolicyManager is implemented by the production Casbin
// manager. It rewrites role→role name edges independently of user rows.
type RoleInheritancePolicyManager interface {
	SyncRoleInheritance(ctx context.Context, orgID, orgSlug string, edges [][2]string, legacyRoleIDs []string) error
}

// PermissionCacheInvalidator is satisfied by app/auth.Service without making
// users depend on auth. Implementations should clear derived menu/action
// permission sets after the policy projection succeeds.
type PermissionCacheInvalidator interface {
	InvalidateAllPermissionCaches()
}

const (
	// RoleProjectionAggregateType routes persistent reconciliation events to
	// RoleProjectionOutboxHandler. It is internal infrastructure, not a public
	// webhook event name.
	RoleProjectionAggregateType = roleprojection.AggregateType
	roleProjectionEventType     = roleprojection.EventType
)

type roleProjectionPayload = roleprojection.Payload

// enqueueRoleProjection must run in the same transaction as the binding fact.
// The worker reloads the latest bindings, so repeated/out-of-order events are
// safe and never replay a stale role list embedded in the event.
func (s *Service) enqueueRoleProjection(ctx context.Context, tx appuow.UnitOfWork, organizationID, userID string) error {
	if s.RolePolicies == nil {
		return nil
	}
	return EnqueueUserRoleProjection(ctx, tx, s.UUID, organizationID, userID)
}

// EnqueueUserRoleProjection lets other application use cases that write
// user-role bindings directly participate in the same durable projection
// protocol. Callers decide whether a policy store is configured.
func EnqueueUserRoleProjection(
	ctx context.Context,
	tx appuow.UnitOfWork,
	uuidGenerator platformuuid.Generator,
	organizationID, userID string,
) error {
	return roleprojection.Enqueue(ctx, tx, uuidGenerator, organizationID, userID)
}

func (s *Service) enqueueDeletedRoleProjection(ctx context.Context, tx appuow.UnitOfWork, organizationID, orgSlug, username, userID string) error {
	return s.enqueueRoleProjectionPayload(ctx, tx, organizationID, roleProjectionPayload{
		UserID: userID, Deleted: true, Username: username, OrgSlug: orgSlug,
	})
}

func (s *Service) enqueueRoleProjectionPayload(ctx context.Context, tx appuow.UnitOfWork, organizationID string, projection roleProjectionPayload) error {
	if s.RolePolicies == nil {
		return nil
	}
	return roleprojection.EnqueuePayload(ctx, tx, s.UUID, organizationID, projection)
}

// projectUserRolesAfterCommit is the fast path. The transactional event is the
// durability boundary: a Casbin/process failure here is logged and retried by
// the worker instead of making an already-committed binding look rolled back.
func (s *Service) projectUserRolesAfterCommit(ctx context.Context, userID string) {
	if s.RolePolicies == nil {
		return
	}
	if err := s.resyncUserRoles(ctx, userID); err != nil {
		slog.WarnContext(ctx, "post-commit role policy projection failed; outbox will retry",
			"user_id", userID, "error", err)
	}
}

func (s *Service) projectDeletedUserRolesAfterCommit(ctx context.Context, orgID, orgSlug, username string) {
	if s.RolePolicies == nil || orgID == "" || orgSlug == "" || username == "" {
		return
	}
	if err := s.RolePolicies.SyncUserRoles(ctx, orgID, orgSlug, username, nil); err != nil {
		slog.WarnContext(ctx, "post-commit deleted role policy cleanup failed; outbox will retry",
			"organization_id", orgID, "username", username, "error", err)
	}
}

// RoleProjectionOutboxHandler reconciles one user's current DB role names into
// Casbin. It executes in a system-scoped transaction because the outbox worker
// has no request tenant context and must read the target organization by the
// user's own ownership row.
type RoleProjectionOutboxHandler struct {
	uow                        appuow.UnitOfWork
	rolePolicies               RolePolicyManager
	PermissionCacheInvalidator PermissionCacheInvalidator
}

func NewRoleProjectionOutboxHandler(uow appuow.UnitOfWork, rolePolicies RolePolicyManager) *RoleProjectionOutboxHandler {
	return &RoleProjectionOutboxHandler{uow: uow, rolePolicies: rolePolicies}
}

func (h *RoleProjectionOutboxHandler) Handle(ctx context.Context, item *platformoutbox.OutboxItem) error {
	if h == nil || h.rolePolicies == nil {
		return platformoutbox.Permanent(apperrors.NewInternal("role projection handler is not configured"))
	}
	if item == nil {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("role projection event is nil"))
	}
	ctx = tenantctx.System(ctx)
	if item.AggregateType == RoleLifecycleAggregateType {
		return h.handleRoleLifecycle(ctx, item)
	}
	if h.uow == nil {
		return platformoutbox.Permanent(apperrors.NewInternal("role projection handler is not configured"))
	}
	var payload roleProjectionPayload
	if err := json.Unmarshal(item.Payload, &payload); err != nil || payload.UserID == "" {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("invalid role projection payload"))
	}
	if payload.Deleted {
		// The user row may already be invisible after soft deletion, so the
		// deletion transaction carries the stable grouping subject and org slug.
		orgID := ""
		if item.OrganizationID != nil {
			orgID = *item.OrganizationID
		}
		if orgID == "" || payload.Username == "" || payload.OrgSlug == "" {
			return platformoutbox.Permanent(apperrors.NewInvalidArgument("deleted role projection is missing organization subject"))
		}
		if err := h.rolePolicies.SyncUserRoles(ctx, orgID, payload.OrgSlug, payload.Username, nil); err != nil {
			return err
		}
		if h.PermissionCacheInvalidator != nil {
			h.PermissionCacheInvalidator.InvalidateAllPermissionCaches()
		}
		return nil
	}
	svc := Service{UOW: h.uow, RolePolicies: h.rolePolicies, PermissionCacheInvalidator: h.PermissionCacheInvalidator}
	return svc.resyncUserRoles(ctx, payload.UserID)
}

// resyncUserRoles reloads a user's role names from the database and rewrites
// their Casbin grouping rows. It is called after binding mutations commit.
func (s *Service) resyncUserRoles(ctx context.Context, userID string) error {
	if s.RolePolicies == nil {
		return nil
	}

	err := runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Serialize projection with user-row mutations. Replace/delete update
		// the same row before replacing child bindings, so holding this lock
		// through both the role read and Casbin write prevents an older read
		// from overwriting a newer binding state on another replica. Events
		// always reload the latest roles; a delayed event therefore converges
		// to the same set instead of replaying its payload snapshot.
		if err := tx.Users().LockByID(ctx, userID); err != nil {
			return err
		}
		user, err := tx.Users().GetByID(ctx, userID)
		if err != nil {
			return err
		}
		organizationID := user.OrganizationID
		username := user.Username

		organization, err := tx.Organizations().GetByID(ctx, organizationID)
		if err != nil {
			return err
		}
		if organization == nil || organization.Slug == "" {
			return apperrors.NewInternal("organization slug missing for casbin role sync")
		}
		// Lock order must match role mutations: organization graph lock first,
		// then individual role rows. Taking role SHARE locks before the
		// organization FOR SHARE could deadlock against update/delete holding
		// the organization exclusive lock and waiting for the role row.
		if graphStore, ok := tx.Roles().(roledomain.GraphRepository); ok {
			if err := graphStore.LockRoleGraphForOrganization(ctx, organizationID); err != nil {
				return err
			}
		}
		if locker, ok := tx.Users().(interface {
			LockRoleBindingsByUser(context.Context, string) error
		}); ok {
			if err := locker.LockRoleBindingsByUser(ctx, userID); err != nil {
				return err
			}
		}

		roleNames, err := ResolveDirectRoleNames(ctx, tx.Roles(), tx.Users(), organizationID, userID)
		if err != nil {
			return err
		}
		if syncErr := s.RolePolicies.SyncUserRoles(ctx, organizationID, organization.Slug, username, roleNames); syncErr != nil {
			return apperrors.WrapInternal(syncErr, "sync casbin role inheritance for user "+username)
		}
		return nil
	})
	if err == nil && s.PermissionCacheInvalidator != nil {
		s.PermissionCacheInvalidator.InvalidateAllPermissionCaches()
	}
	return err
}
