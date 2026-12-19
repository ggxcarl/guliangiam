package users

import (
	"context"
	"encoding/json"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	roledomain "github.com/guliangiam/guliangiam/internal/domain/roles"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

const (
	// RoleLifecycleAggregateType routes terminal role-delete cleanup events.
	RoleLifecycleAggregateType = "role_lifecycle_projection"
	roleLifecycleEventType     = "user.role_bindings.lifecycle_projection_requested"

	RoleLifecycleDeleted = "deleted"
	// RoleLifecycleGraphChanged requests a full tenant role-graph rewrite. The
	// payload carries no stale edge list: the worker reloads current roles.
	RoleLifecycleGraphChanged = "graph_changed"
)

func (h *RoleProjectionOutboxHandler) handleRoleLifecycle(ctx context.Context, item *platformoutbox.OutboxItem) error {
	var payload RoleLifecyclePayload
	if err := json.Unmarshal(item.Payload, &payload); err != nil || payload.RoleID == "" {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("invalid role lifecycle payload"))
	}
	if payload.Action != RoleLifecycleDeleted && payload.Action != RoleLifecycleGraphChanged {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("invalid role lifecycle action"))
	}
	if payload.Action == RoleLifecycleDeleted && payload.RoleName == "" {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("invalid deleted role lifecycle payload"))
	}
	if item.OrganizationID == nil || *item.OrganizationID == "" {
		return platformoutbox.Permanent(apperrors.NewInvalidArgument("role lifecycle event missing organization"))
	}
	if h.uow == nil {
		return platformoutbox.Permanent(apperrors.NewInternal("role lifecycle handler has no unit of work"))
	}
	orgID := *item.OrganizationID
	return runInTx(ctx, h.uow, func(ctx context.Context, tx appuow.UnitOfWork) error {
		roles := tx.Roles()
		locker, ok := roles.(interface {
			LockOrganizationForRoleMutations(context.Context, string) error
		})
		if !ok {
			return apperrors.NewUnavailable("role store does not support organization role locks")
		}
		if err := locker.LockOrganizationForRoleMutations(ctx, orgID); err != nil {
			return err
		}
		if payload.Action == RoleLifecycleGraphChanged {
			return h.syncRoleGraph(ctx, tx, orgID)
		}
		checker, ok := roles.(interface {
			ExistsByNameForOrganization(context.Context, string, string) (bool, error)
		})
		if !ok {
			return apperrors.NewUnavailable("role store does not support name-reuse checks")
		}
		nameExists, err := checker.ExistsByNameForOrganization(ctx, orgID, payload.RoleName)
		if err != nil {
			return err
		}
		if nameExists {
			// The name now belongs to a new role generation. Any name-based
			// cleanup could delete its live user edges; leave all historical
			// role-ID residue to the separate reconciliation gap (OPEN-API-111).
			return nil
		}
		// Keep the organization lock until Casbin cleanup finishes. Creation of
		// the same name waits for this transaction and is checked by later events.
		return h.rolePolicies.CleanupDeletedRole(ctx, orgID, payload.RoleID, payload.RoleName, true)
	})
}

func (h *RoleProjectionOutboxHandler) syncRoleGraph(ctx context.Context, tx appuow.UnitOfWork, orgID string) error {
	manager, ok := h.rolePolicies.(RoleInheritancePolicyManager)
	if !ok {
		// Older/test policy managers only implement user projection. There is
		// nothing for them to rewrite; production Casbin managers do.
		return nil
	}
	graphStore, ok := tx.Roles().(roledomain.GraphRepository)
	if !ok {
		return apperrors.NewUnavailable("role store does not support inheritance graph reads")
	}
	if err := graphStore.LockRoleGraphForOrganization(ctx, orgID); err != nil {
		return err
	}
	all, err := graphStore.ListAllForOrganization(ctx, orgID)
	if err != nil {
		return err
	}
	org, err := tx.Organizations().GetByID(ctx, orgID)
	if err != nil {
		return err
	}
	if org == nil || org.Slug == "" {
		return apperrors.NewInternal("organization slug missing for role inheritance projection")
	}
	legacyIDs := make([]string, 0, len(all))
	for _, role := range all {
		if role != nil && role.ID != "" {
			legacyIDs = append(legacyIDs, role.ID)
		}
	}
	if err := manager.SyncRoleInheritance(ctx, orgID, org.Slug, roledomain.NewGraph(all).InheritanceEdges(), legacyIDs); err != nil {
		return err
	}
	if h.PermissionCacheInvalidator != nil {
		h.PermissionCacheInvalidator.InvalidateAllPermissionCaches()
	}
	return nil
}

type RoleLifecyclePayload struct {
	RoleID   string `json:"roleId"`
	RoleName string `json:"roleName"`
	Action   string `json:"action"`
}

// EnqueueRoleLifecycleProjection persists role-level cleanup in the same
// transaction as the role mutation. The worker removes grouping rows by both
// role ID (legacy role-inheritance shape) and role name (user bindings).
func EnqueueRoleLifecycleProjection(
	ctx context.Context,
	tx appuow.UnitOfWork,
	uuidGenerator platformuuid.Generator,
	organizationID string,
	payload RoleLifecyclePayload,
) error {
	if uuidGenerator == nil {
		return apperrors.NewInternal("uuid generator unavailable for role lifecycle projection")
	}
	if payload.RoleID == "" || (payload.Action != RoleLifecycleDeleted && payload.Action != RoleLifecycleGraphChanged) {
		return apperrors.NewInvalidArgument("invalid role lifecycle projection payload")
	}
	if payload.Action == RoleLifecycleDeleted && payload.RoleName == "" {
		return apperrors.NewInvalidArgument("deleted role lifecycle payload requires roleName")
	}
	eventID, err := uuidGenerator.NewString()
	if err != nil {
		return apperrors.WrapInternal(err, "generate role lifecycle event id")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return apperrors.WrapInternal(err, "encode role lifecycle event")
	}
	var orgPtr *string
	if organizationID != "" {
		orgPtr = &organizationID
	}
	return tx.Outbox().Enqueue(ctx, &domainoutbox.OutboxEvent{
		ID: eventID, OrganizationID: orgPtr,
		AggregateType: RoleLifecycleAggregateType, AggregateID: payload.RoleID,
		EventType: roleLifecycleEventType, EventVersion: 1,
		Payload: body, Headers: []byte(`{}`), MaxAttempts: 12,
	})
}
