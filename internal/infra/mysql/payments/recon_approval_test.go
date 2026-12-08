package payments

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func reconApprovalAuditFixture(original string) (*domainrecords.Record, *domainoutbox.OutboxEvent, error) {
	now := time.Now().UTC()
	record := &domainrecords.Record{
		ID: "audit-1", OrganizationID: testOrgID6, ActorID: "approver-1",
		Action: "payment.recon.item.approved", ResourceType: "pay_recon_item",
		ResourceID: "item-1", Surface: domainrecords.SurfaceManagement, CreatedAt: now,
		Metadata: map[string]any{"originalOperator": original},
	}
	event := &domainoutbox.OutboxEvent{
		ID: "audit-1", OrganizationID: stringPtr(testOrgID6), AggregateType: "pay_recon_item",
		AggregateID: "item-1", EventType: "payment.recon.item.approved", Payload: []byte(`{}`),
		AvailableAt: now,
	}
	return record, event, nil
}

func stringPtr(value string) *string { return &value }

func TestReconApproveWithAuditMySQLRollsBackWhenRecordInsertFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(reconItemApproveForOrganization)).
		WithArgs("approver-1", sqlmock.AnyArg(), "item-1", "approver-1", testOrgID6).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(reconItemResolvedBy)).
		WithArgs("item-1").
		WillReturnRows(sqlmock.NewRows([]string{"resolved_by"}).AddRow("resolver-1"))
	mock.ExpectExec("INSERT INTO `records`").
		WillReturnError(errors.New("audit unavailable"))
	mock.ExpectRollback()

	repo := NewReconRepository(db)
	original, err := repo.ApproveItemWithAudit(context.Background(), "item-1", testOrgID6, "approver-1", reconApprovalAuditFixture)
	require.ErrorContains(t, err, "audit unavailable")
	assert.Empty(t, original)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReconApproveWithAuditMySQLCommitsRecordAndOutbox(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(reconItemApproveForOrganization)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(reconItemResolvedBy)).
		WithArgs("item-1").
		WillReturnRows(sqlmock.NewRows([]string{"resolved_by"}).AddRow("resolver-1"))
	mock.ExpectExec("INSERT INTO `records`").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `outbox`").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	repo := NewReconRepository(db)
	original, err := repo.ApproveItemWithAudit(context.Background(), "item-1", testOrgID6, "approver-1", reconApprovalAuditFixture)
	require.NoError(t, err)
	assert.Equal(t, "resolver-1", original)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestReconApproveWithAuditMySQLPreservesApprovalBusinessError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(reconItemApproveForOrganization)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	repo := NewReconRepository(db)
	_, err = repo.ApproveItemWithAudit(context.Background(), "item-1", testOrgID6, "approver-1", reconApprovalAuditFixture)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}
