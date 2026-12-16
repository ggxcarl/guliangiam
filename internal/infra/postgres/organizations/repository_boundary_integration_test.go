//go:build integration

package organizations

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/organizations"
)

func TestRepositoryListOrganizationBoundaryRealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required")
	}
	require.Contains(t, dsn, "_verify", "refusing non-verification database")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))

	repo := NewRepository(pool)
	targetID, otherID := uuid.NewString(), uuid.NewString()
	marker := "audit-boundary-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	for _, id := range []string{targetID, otherID} {
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations
			(id, slug, display_name, status, created_at, updated_at, revision)
			VALUES ($1, $2, $3, 'active', NOW(), NOW(), 1)`,
			id, marker+"-"+id[:8], marker)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = ANY($1::uuid[])`, []string{targetID, otherID})
	})

	for _, boundary := range []string{targetID, marker + "-" + targetID[:8]} {
		items, total, err := repo.List(ctx, domain.ListQuery{
			Page: 1, PageSize: 20, Keyword: marker, OrganizationID: boundary,
		})
		require.NoError(t, err)
		require.EqualValues(t, 1, total, "boundary %q", boundary)
		require.Len(t, items, 1)
		require.Equal(t, targetID, items[0].ID)
	}
}
