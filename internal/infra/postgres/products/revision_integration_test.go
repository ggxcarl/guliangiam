package products_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	postgresproducts "github.com/guliangiam/guliangiam/internal/infra/postgres/products"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestProductUpdateCASPostgres(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL product CAS evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing product CAS test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	orgID := uuid.NewString()
	productID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2, 'CAS org', 'active', NOW(), NOW(), 1)`, orgID, "cas-org-"+orgID)
	require.NoError(t, err)
	now := time.Now().UTC()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.products
(id, organization_id, name, display_name, currency, price, quantity, sold, is_recharge, recharge_options, disable_custom_recharge, providers, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, 'cas-product', 'CAS product', 'CNY', 100, 10, 0, false, '[]'::jsonb, false, '[]'::jsonb, 'active', $3, $3, 1)`,
		productID, orgID, now)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.products WHERE id=$1::uuid", productID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.organizations WHERE id=$1::uuid", orgID)
	})

	repo := postgresproducts.NewRepository(pool)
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
