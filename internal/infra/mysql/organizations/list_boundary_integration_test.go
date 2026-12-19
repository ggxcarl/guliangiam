package organizations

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

	domain "github.com/guliangiam/guliangiam/internal/domain/organizations"
)

func TestRepositoryListOrganizationBoundaryRealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required")
	}
	require.Contains(t, dsn, "_verify", "refusing non-verification database")

	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))

	repo := NewRepository(db)
	targetID, otherID := uuid.NewString(), uuid.NewString()
	marker := "audit-boundary-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	for _, id := range []string{targetID, otherID} {
		_, err = db.ExecContext(ctx, `INSERT INTO organizations
			(id, slug, display_name, status, created_at, updated_at, revision)
			VALUES (?, ?, ?, 'active', NOW(), NOW(), 1)`,
			id, marker+"-"+id[:8], marker)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id IN (?, ?)`, targetID, otherID)
	})

	items, total, err := repo.List(ctx, domain.ListQuery{
		Page: 1, PageSize: 20, Keyword: marker, OrganizationID: targetID,
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, targetID, items[0].ID)
}
