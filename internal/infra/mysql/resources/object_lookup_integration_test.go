package resources

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
)

// TestGetByFilePathIntegrationMySQL is opt-in and requires an isolated MySQL
// database whose resources table has the current created_by column. Fixtures
// are written in one transaction and rolled back; never point this at a shared
// development database.
func TestGetByFilePathIntegrationMySQL(t *testing.T) {
	dsn := os.Getenv("RESOURCE_OBJECT_MYSQL_DSN")
	if dsn == "" {
		t.Skip("RESOURCE_OBJECT_MYSQL_DSN not set")
	}
	ctx := context.Background()
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, db.PingContext(ctx))

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()

	const orgID = "01900000-0000-7000-8000-00000000b101"
	const foreignOrgID = "01900000-0000-7000-8000-00000000b102"
	const userID = "01900000-0000-7000-8000-00000000b109"
	const resourceID = "01900000-0000-7000-8000-00000000b201"
	const key = "organizations/" + orgID + "/uploads/" + resourceID + ".png"

	_, err = tx.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')`, orgID, "resource-object-"+orgID[30:], "resource object")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')`, foreignOrgID, "resource-object-"+foreignOrgID[30:], "resource object foreign")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, status) VALUES (?, ?, ?, 'active')`, userID, orgID, "resource-object-user-b")
	require.NoError(t, err)

	repo := NewRepository(tx)
	require.NoError(t, repo.Create(ctx, mysqlResourceFixture(resourceID, orgID, userID, key, "id-card-front")))
	got, err := repo.GetByFilePath(ctx, key, orgID)
	require.NoError(t, err)
	require.Equal(t, userID, got.CreatedBy)
	require.False(t, got.PubliclyReferenced)
	_, err = repo.GetByFilePath(ctx, key, foreignOrgID)
	require.Error(t, err)

	_, err = tx.ExecContext(ctx, `UPDATE organizations SET logo_url = ? WHERE id = ?`, "/uploads/"+key, orgID)
	require.NoError(t, err)
	got, err = repo.GetByFilePath(ctx, key, orgID)
	require.NoError(t, err)
	require.False(t, got.PubliclyReferenced)

	require.NoError(t, repo.Update(ctx, &domain.Resource{
		ID: resourceID, OrganizationID: orgID, CreatedBy: userID, Name: key, DisplayName: "logo",
		Type: "image", Tag: "logo", FilePath: key, MimeType: "image/png",
		UpdatedAt: time.Now().UTC(), Revision: 2,
	}))
	got, err = repo.GetByFilePath(ctx, key, orgID)
	require.NoError(t, err)
	require.True(t, got.PubliclyReferenced)
}

func mysqlResourceFixture(id, orgID, createdBy, key, tag string) *domain.Resource {
	now := time.Now().UTC()
	return &domain.Resource{
		ID: id, OrganizationID: orgID, CreatedBy: createdBy, Name: key, DisplayName: tag,
		Type: "image", Tag: tag, FilePath: key, MimeType: "image/png",
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
}
