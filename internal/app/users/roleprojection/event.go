// Package roleprojection contains the transactional event contract shared by
// user and governance write paths. It deliberately has no dependency on the
// users use-case package: IGA writes JIT bindings and must be able to request
// reconciliation without creating an app-layer import cycle.
package roleprojection

import (
	"context"
	"encoding/json"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

const (
	AggregateType = "user_role_projection"
	EventType     = "user.role_bindings.projection_requested"
	MaxAttempts   = 12
)

// Payload carries only identity and deletion fallback fields. The worker
// always reloads current bindings, so repeated or reordered events converge
// to the current database role set instead of replaying stale snapshots.
type Payload struct {
	UserID   string `json:"userId"`
	Deleted  bool   `json:"deleted,omitempty"`
	Username string `json:"username,omitempty"`
	OrgSlug  string `json:"orgSlug,omitempty"`
}

// Enqueue persists a projection request in the caller's business transaction.
func Enqueue(
	ctx context.Context,
	tx appuow.UnitOfWork,
	uuidGenerator platformuuid.Generator,
	organizationID, userID string,
) error {
	return EnqueuePayload(ctx, tx, uuidGenerator, organizationID, Payload{UserID: userID})
}

// EnqueuePayload persists a projection request with optional deleted-user
// subject data for cases where the user row is no longer readable.
func EnqueuePayload(
	ctx context.Context,
	tx appuow.UnitOfWork,
	uuidGenerator platformuuid.Generator,
	organizationID string,
	payload Payload,
) error {
	if uuidGenerator == nil {
		return apperrors.NewInternal("uuid generator unavailable for role projection")
	}
	eventID, err := uuidGenerator.NewString()
	if err != nil {
		return apperrors.WrapInternal(err, "generate role projection event id")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return apperrors.WrapInternal(err, "encode role projection event")
	}
	var orgPtr *string
	if organizationID != "" {
		orgPtr = &organizationID
	}
	return tx.Outbox().Enqueue(ctx, &domainoutbox.OutboxEvent{
		ID: eventID, OrganizationID: orgPtr,
		AggregateType: AggregateType, AggregateID: payload.UserID,
		EventType: EventType, EventVersion: 1,
		Payload: body, Headers: []byte(`{}`), MaxAttempts: MaxAttempts,
	})
}
