package products_test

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

	mysqlproducts "github.com/guliangiam/guliangiam/internal/infra/mysql/products"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestProductUpdateCASMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL product CAS evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing product CAS test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.PingContext(ctx))

	orgID := uuid.NewString()
	productID := uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status, created_at, updated_at, revision)
VALUES (?, ?, 'CAS org', 'active', NOW(6), NOW(6), 1)`, orgID, "cas-org-"+orgID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO products
(id, organization_id, name, display_name, currency, price, quantity, sold, is_recharge, recharge_options, disable_custom_recharge, providers, status, created_at, updated_at, revision)
VALUES (?, ?, 'cas-product', 'CAS product', 'CNY', 100, 10, 0, false, JSON_ARRAY(), false, JSON_ARRAY(), 'active', NOW(6), NOW(6), 1)`,
		productID, orgID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM products WHERE id=?", productID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id=?", orgID)
	})

	repo := mysqlproducts.NewRepository(db)
	first, err := repo.GetByIDForOrganization(ctx, productID, orgID)
	require.NoError(t, err)
	second, err := repo.GetByIDForOrganization(ctx, productID, orgID)
	require.NoError(t, err)

	first.DisplayName = "first writer"
	first.Revision++
	require.NoError(t, repo.Update(ctx, first))

	second.DisplayName = "stale writer"
	second.Revision++
	err = repo.Update(ctx, second)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code, "stale update: %v", err)
	require.EqualValues(t, 2, appErr.Meta["revision"])

	current, err := repo.GetByIDForOrganization(ctx, productID, orgID)
	require.NoError(t, err)
	require.EqualValues(t, 2, current.Revision)
	require.Equal(t, "first writer", current.DisplayName)
}
