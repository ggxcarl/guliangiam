package resources

import (
	"context"
	"os"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// TestGetByFilePathIntegration is opt-in and expects a disposable database that
// already has the V29 resources.created_by column. It creates and removes its
// own organization/user/application/resource rows through the same repositories
// used by production. Set RESOURCE_OBJECT_PG_DSN and run with -run Integration.
func TestGetByFilePathIntegration(t *testing.T) {
	dsn := os.Getenv("RESOURCE_OBJECT_PG_DSN")
	if dsn == "" {
		t.Skip("RESOURCE_OBJECT_PG_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))

	const orgID = "01900000-0000-7000-8000-00000000a101"
	const foreignOrgID = "01900000-0000-7000-8000-00000000a102"
	const userID = "01900000-0000-7000-8000-00000000a109"
	const resourceID = "01900000-0000-7000-8000-00000000a201"
	const key = "organizations/" + orgID + "/uploads/" + resourceID + ".png"

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	// This fixture is intentionally self-contained and rolled back. The safety
	// policy forbids ad-hoc destructive SQL against shared databases; running it
	// requires an explicitly isolated DSN and no commit occurs.
	_, err = tx.Exec(ctx, `SELECT set_config('app.current_role', 'super_admin', true)`)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, $2, 'active')`, orgID, "resource-object-"+orgID[30:])
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, $2, 'active')`, foreignOrgID, "resource-object-"+foreignOrgID[30:])
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, status) VALUES ($1, $2, $3, 'active')`, userID, orgID, "resource-object-user")
	require.NoError(t, err)

	repo := NewRepository(tx)
	err = repo.Create(ctx, resourceFixture(resourceID, orgID, userID, key, "id-card-front"))
	require.NoError(t, err)

	got, err := repo.GetByFilePath(ctx, key, orgID)
	require.NoError(t, err)
	require.Equal(t, userID, got.CreatedBy)
	require.False(t, got.PubliclyReferenced)

	_, err = repo.GetByFilePath(ctx, key, foreignOrgID)
	require.Error(t, err)

	_, err = tx.Exec(ctx, `UPDATE guliangiam.organizations SET logo_url = $2 WHERE id = $1`, orgID, "/uploads/"+key)
	require.NoError(t, err)
	got, err = repo.GetByFilePath(ctx, key, orgID)
	require.NoError(t, err)
	require.False(t, got.PubliclyReferenced, "id-card tag must never become public just because a URL references it")

	err = repo.Update(ctx, &domain.Resource{
		ID: resourceID, OrganizationID: orgID, CreatedBy: userID, Name: key, DisplayName: "logo",
		Type: "image", Tag: "logo", FilePath: key, MimeType: "image/png",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), Revision: 2,
	})
	require.NoError(t, err)
	got, err = repo.GetByFilePath(ctx, key, orgID)
	require.NoError(t, err)
	require.True(t, got.PubliclyReferenced)
}

func resourceFixture(id, orgID, createdBy, key, tag string) *domain.Resource {
	now := time.Now().UTC()
	return &domain.Resource{
		ID: id, OrganizationID: orgID, CreatedBy: createdBy, Name: key, DisplayName: tag,
		Type: "image", Tag: tag, FilePath: key, MimeType: "image/png",
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
}
