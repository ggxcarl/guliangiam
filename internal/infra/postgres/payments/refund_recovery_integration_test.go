//go:build integration

package payments

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

func TestRefundRecoveryScannerAndTenantCASIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing refund recovery test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))

	orgA := uuid.NewString()
	orgB := uuid.NewString()
	payA := uuid.NewString()
	payB := uuid.NewString()
	refundA := "01900000-0000-7000-8000-000000000601"
	refundB := "01900000-0000-7000-8000-000000000602"
	terminalA := "01900000-0000-7000-8000-000000000603"
	now := time.Now().UTC()

	for _, org := range []struct {
		id   string
		slug string
	}{{orgA, "refund-recovery-a-" + orgA}, {orgB, "refund-recovery-b-" + orgB}} {
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2, 'refund recovery verify', 'active', NOW(), NOW(), 1)`, org.id, org.slug)
		require.NoError(t, err)
	}
	for _, payment := range []struct{ id, org string }{{payA, orgA}, {payB, orgB}} {
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.payments
(id, organization_id, name, provider, type, products, currency, price, status, out_order_id, channel_order_no, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, 'refund recovery payment', 'stripe', 'one-time', '[]'::jsonb, 'USD', 100, 'succeeded', $3, 'pi_recovery', NOW(), NOW(), 1)`,
			payment.id, payment.org, "order-"+payment.id)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.pay_refunds WHERE id = ANY($1::uuid[])`, []string{refundA, refundB, terminalA})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.payments WHERE id = ANY($1::uuid[])`, []string{payA, payB})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id = ANY($1::uuid[])`, []string{orgA, orgB})
	})

	repo := NewRefundsRepository(pool)
	for _, item := range []struct {
		id, org, pay, state string
	}{
		{refundA, orgA, payA, domain.RefundStateProcessing},
		{refundB, orgB, payB, domain.RefundStateProcessing},
		{terminalA, orgA, payA, domain.RefundStateSucceeded},
	} {
		refund := &domain.Refund{
			ID: item.id, OrganizationID: item.org, PaymentID: item.pay,
			OutRefundNo: "out-" + item.id, Channel: "stripe", Amount: 10,
			Currency: "USD", State: item.state, RequestedAt: now,
			CreatedAt: now, UpdatedAt: now, Revision: 1,
		}
		require.NoError(t, repo.Create(ctx, refund))
	}
	// reason is nullable in the declared schema. Historical rows may contain
	// NULL even though new writes normally store ''; the recovery projection
	// must coalesce it instead of failing the entire page scan.
	_, err = pool.Exec(ctx, `UPDATE guliangiam.pay_refunds SET reason = NULL WHERE id = $1::uuid`, refundA)
	require.NoError(t, err)
	systemCtx := tenantctx.System(ctx)
	nullReasonPage, err := repo.ListProcessingAfter(systemCtx, "", 10)
	require.NoError(t, err)
	require.Len(t, nullReasonPage, 2)
	for _, item := range nullReasonPage {
		if item.ID == refundA {
			assert.Empty(t, item.Reason)
		}
	}

	firstPage, err := repo.ListProcessingAfter(systemCtx, "", 1)
	require.NoError(t, err)
	require.Len(t, firstPage, 1)
	assert.Equal(t, refundA, firstPage[0].ID)
	secondPage, err := repo.ListProcessingAfter(systemCtx, firstPage[0].ID, 10)
	require.NoError(t, err)
	require.Len(t, secondPage, 1)
	assert.Equal(t, refundB, secondPage[0].ID, "terminal and earlier rows must not reappear")

	strictA := tenantctx.WithTenantScope(ctx, orgA, "", tenantctx.TenantFilterStrict)
	payment, err := NewRepository(pool).GetByIDForOrganization(strictA, payA, orgA)
	require.NoError(t, err)
	assert.Equal(t, "pi_recovery", payment.ChannelOrderNo)
	_, err = NewRepository(pool).GetByIDForOrganization(strictA, payB, orgA)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)

	winner := &domain.Refund{
		ID: refundA, OrganizationID: orgA, State: domain.RefundStateSucceeded,
		ChannelRefundNo: "re-recovery", CompletedAt: &now, UpdatedAt: now,
	}
	changed, err := repo.TransitionStateFrom(strictA, winner, domain.RefundStateProcessing)
	require.NoError(t, err)
	assert.True(t, changed)
	late := &domain.Refund{ID: refundA, OrganizationID: orgA, State: domain.RefundStateFailed, UpdatedAt: now}
	changed, err = repo.TransitionStateFrom(strictA, late, domain.RefundStateProcessing)
	require.NoError(t, err)
	assert.False(t, changed)
	currentA, err := repo.GetByIDForOrganization(strictA, refundA, orgA)
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, currentA.State)
	assert.Equal(t, "re-recovery", currentA.ChannelRefundNo)

	currentB, err := repo.GetByIDForOrganization(
		tenantctx.WithTenantScope(ctx, orgB, "", tenantctx.TenantFilterStrict), refundB, orgB)
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateProcessing, currentB.State)

	// Reproduce the UoW's transaction-local strict GUC on a real PG connection
	// and bind the repository to that tx. This proves the CAS itself is visible
	// under RLS; bootstrap tests separately assert the context handed to UoW.
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT set_config('app.current_role', 'member', true), set_config('app.current_organization_id', $1, true)`, orgB)
	require.NoError(t, err)
	finalRefund := &domain.Refund{
		ID: refundB, OrganizationID: orgB, State: domain.RefundStateFailed,
		ErrorCode: ptrForRecoveryTest("QUERY_FAILED"), ErrorMessage: ptrForRecoveryTest("provider reported failure"),
		CompletedAt: &now, UpdatedAt: now,
	}
	txRefunds := NewRefundsRepository(tx)
	applied, err := txRefunds.TransitionStateFrom(ctx, finalRefund, domain.RefundStateProcessing)
	require.NoError(t, err)
	assert.True(t, applied)
	require.NoError(t, tx.Commit(ctx))
	strictB := tenantctx.WithTenantScope(ctx, orgB, "", tenantctx.TenantFilterStrict)
	currentB, err = repo.GetByIDForOrganization(strictB, refundB, orgB)
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateFailed, currentB.State)
}

func ptrForRecoveryTest(v string) *string { return &v }
