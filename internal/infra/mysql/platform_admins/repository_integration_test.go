package platformadmins

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/platform_admins"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func openIsolatedMySQL(t *testing.T) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL platform-admin integration")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var name string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&name))
	if name == "guliangiam" || (!strings.HasSuffix(name, "_verify") && !strings.Contains(name, "integration")) {
		t.Fatalf("refusing non-isolated database %q", name)
	}
	return db
}

func TestIntegrationAdminAndScopeRepository(t *testing.T) {
	db := openIsolatedMySQL(t)
	ctx := context.Background()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	orgID := uuid.NewString()
	userID := uuid.NewString()
	adminID := uuid.NewString()
	allScopeID := uuid.NewString()
	targetScopeID := uuid.NewString()
	pendingScopeID := uuid.NewString()
	otherTenant := uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)

	_, err := db.ExecContext(ctx, "INSERT INTO `organizations` (id,slug,display_name,status) VALUES (?,?,'PA Verify','active')", orgID, "pa-"+suffix)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO `users` (id,organization_id,username,user_type,status,is_admin,is_verified) VALUES (?,?,?,'human','active',true,true)", userID, orgID, "pa-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `platform_admins` WHERE id=?", adminID)
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `users` WHERE id=?", userID)
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `organizations` WHERE id=?", orgID)
	})

	adminRepo := NewRepository(db)
	admin := &domain.PlatformAdmin{ID: adminID, UserID: userID, IsActive: true, CreatedAt: now, UpdatedAt: now, Revision: 1}
	require.NoError(t, adminRepo.Create(ctx, admin))
	gotAdmin, err := adminRepo.GetByUserID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, adminID, gotAdmin.ID)
	require.True(t, gotAdmin.IsActive)

	scopeRepo := NewScopeRepository(db)
	allScope := &domain.PlatformAdminScope{
		ID: allScopeID, PlatformAdminID: adminID, ScopeType: "all", TargetTenants: []string{},
		IsBootstrap: true, ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	require.NoError(t, scopeRepo.Create(ctx, allScope))
	covers, err := scopeRepo.HasActiveScopeForTenant(ctx, adminID, otherTenant)
	require.NoError(t, err)
	require.True(t, covers, "all scope must cover every tenant")

	_, err = db.ExecContext(ctx, "DELETE FROM `platform_admin_scopes` WHERE id=?", allScopeID)
	require.NoError(t, err)
	targetScope := &domain.PlatformAdminScope{
		ID: targetScopeID, PlatformAdminID: adminID, ScopeType: "targeted", TargetTenants: []string{orgID},
		IsBootstrap: true, ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	require.NoError(t, scopeRepo.Create(ctx, targetScope))
	covers, err = scopeRepo.HasActiveScopeForTenant(ctx, adminID, orgID)
	require.NoError(t, err)
	require.True(t, covers)
	covers, err = scopeRepo.HasActiveScopeForTenant(ctx, adminID, otherTenant)
	require.NoError(t, err)
	require.False(t, covers)

	pendingScope := &domain.PlatformAdminScope{
		ID: pendingScopeID, PlatformAdminID: adminID, ScopeType: "targeted", TargetTenants: []string{orgID},
		ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	require.NoError(t, scopeRepo.Create(ctx, pendingScope))
	covers, err = scopeRepo.HasActiveScopeForTenant(ctx, adminID, orgID)
	require.NoError(t, err)
	require.True(t, covers, "bootstrap all/targeted grants coexist with a pending scope")
	var pendingCount int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `platform_admin_scopes` WHERE id=? AND approved_by IS NULL", pendingScopeID).Scan(&pendingCount))
	require.Equal(t, 1, pendingCount)
	// Isolate the pending grant by removing the bootstrap targeted scope.
	_, err = db.ExecContext(ctx, "DELETE FROM `platform_admin_scopes` WHERE id=?", targetScopeID)
	require.NoError(t, err)
	covers, err = scopeRepo.HasActiveScopeForTenant(ctx, adminID, orgID)
	require.NoError(t, err)
	require.False(t, covers, "unapproved non-bootstrap scope must not authorize")
	require.NoError(t, scopeRepo.Approve(ctx, pendingScopeID, userID))
	covers, err = scopeRepo.HasActiveScopeForTenant(ctx, adminID, orgID)
	require.NoError(t, err)
	require.True(t, covers)
	approved, err := scopeRepo.GetByID(ctx, pendingScopeID)
	require.NoError(t, err)
	require.NotNil(t, approved.ApprovedBy)
	require.Equal(t, userID, *approved.ApprovedBy)
	require.NotNil(t, approved.ApprovedAt)

	scopes, err := scopeRepo.ListByPlatformAdmin(ctx, adminID, domain.ScopeListOptions{OnlyActive: true})
	require.NoError(t, err)
	require.Len(t, scopes, 1)
	require.Equal(t, pendingScopeID, scopes[0].ID)
	require.Equal(t, []string{orgID}, scopes[0].TargetTenants)

	require.NoError(t, adminRepo.Update(ctx, gotAdmin))
	require.Equal(t, int64(2), gotAdmin.Revision)
	gotAdmin.Revision = 1
	err = adminRepo.Update(ctx, gotAdmin)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)

	require.NoError(t, adminRepo.SetActive(ctx, adminID, false))
	gotAdmin, err = adminRepo.GetByID(ctx, adminID)
	require.NoError(t, err)
	require.False(t, gotAdmin.IsActive)
	require.NoError(t, adminRepo.Delete(ctx, adminID))
	_, err = adminRepo.GetByID(ctx, adminID)
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}
