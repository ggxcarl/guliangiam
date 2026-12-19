package auth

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

	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
)

func TestRevokeTokenWritesAuditAndOutbox_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real revocation audit evidence")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	suffix := uuid.NewString()[:8]
	orgID, userID, appID, tokenID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	clientID := "revoke-audit-" + suffix
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Revocation Audit Verify', 'active')`, orgID, "revoke-audit-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM outbox WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM records WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM applications WHERE id = ?`, appID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM users WHERE id = ?`, userID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, userID, orgID, "revoke-audit-"+suffix)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO applications
		(id, organization_id, slug, display_name, client_id, status)
		VALUES (?, ?, ?, 'Revocation Audit Verify', ?, 'active')`,
		appID, orgID, "revoke-audit-app-"+suffix, clientID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO app_oauth_config
		(application_id, token_endpoint_auth_method) VALUES (?, ?)`,
		appID, applicationdomain.TokenEndpointAuthMethodNone)
	require.NoError(t, err)

	rawToken := "gl_revoke_audit_" + suffix
	now := time.Now().UTC()
	uow := mysqluow.New(db)
	require.NoError(t, uow.Tokens().Create(ctx, &tokendomain.Token{
		ID: tokenID, UserID: userID, Username: "revoke-audit-" + suffix,
		OrganizationID: orgID, ApplicationID: appID, TokenPrefix: "gl_",
		TokenHash: hashTokenValueForRevocation(rawToken),
		ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now, Revision: 1,
	}))

	svc := &Service{Clock: clock.SystemClock{}, UOW: uow}
	command := RevokeTokenCommand{Token: rawToken, ClientID: clientID}
	require.NoError(t, svc.RevokeToken(ctx, command))
	var revokedAt *time.Time
	require.NoError(t, db.QueryRowContext(ctx, `SELECT revoked_at FROM access_tokens WHERE id = ?`, tokenID).Scan(&revokedAt))
	require.NotNil(t, revokedAt)

	var recordCount, outboxCount int
	countAudit := func() {
		t.Helper()
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM records
			WHERE organization_id = ? AND action = 'protocol.token.revoked' AND resource_id = ?`, orgID, tokenID).Scan(&recordCount))
		require.Equal(t, 1, recordCount)
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox
			WHERE organization_id = ? AND event_type = 'protocol.token.revoked' AND aggregate_id = ?`, orgID, tokenID).Scan(&outboxCount))
		require.Equal(t, 1, outboxCount)
	}
	countAudit()
	require.NoError(t, svc.RevokeToken(ctx, command), "repeat revocation stays idempotent")
	countAudit()
}
