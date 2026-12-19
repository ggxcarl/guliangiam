package payments

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefundsRepository_ListProcessingAfterBindsCursorAndLimit(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	now := time.Now().UTC()
	columns := []string{
		"id", "organization_id", "payment_id", "out_refund_no", "channel", "amount",
		"currency", "reason", "state", "channel_refund_no", "error_code",
		"error_message", "requested_at", "completed_at", "created_at", "updated_at", "revision",
	}
	mock.ExpectQuery(regexp.QuoteMeta(refundListProcessingAfter)).
		WithArgs("01900000-0000-7000-8000-000000000500", 25).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			"01900000-0000-7000-8000-000000000501", "01900000-0000-7000-8000-000000000200",
			"01900000-0000-7000-8000-000000000502", "idem-1", "stripe", "20.0000",
			"USD", "", domain.RefundStateProcessing, "re-1", nil, nil,
			now, nil, now, now, 4,
		))
	items, err := NewRefundsRepository(db).ListProcessingAfter(context.Background(),
		"01900000-0000-7000-8000-000000000500", 25)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "idem-1", items[0].OutRefundNo)
	assert.Equal(t, 20.0, items[0].Amount)
	assert.Equal(t, domain.RefundStateProcessing, items[0].State)
	assert.EqualValues(t, 4, items[0].Revision)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRefundsRepository_ListProcessingAfterScansNullReason(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	now := time.Now().UTC()
	mock.ExpectQuery(regexp.QuoteMeta(refundListProcessingAfter)).
		WithArgs("00000000-0000-0000-0000-000000000000", 50).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "payment_id", "out_refund_no", "channel", "amount",
			"currency", "reason", "state", "channel_refund_no", "error_code",
			"error_message", "requested_at", "completed_at", "created_at", "updated_at", "revision",
		}).AddRow(
			"01900000-0000-7000-8000-000000000501", "01900000-0000-7000-8000-000000000200",
			"01900000-0000-7000-8000-000000000502", "idem-null-reason", "stripe", "20.0000",
			"USD", nil, domain.RefundStateProcessing, nil, nil, nil,
			now, nil, now, now, 2,
		))
	items, err := NewRefundsRepository(db).ListProcessingAfter(context.Background(), "", 50)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Empty(t, items[0].Reason)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRefundsRepository_ListProcessingAfterDefaultsEmptyCursor(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	mock.ExpectQuery(regexp.QuoteMeta(refundListProcessingAfter)).
		WithArgs("00000000-0000-0000-0000-000000000000", 50).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "payment_id", "out_refund_no", "channel", "amount",
			"currency", "reason", "state", "channel_refund_no", "error_code",
			"error_message", "requested_at", "completed_at", "created_at", "updated_at", "revision",
		}))
	items, err := NewRefundsRepository(db).ListProcessingAfter(context.Background(), "", 0)
	require.NoError(t, err)
	assert.Empty(t, items)
	require.NoError(t, mock.ExpectationsWereMet())
}
