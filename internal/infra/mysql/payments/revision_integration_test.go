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

	internal, err := repo.GetByID(ctx, paymentID)
	require.NoError(t, err)
	internal.State = domain.StateSucceeded
	internal.Revision++
	require.NoError(t, repo.Update(ctx, internal))
	current, err := repo.GetByIDForOrganization(ctx, paymentID, orgID)
	require.NoError(t, err)
	require.Equal(t, domain.StateSucceeded, current.State)
	require.EqualValues(t, 3, current.Revision)
}
