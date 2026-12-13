package crosstenantops

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/cross_tenant_operations"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Repository implements the cross-tenant ticket repository on MySQL. MySQL
// has no RLS; callers are the platform ScopeAuthorizer and ticket services,
// whose actor/scope decisions remain mandatory.
type Repository struct {
	db mysqlshared.DBTX
}

func NewRepository(db mysqlshared.DBTX) Repository { return Repository{db: db} }

var _ domain.TicketRepository = Repository{}

type rowScanner interface{ Scan(dest ...any) error }

func nullString(value *string) sql.NullString {
	if value == nil || *value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}

func nullTime(value *time.Time) sql.NullTime {
	if value == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *value, Valid: true}
}

func scanTicket(row rowScanner) (*domain.Ticket, error) {
	var ticket domain.Ticket
	var scopeID, sourceTenant, approvedBy, traceID, reason sql.NullString
	var approvedAt, usedAt sql.NullTime
	err := row.Scan(
		&ticket.ID, &scopeID, &ticket.ActorID, &sourceTenant, &ticket.TargetTenant,
		&ticket.ResourceType, &ticket.Action, &ticket.RiskLevel, &ticket.Status,
		&approvedBy, &approvedAt, &ticket.ExpiresAt, &usedAt,
		&traceID, &reason, &ticket.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	ticket.ScopeID = stringPtr(scopeID)
	ticket.SourceTenant = stringPtr(sourceTenant)
	ticket.ApprovedBy = stringPtr(approvedBy)
	ticket.TraceID = stringPtr(traceID)
	ticket.Reason = stringPtr(reason)
	if approvedAt.Valid {
		value := approvedAt.Time
		ticket.ApprovedAt = &value
	}
	if usedAt.Valid {
		value := usedAt.Time
		ticket.UsedAt = &value
	}
	return &ticket, nil
}

func stringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func rowsAffected(result sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (r Repository) HasApprovedTicket(ctx context.Context, actorUserID, targetTenant, resourceType, action string) (bool, error) {
	var target any
	if targetTenant != "" {
		target = targetTenant
	}
	var exists bool
	err := r.db.QueryRowContext(ctx, queryHasApprovedTicket,
		actorUserID, target, target, resourceType, resourceType, action, action).Scan(&exists)
	return exists, err
}

func (r Repository) GetByID(ctx context.Context, id string) (*domain.Ticket, error) {
	ticket, err := scanTicket(r.db.QueryRowContext(ctx, queryGetByID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.NewNotFound("cross-tenant operation not found")
	}
	if err != nil {
		return nil, err
	}
	return ticket, nil
}

func (r Repository) Create(ctx context.Context, ticket *domain.Ticket) error {
	_, err := r.db.ExecContext(ctx, queryInsert,
		ticket.ID, nullString(ticket.ScopeID), ticket.ActorID, nullString(ticket.SourceTenant), ticket.TargetTenant,
		ticket.ResourceType, ticket.Action, ticket.RiskLevel, ticket.Status,
		nullString(ticket.ApprovedBy), nullTime(ticket.ApprovedAt), ticket.ExpiresAt, nullTime(ticket.UsedAt),
		nullString(ticket.TraceID), nullString(ticket.Reason), ticket.CreatedAt,
	)
	return err
}

func (r Repository) Approve(ctx context.Context, ticketID, approverPlatformAdminID string) error {
	n, err := rowsAffected(r.db.ExecContext(ctx, queryApprove, approverPlatformAdminID, ticketID))
	if err != nil {
		return err
	}
	if n == 0 {
		return apperrors.NewForbidden("cannot approve: ticket not found or not pending")
	}
	return nil
}

func (r Repository) Reject(ctx context.Context, ticketID, reason string) error {
	n, err := rowsAffected(r.db.ExecContext(ctx, queryReject, reason, ticketID))
	if err != nil {
		return err
	}
	if n == 0 {
		return apperrors.NewForbidden("cannot reject: ticket not found or not pending")
	}
	return nil
}

func (r Repository) MarkUsed(ctx context.Context, ticketID string) error {
	n, err := rowsAffected(r.db.ExecContext(ctx, queryMarkUsed, ticketID))
	if err != nil {
		return err
	}
	if n == 0 {
		return apperrors.NewForbidden("cannot mark used: ticket not found or not approved")
	}
	return nil
}

func (r Repository) list(ctx context.Context, query string, args ...any) ([]*domain.Ticket, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]*domain.Ticket, 0)
	for rows.Next() {
		ticket, scanErr := scanTicket(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, ticket)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r Repository) ListByActor(ctx context.Context, actorUserID, status string) ([]*domain.Ticket, error) {
	return r.list(ctx, queryListByActor, actorUserID, status, status)
}

func (r Repository) ListByScope(ctx context.Context, scopeID string) ([]*domain.Ticket, error) {
	return r.list(ctx, queryListByScope, scopeID)
}
