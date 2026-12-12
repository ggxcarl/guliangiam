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

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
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
}
