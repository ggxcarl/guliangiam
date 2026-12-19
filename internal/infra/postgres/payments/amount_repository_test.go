package payments

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

func TestRepository_CreateBindsCanonicalDecimalText(t *testing.T) {
	var captured []any
	repo := NewRepository(&shared.MockDBTX{ExecFn: func(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
		captured = args
		return pgconn.NewCommandTag("INSERT 1"), nil
	}})
	require.NoError(t, repo.Create(context.Background(), &domain.Payment{Price: 0.3}))
	require.Greater(t, len(captured), 11)
	require.Equal(t, "0.3000", captured[11])
}

func TestRefundLockScansDecimalTextWithoutLosingPrecision(t *testing.T) {
	repo := NewRefundsRepository(&shared.MockDBTX{QueryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
		return &mockScannerEx{values: []any{
			"0.1", "0.2", "9999999999.9999", domain.StateSucceeded, "stripe", "out-1", "ch-1", "USD",
		}}
	}})
	locked, err := repo.LockPaymentForRefund(context.Background(), "pay-1")
	require.NoError(t, err)
	require.Equal(t, 0.1, locked.RefundedAmount)
	require.Equal(t, 0.2, locked.RefundingAmount)
	require.Equal(t, 9999999999.9999, locked.Price)
	require.Equal(t, "ch-1", locked.ChannelOrderNo)
}
