package payments_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	mysqlpayments "github.com/guliangiam/guliangiam/internal/infra/mysql/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestPaymentManagementCASAndInternalUpdateMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL payment CAS evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing payment CAS test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.PingContext(ctx))

	orgID := uuid.NewString()
	paymentID := uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status, created_at, updated_at, revision)
VALUES (?, ?, 'Payment CAS org', 'active', NOW(6), NOW(6), 1)`, orgID, "pay-cas-"+orgID)
	require.NoError(t, err)
	userID := uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, status, created_at, updated_at)
VALUES (?, ?, ?, 'active', NOW(6), NOW(6))`, userID, orgID, "cas-pay-"+userID)
	require.NoError(t, err)
	orderID := uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO orders (id, organization_id, name, display_name, user_id, price, status, created_at, updated_at, revision)
VALUES (?, ?, ?, 'CAS order', ?, 100, 'created', NOW(6), NOW(6), 1)`, orderID, orgID, "cas-order-"+orderID, userID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO payments
(id, organization_id, name, display_name, provider, type, products, currency, price, user_id, order_id, status, created_at, updated_at, revision)
VALUES (?, ?, 'cas-payment', 'CAS payment', 'test', 'one-time', JSON_ARRAY(), 'CNY', 100, ?, ?, 'created', NOW(6), NOW(6), 1)`,
		paymentID, orgID, userID, orderID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM payments WHERE id=?", paymentID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM orders WHERE id=?", orderID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM users WHERE id=?", userID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id=?", orgID)
	})

	repo := mysqlpayments.NewRepository(db)
	// Seed settlement fields before the management read. The extended single
	// row projection and CAS write set must preserve them byte-for-byte.
	_, err = db.ExecContext(ctx, `UPDATE payments
SET channel_order_no='preset-channel', attempt_count=2,
    last_error_code='PRESET', last_error_message='preset-error'
WHERE id=?`, paymentID)
	require.NoError(t, err)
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
	var preservedChannel, preservedCode, preservedMessage string
	var preservedAttempts int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT channel_order_no, attempt_count, last_error_code, last_error_message
		 FROM payments WHERE id=?`, paymentID).
		Scan(&preservedChannel, &preservedAttempts, &preservedCode, &preservedMessage))
	require.Equal(t, "preset-channel", preservedChannel)
	require.Equal(t, 2, preservedAttempts)
	require.Equal(t, "PRESET", preservedCode)
	require.Equal(t, "preset-error", preservedMessage)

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
	var lateState, lateMessage, lateChannel string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT status, message, COALESCE(channel_order_no, '') FROM payments WHERE id=?`, paymentID).
		Scan(&lateState, &lateMessage, &lateChannel))
	require.Equal(t, domain.StateSucceeded, lateState)
	require.NotEqual(t, "late failure", lateMessage)
	require.NotEqual(t, "late-channel", lateChannel)

	// A successful conditional advance persists callback-owned fields while
	// leaving charge-claim counters untouched. Read extended columns directly:
	// the basic MySQL mapper does not select them.
	_, err = db.ExecContext(ctx, `UPDATE payments
SET status='processing', attempt_count=4, last_error_message='claim-error'
WHERE id=?`, paymentID)
	require.NoError(t, err)
	advance := &domain.Payment{
		ID: paymentID, OrganizationID: orgID, State: domain.StateSucceeded,
		Message: "paid", OutOrderId: "out-order-1", ChannelOrderNo: "channel-order-1",
		UpdatedAt: time.Now().UTC(),
	}
	changed, err = repo.TransitionStateFrom(ctx, advance, domain.StateProcessing)
	require.NoError(t, err)
	require.True(t, changed)
	var outOrderID, channelOrderNo, message, lastErrorMessage string
	var attemptCount int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COALESCE(out_order_id, ''), COALESCE(channel_order_no, ''), message,
		        attempt_count, COALESCE(last_error_message, '')
		 FROM payments WHERE id=?`, paymentID).
		Scan(&outOrderID, &channelOrderNo, &message, &attemptCount, &lastErrorMessage))
	require.Equal(t, "out-order-1", outOrderID)
	require.Equal(t, "channel-order-1", channelOrderNo)
	require.Equal(t, "paid", message)
	require.Equal(t, 4, attemptCount)
	require.Equal(t, "claim-error", lastErrorMessage)

	t.Run("refund state CAS", func(t *testing.T) {
		refundID := uuid.NewString()
		now := time.Now().UTC()
		_, err = db.ExecContext(ctx, `INSERT INTO pay_refunds
