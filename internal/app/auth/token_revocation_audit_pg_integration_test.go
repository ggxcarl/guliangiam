//go:build integration

package auth

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
)

func TestRevokeTokenWritesAuditAndOutbox_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real revocation audit evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	suffix := uuid.NewString()[:8]
	orgID, userID, appID, tokenID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	clientID := "revoke-audit-" + suffix
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, 'Revocation Audit Verify', 'active')`, orgID, "revoke-audit-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.outbox WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.records WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.applications WHERE id = $1`, appID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.users WHERE id = $1`, userID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, user_type, status) VALUES ($1, $2, $3, 'human', 'active')`, userID, orgID, "revoke-audit-"+suffix)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.applications
		(id, organization_id, slug, display_name, client_id, status)
		VALUES ($1, $2, $3, 'Revocation Audit Verify', $4, 'active')`,
		appID, orgID, "revoke-audit-app-"+suffix, clientID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.app_oauth_config
		(application_id, token_endpoint_auth_method) VALUES ($1, $2)`,
		appID, applicationdomain.TokenEndpointAuthMethodNone)
	require.NoError(t, err)

	rawToken := "gl_revoke_audit_" + suffix
	now := time.Now().UTC()
	uow := postgresuow.New(pool)
	require.NoError(t, uow.Tokens().Create(ctx, &tokendomain.Token{
		ID: tokenID, UserID: userID, Username: "revoke-audit-" + suffix,
		OrganizationID: orgID, ApplicationID: appID, TokenPrefix: "gl_",
		TokenHash: hashTokenValueForRevocation(rawToken),
		ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now, Revision: 1,
	}))

	svc := &Service{Clock: clock.SystemClock{}, UOW: uow}
	require.NoError(t, svc.RevokeToken(ctx, RevokeTokenCommand{Token: rawToken, ClientID: clientID}))

	var revokedAt *time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT revoked_at FROM guliangiam.access_tokens WHERE id = $1`, tokenID).Scan(&revokedAt))
	require.NotNil(t, revokedAt)
	var recordCount, outboxCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.records
		WHERE organization_id = $1 AND action = 'protocol.token.revoked' AND resource_id = $2`, orgID, tokenID).Scan(&recordCount))
	require.Equal(t, 1, recordCount)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.outbox
		WHERE organization_id = $1 AND event_type = 'protocol.token.revoked' AND aggregate_id = $2`, orgID, tokenID).Scan(&outboxCount))
	require.Equal(t, 1, outboxCount)

	require.NoError(t, svc.RevokeToken(ctx, RevokeTokenCommand{Token: rawToken, ClientID: clientID}))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.records
		WHERE organization_id = $1 AND action = 'protocol.token.revoked' AND resource_id = $2`, orgID, tokenID).Scan(&recordCount))
	require.Equal(t, 1, recordCount, "repeat revocation must not duplicate audit")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.outbox
		WHERE organization_id = $1 AND event_type = 'protocol.token.revoked' AND aggregate_id = $2`, orgID, tokenID).Scan(&outboxCount))
	require.Equal(t, 1, outboxCount, "repeat revocation must not duplicate outbox events")
}
