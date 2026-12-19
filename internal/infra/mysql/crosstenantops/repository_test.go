package crosstenantops

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/cross_tenant_operations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func TestHasApprovedTicketBindsRepeatedFilters(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta(queryHasApprovedTicket)).
		WithArgs("actor", nil, nil, "users", "users", "impersonate", "impersonate").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	ok, err := NewRepository(db).HasApprovedTicket(context.Background(), "actor", "", "users", "impersonate")
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTicketLifecycleAndNullableScan(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	now := time.Now().UTC()
	cols := []string{"id", "scope_id", "actor_id", "source_tenant", "target_tenant", "resource_type", "action", "risk_level", "status", "approved_by", "approved_at", "expires_at", "used_at", "trace_id", "reason", "created_at"}
	mock.ExpectQuery(regexp.QuoteMeta(queryGetByID)).WithArgs("ticket-1").WillReturnRows(
		sqlmock.NewRows(cols).AddRow("ticket-1", nil, "actor", nil, "target", "users", "impersonate", "critical", "pending", nil, nil, now.Add(time.Hour), nil, "trace", nil, now))
	ticket, err := NewRepository(db).GetByID(context.Background(), "ticket-1")
	require.NoError(t, err)
	require.Nil(t, ticket.ScopeID)
	require.Nil(t, ticket.ApprovedBy)
	require.Equal(t, "trace", *ticket.TraceID)

	mock.ExpectExec(regexp.QuoteMeta(queryApprove)).WithArgs("admin", "ticket-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, NewRepository(db).Approve(context.Background(), "ticket-1", "admin"))
	mock.ExpectExec(regexp.QuoteMeta(queryMarkUsed)).WithArgs("ticket-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, NewRepository(db).MarkUsed(context.Background(), "ticket-1"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetByIDNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta(queryGetByID)).WithArgs("missing").
		WillReturnError(sql.ErrNoRows)
	_, err = NewRepository(db).GetByID(context.Background(), "missing")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
	require.NoError(t, mock.ExpectationsWereMet())
}

var _ domain.TicketRepository = Repository{}
