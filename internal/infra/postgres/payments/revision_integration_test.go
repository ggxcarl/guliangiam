package payments_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	postgrespayments "github.com/guliangiam/guliangiam/internal/infra/postgres/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestPaymentManagementCASAndInternalUpdatePostgres(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL payment CAS evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing payment CAS test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	orgID := uuid.NewString()
	paymentID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2, 'Payment CAS org', 'active', NOW(), NOW(), 1)`, orgID, "pay-cas-"+orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.payments
(id, organization_id, name, display_name, provider, type, products, currency, price, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, 'cas-payment', 'CAS payment', 'test', 'one-time', '[]'::jsonb, 'CNY', 100, 'created', NOW(), NOW(), 1)`,
		paymentID, orgID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.payments WHERE id=$1::uuid", paymentID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.organizations WHERE id=$1::uuid", orgID)
	})

	repo := postgrespayments.NewRepository(pool)
	first, err := repo.GetByIDForOrganization(ctx, paymentID, orgID)
	require.NoError(t, err)
	stale, err := repo.GetByIDForOrganization(ctx, paymentID, orgID)
	require.NoError(t, err)

	first.DisplayName = "management writer"
	first.Revision++
	require.NoError(t, repo.UpdateExpectedRevision(ctx, first))

	stale.DisplayName = "stale management writer"
	stale.Revision++
	err = repo.UpdateExpectedRevision(ctx, stale)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	require.EqualValues(t, 2, appErr.Meta["revision"])

	// Internal callback/state advancement intentionally keeps its non-client
	// update path and must not be blocked by the management CAS method.
	internal, err := repo.GetByID(ctx, paymentID)
	require.NoError(t, err)
	internal.State = domain.StateSucceeded
	internal.Revision++
	require.NoError(t, repo.Update(ctx, internal))
	current, err := repo.GetByIDForOrganization(ctx, paymentID, orgID)
	require.NoError(t, err)
	require.Equal(t, domain.StateSucceeded, current.State)
	require.EqualValues(t, 3, current.Revision)

	late := &domain.Payment{
		ID: paymentID, OrganizationID: orgID, State: domain.StateFailed,
		Message: "late failure", ChannelOrderNo: "late-channel", UpdatedAt: time.Now().UTC(),
	}
	changed, err := repo.TransitionStateFrom(ctx, late, domain.StateProcessing)
	require.NoError(t, err)
	require.False(t, changed, "a late worker must not overwrite the succeeded state")
	current, err = repo.GetByIDForOrganization(ctx, paymentID, orgID)
	require.NoError(t, err)
	require.Equal(t, domain.StateSucceeded, current.State)
	require.NotEqual(t, "late failure", current.Message)
	require.NotEqual(t, "late-channel", current.ChannelOrderNo)

	// A successful conditional advance persists callback-owned fields while
	// leaving charge-claim counters untouched.
	_, err = pool.Exec(ctx, `UPDATE guliangiam.payments
SET status='processing', attempt_count=4, last_error_message='claim-error'
WHERE id=$1::uuid`, paymentID)
	require.NoError(t, err)
	advance := &domain.Payment{
		ID: paymentID, OrganizationID: orgID, State: domain.StateSucceeded,
		Message: "paid", OutOrderId: "out-order-1", ChannelOrderNo: "channel-order-1",
		UpdatedAt: time.Now().UTC(),
	}
	changed, err = repo.TransitionStateFrom(ctx, advance, domain.StateProcessing)
	require.NoError(t, err)
	require.True(t, changed)
	current, err = repo.GetByIDForOrganization(ctx, paymentID, orgID)
	require.NoError(t, err)
	require.Equal(t, "out-order-1", current.OutOrderId)
	require.Equal(t, "channel-order-1", current.ChannelOrderNo)
	require.Equal(t, "paid", current.Message)
	require.Equal(t, 4, current.AttemptCount)
	require.Equal(t, "claim-error", current.LastErrorMessage)
}
