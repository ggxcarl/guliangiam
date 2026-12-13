package crosstenantops

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/cross_tenant_operations"
	mysqlplatformadmins "github.com/guliangiam/guliangiam/internal/infra/mysql/platform_admins"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/stretchr/testify/require"
)

func TestIntegrationTicketLifecycle(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL cross-tenant ticket integration")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.HasSuffix(database, "_verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}

	actorID := uuid.NewString()
	approverID := uuid.NewString()
	targetTenant := uuid.NewString()
	orgID := uuid.NewString()
	ticketID := uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)
	// Foreign keys require real users/organizations. The ticket itself is the
	// only cross-tenant row; fixture users are synthetic and removed by FK order.
	_, err = db.ExecContext(ctx, "INSERT INTO `organizations` (id,slug,display_name,status) VALUES (?,?,'CT Verify','active')", orgID, "ct-"+orgID[:8])
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO `organizations` (id,slug,display_name,status) VALUES (?,?,'CT Target','active')", targetTenant, "ct-target-"+targetTenant[:8])
	require.NoError(t, err)
	for _, userID := range []string{actorID, approverID} {
		_, err = db.ExecContext(ctx, "INSERT INTO `users` (id,organization_id,username,user_type,status,is_admin,is_verified) VALUES (?,?,?,'human','active',false,true)", userID, orgID, "ct-"+userID[:8])
		require.NoError(t, err)
	}
	adminID := uuid.NewString()
	actorAdminID := uuid.NewString()
	for _, row := range []struct{ id, user string }{{adminID, approverID}, {actorAdminID, actorID}} {
		_, err = db.ExecContext(ctx, "INSERT INTO `platform_admins` (id,user_id,created_by,is_active,created_at,updated_at,revision) VALUES (?,?,?,true,?,?,1)", row.id, row.user, actorID, now, now)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `cross_tenant_operations` WHERE id=?", ticketID)
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `platform_admins` WHERE id IN (?,?)", adminID, actorAdminID)
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `users` WHERE id IN (?,?)", actorID, approverID)
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `organizations` WHERE id IN (?,?)", orgID, targetTenant)
	})

	repo := NewRepository(db)
	ticket := &domain.Ticket{
		ID: ticketID, ActorID: actorID, TargetTenant: targetTenant,
		ResourceType: "users", Action: "impersonate", RiskLevel: "critical", Status: domain.StatusPending,
		ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	require.NoError(t, repo.Create(ctx, ticket))
	ok, err := repo.HasApprovedTicket(ctx, actorID, targetTenant, "users", "impersonate")
	require.NoError(t, err)
	require.False(t, ok, "pending ticket must not authorize")

	require.NoError(t, repo.Approve(ctx, ticketID, adminID))
	ok, err = repo.HasApprovedTicket(ctx, actorID, targetTenant, "users", "impersonate")
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.HasApprovedTicket(ctx, actorID, targetTenant, "users", "delete")
	require.NoError(t, err)
	require.False(t, ok, "action filter must be exact")
	ok, err = repo.HasApprovedTicket(ctx, actorID, "", "", "")
	require.NoError(t, err)
	require.True(t, ok, "empty filters preserve PG wildcard semantics")

	got, err := repo.GetByID(ctx, ticketID)
	require.NoError(t, err)
	require.Equal(t, domain.StatusApproved, got.Status)
	require.NotNil(t, got.ApprovedBy)
	require.Equal(t, adminID, *got.ApprovedBy)
	require.NoError(t, repo.MarkUsed(ctx, ticketID))
	ok, err = repo.HasApprovedTicket(ctx, actorID, targetTenant, "users", "impersonate")
	require.NoError(t, err)
	require.False(t, ok, "used ticket must not authorize twice")

	// The same repositories must drive the actual production ScopeAuthorizer:
	// the consumed ticket no longer satisfies the critical-operation gate.
	authorizer := scopeauthorizer.NewAllowIfScopedScopeAuthorizer(
		mysqlplatformadmins.NewRepository(db), mysqlplatformadmins.NewScopeRepository(db), repo, nil, nil)
	actorUUID, err := uuid.Parse(actorID)
	require.NoError(t, err)
	sourceUUID, err := uuid.Parse(orgID)
	require.NoError(t, err)
	targetUUID, err := uuid.Parse(targetTenant)
	require.NoError(t, err)
	authReq := scopeauthorizer.AuthorizationRequest{
		ActorID: actorUUID, ActorType: scopeauthorizer.PrincipalPlatformAdmin,
		SourceTenant: sourceUUID, TargetTenant: targetUUID,
		ResourceType: "users", Action: "impersonate", RiskLevel: scopeauthorizer.RiskCritical,
	}
	result, err := authorizer.Authorize(ctx, authReq)
	require.NoError(t, err)
	require.False(t, result.Allowed, "critical operation still needs an approved ticket")

	// A registered active scope is also required for cross-tenant access.
	scopeID := uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO platform_admin_scopes
		(id,platform_admin_id,scope_type,target_tenants,approved_by,approved_at,is_bootstrap,expires_at,created_at)
		VALUES (?,?,'targeted',JSON_ARRAY(?),?,NOW(6),true,DATE_ADD(NOW(6),INTERVAL 1 HOUR),NOW(6))`,
		scopeID, actorAdminID, targetTenant, approverID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM `platform_admin_scopes` WHERE id=?", scopeID)
	})
	_, err = db.ExecContext(ctx, "UPDATE `cross_tenant_operations` SET status='pending' WHERE id=?", ticketID)
	require.NoError(t, err)
	require.NoError(t, repo.Approve(ctx, ticketID, adminID))
	result, err = authorizer.Authorize(ctx, authReq)
	require.NoError(t, err)
	require.True(t, result.Allowed, "approved ticket and covering scope must allow")
	require.NoError(t, repo.MarkUsed(ctx, ticketID))
	result, err = authorizer.Authorize(ctx, authReq)
	require.NoError(t, err)
	require.False(t, result.Allowed, "consumed ticket must not allow replay")
}