(id, organization_id, payment_id, out_refund_no, channel, amount, currency, reason, state, requested_at, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, 'stripe', 10, 'CNY', '', 'requested', ?, ?, ?, 1)`,
			refundID, orgID, paymentID, refundID, now, now, now)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), "DELETE FROM pay_refunds WHERE id=?", refundID) })
		refunds := mysqlpayments.NewRefundsRepository(db)
		refund := &domain.Refund{
			ID: refundID, OrganizationID: orgID, State: domain.RefundStateSucceeded,
			ChannelRefundNo: "ch-refund-1", CompletedAt: &now, UpdatedAt: now,
		}
		changed, err := refunds.TransitionStateFrom(ctx, refund, domain.RefundStateRequested)
		require.NoError(t, err)
		require.True(t, changed)

		late := &domain.Refund{ID: refundID, OrganizationID: orgID, State: domain.RefundStateFailed, UpdatedAt: now}
		changed, err = refunds.TransitionStateFrom(ctx, late, domain.RefundStateRequested)
		require.NoError(t, err)
		require.False(t, changed, "late refund result must not overwrite succeeded")
		current, err := refunds.GetByIDForOrganization(ctx, refundID, orgID)
		require.NoError(t, err)
		require.Equal(t, domain.RefundStateSucceeded, current.State)
		require.EqualValues(t, 2, current.Revision)
		require.Equal(t, "ch-refund-1", current.ChannelRefundNo)

		foreign := &domain.Refund{ID: refundID, OrganizationID: uuid.NewString(), State: domain.RefundStateFailed, UpdatedAt: now}
		_, err = refunds.TransitionStateFrom(ctx, foreign, domain.RefundStateSucceeded)
		appErr = apperrors.FromError(err)
		require.Equal(t, apperrors.CodeNotFound, appErr.Code)
	})
}

func TestReconApprovalAuditFailureRollsBackMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL recon rollback evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing recon rollback test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.PingContext(ctx))

	orgID, resolverID, approverID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	batchID, itemID := uuid.NewString(), uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Recon rollback', 'active')`, orgID, "recon-rb-"+orgID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username) VALUES (?, ?, 'resolver'), (?, ?, 'approver')`, resolverID, orgID, approverID, orgID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO pay_recon_batches
(id, organization_id, channel, batch_date, status, diff_count, created_at, updated_at, revision)
VALUES (?, ?, 'alipay', CURDATE(), 'completed', 1, NOW(6), NOW(6), 1)`, batchID, orgID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO pay_recon_items
(id, batch_id, diff_type, resolved, resolution_state, resolved_by, resolved_at, created_at)
VALUES (?, ?, 'amount_mismatch', true, 'resolved', ?, NOW(6), NOW(6))`, itemID, batchID, resolverID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM records WHERE organization_id=?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM outbox WHERE organization_id=?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM users WHERE organization_id=?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id=?", orgID)
	})

	repo := mysqlpayments.NewReconRepository(db)
	_, err = repo.ApproveItemWithAudit(ctx, itemID, orgID, approverID,
		func(originalOperator string) (*domainrecords.Record, *domainoutbox.OutboxEvent, error) {
			// actor_id is a real FK. Using a missing UUID makes the records
			// INSERT fail inside the approval transaction without triggers or
			// schema changes, proving the approval UPDATE is rolled back.
			now := time.Now().UTC()
			return &domainrecords.Record{
				ID: uuid.NewString(), OrganizationID: orgID, ActorID: uuid.NewString(),
				Action: "payment.recon.item.approved", ResourceType: "pay_recon_item",
				ResourceID: itemID, Surface: domainrecords.SurfaceManagement, CreatedAt: now,
			}, &domainoutbox.OutboxEvent{
				ID: uuid.NewString(), OrganizationID: &orgID, AggregateType: "pay_recon_item",
				AggregateID: itemID, EventType: "payment.recon.item.approved",
				Payload: []byte(`{}`), AvailableAt: now,
			}, nil
		})
	require.Error(t, err)

	var state string
	var approvedBy sql.NullString
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT resolution_state, approved_by FROM pay_recon_items WHERE id=?`, itemID).
		Scan(&state, &approvedBy))
	require.Equal(t, "resolved", state)
	require.False(t, approvedBy.Valid)
	var records, outbox int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM records WHERE organization_id=?`, orgID).Scan(&records))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox WHERE organization_id=?`, orgID).Scan(&outbox))
	require.Zero(t, records)
	require.Zero(t, outbox)
}
