//go:build integration

package payments

import (
	"context"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/testutil"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func TestRefundTransitionStateFromIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx := context.Background()
	tc := testutil.SetupPostgres(ctx, t)
	defer tc.Cleanup(ctx)
	pool := tc.ConnectPool(ctx, t)
	defer pool.Close()
	require.NoError(t, testutil.TruncateAllAndSeedOrganization(ctx, pool))

	const (
		orgID     = testutil.TestOrganizationID
		paymentID = "01900000-0000-7000-8000-000000000501"
		refundID  = "01900000-0000-7000-8000-000000000502"
	)
	_, err := pool.Exec(ctx, `INSERT INTO guliangiam.payments (id, organization_id, name)
VALUES ($1::uuid, $2::uuid, 'refund-cas-payment')`, paymentID, orgID)
	require.NoError(t, err)

	now := time.Now().UTC()
	repo := NewRefundsRepository(pool)
	refund := &domain.Refund{
		ID: refundID, OrganizationID: orgID, PaymentID: paymentID,
		OutRefundNo: refundID, Channel: "stripe", Amount: 10, Currency: "CNY",
		State: domain.RefundStateRequested, RequestedAt: now,
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	require.NoError(t, repo.Create(ctx, refund))

	claimWinner := &domain.Refund{ID: refundID, OrganizationID: orgID, State: domain.RefundStateProcessing, UpdatedAt: now}
	changed, err := repo.TransitionStateFrom(ctx, claimWinner, domain.RefundStateRequested)
	require.NoError(t, err)
	require.True(t, changed)
	require.EqualValues(t, 2, claimWinner.Revision)

	claimLoser := &domain.Refund{ID: refundID, OrganizationID: orgID, State: domain.RefundStateProcessing, UpdatedAt: now}
	changed, err = repo.TransitionStateFrom(ctx, claimLoser, domain.RefundStateRequested)
	require.NoError(t, err)
	require.False(t, changed, "a second worker must not win the requested→processing claim")

	completed := now
	result := &domain.Refund{
		ID: refundID, OrganizationID: orgID, State: domain.RefundStateSucceeded,
		ChannelRefundNo: "ch-refund-pg", CompletedAt: &completed, UpdatedAt: now,
	}
	changed, err = repo.TransitionStateFrom(ctx, result, domain.RefundStateProcessing)
	require.NoError(t, err)
	require.True(t, changed)
	require.EqualValues(t, 3, result.Revision)

	late := &domain.Refund{ID: refundID, OrganizationID: orgID, State: domain.RefundStateFailed, UpdatedAt: now}
	changed, err = repo.TransitionStateFrom(ctx, late, domain.RefundStateProcessing)
	require.NoError(t, err)
	require.False(t, changed)
	current, err := repo.GetByIDForOrganization(ctx, refundID, orgID)
	require.NoError(t, err)
	require.Equal(t, domain.RefundStateSucceeded, current.State)
	require.EqualValues(t, 3, current.Revision)
	require.Equal(t, "ch-refund-pg", current.ChannelRefundNo)
	require.NotNil(t, current.CompletedAt)

	foreign := &domain.Refund{ID: refundID, OrganizationID: "01900000-0000-7000-8000-000000000999", State: domain.RefundStateFailed}
	_, err = repo.TransitionStateFrom(ctx, foreign, domain.RefundStateSucceeded)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}
