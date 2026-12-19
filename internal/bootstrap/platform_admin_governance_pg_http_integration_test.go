package bootstrap

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/cred"
)

// TestPGHTTPPlatformAdminGovernanceAllScopeAndSelfProtection verifies the
// approved all-only governance policy through the real PG middleware chain.
// It is opt-in because it needs both a maintenance DSN for synthetic fixtures
// and a non-superuser service DSN. Both databases must be isolated.
func TestPGHTTPPlatformAdminGovernanceAllScopeAndSelfProtection(t *testing.T) {
	fixtureDSN := strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_PG_FIXTURE_DSN"))
	serviceDSN := strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_PG_APP_DSN"))
	if fixtureDSN == "" || serviceDSN == "" {
		t.Skip("PLATFORM_ADMIN_PG_FIXTURE_DSN and PLATFORM_ADMIN_PG_APP_DSN are required for real PG governance HTTP evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, fixtureDSN)
	require.NoError(t, err)
	// Register pool closure before cleanup so LIFO runs cleanup first.
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}

	const (
		orgID        = "01a0ea76-0c00-7000-8000-000000000101"
		orgSlug      = "pg-governance-verify"
		appID        = "01a0ea76-0c00-7000-8000-000000000102"
		modelID      = "01a0ea76-0c00-7000-8000-000000000104"
		enforcerID   = "01a0ea76-0c00-7000-8000-000000000105"
		actorUser    = "01a0ea76-0c00-7000-8000-00000000f040"
		otherUser    = "01a0ea76-0c00-7000-8000-00000000f041"
		actorAdmin   = "01a0ea76-0c00-7000-8000-00000000f043"
		otherAdmin   = "01a0ea76-0c00-7000-8000-00000000f044"
		actorScope   = "01a0ea76-0c00-7000-8000-00000000f046"
		otherScope   = "01a0ea76-0c00-7000-8000-00000000f047"
		actorRule    = "01a0ea76-0c00-7000-8000-00000000f049"
		otherRule    = "01a0ea76-0c00-7000-8000-00000000f04a"
		actorName    = "pg-governance-actor"
		otherName    = "pg-governance-other"
		testPassword = "PG-Governance-Verify-2026!"
	)
	userIDs := []string{actorUser, otherUser}
	adminIDs := []string{actorAdmin, otherAdmin}
	scopeIDs := []string{actorScope, otherScope}
	ruleIDs := []string{actorRule, otherRule}
	idempotencyPrefix := "01a0ea76-0c00-7000-b000-"
	cleanup := func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		tx, txErr := pool.Begin(cleanupCtx)
		if txErr != nil {
			t.Errorf("cleanup begin: %v", txErr)
			return
		}
		defer func() { _ = tx.Rollback(cleanupCtx) }()
		if _, err := tx.Exec(cleanupCtx, "SELECT set_config('app.current_role','super_admin',true)"); err != nil {
			t.Errorf("cleanup role: %v", err)
			return
		}
		statements := []struct {
			query string
			args  []any
		}{
			{`DELETE FROM guliangiam.idempotency_keys WHERE organization_id=$1::uuid AND idempotency_key LIKE $2`, []any{orgID, idempotencyPrefix + "%"}},
			{`DELETE FROM guliangiam.authorization_audit_records WHERE actor_id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.casbin_rules WHERE id = ANY($1::uuid[])`, []any{ruleIDs}},
			{`DELETE FROM guliangiam.platform_admin_scopes WHERE id = ANY($1::uuid[])`, []any{scopeIDs}},
			{`DELETE FROM guliangiam.platform_admins WHERE id = ANY($1::uuid[])`, []any{adminIDs}},
			{`DELETE FROM guliangiam.trusted_devices WHERE user_id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.access_tokens WHERE user_id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.refresh_tokens WHERE user_id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.sessions WHERE user_id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.user_credentials WHERE user_id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.user_profiles WHERE user_id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.users WHERE id = ANY($1::uuid[])`, []any{userIDs}},
			{`DELETE FROM guliangiam.casbin_rules WHERE enforcer_id=$1::uuid`, []any{enforcerID}},
			{`DELETE FROM guliangiam.enforcers WHERE id=$1::uuid AND organization_id=$2::uuid`, []any{enforcerID, orgID}},
			{`DELETE FROM guliangiam.models WHERE id=$1::uuid AND organization_id=$2::uuid`, []any{modelID, orgID}},
			{`DELETE FROM guliangiam.applications WHERE id=$1::uuid AND organization_id=$2::uuid`, []any{appID, orgID}},
			{`DELETE FROM guliangiam.organizations WHERE id=$1::uuid AND slug=$2`, []any{orgID, orgSlug}},
		}
		for _, statement := range statements {
			if _, err := tx.Exec(cleanupCtx, statement.query, statement.args...); err != nil {
				t.Errorf("cleanup failed: %v", err)
				return
			}
		}
		if err := tx.Commit(cleanupCtx); err != nil {
			t.Errorf("cleanup commit: %v", err)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id,slug,display_name,status)
		VALUES ($1,$2,'PG Governance Verify','active')`, orgID, orgSlug)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.applications
		(id,organization_id,slug,display_name,category,app_type,status,client_id)
		VALUES ($1,$2,'pg-governance-app','PG Governance App','identity','web','active','pg-governance-client')`, appID, orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.models (id,organization_id,name,display_name,model_text)
		VALUES ($1,$2,'pg-governance-model','PG Governance Model',$3)`, modelID, orgID, roleVerifyModel)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.enforcers (id,organization_id,name,display_name,model_id,is_enabled)
		VALUES ($1,$2,'pg-governance-enforcer','PG Governance Enforcer',$3,true)`, enforcerID, orgID, modelID)
	require.NoError(t, err)

	hash, err := cred.NewArgon2idProvider().Hash(testPassword)
	require.NoError(t, err)
	for _, fixture := range []struct {
		userID, adminID, scopeID, ruleID, username string
	}{
		{actorUser, actorAdmin, actorScope, actorRule, actorName},
		{otherUser, otherAdmin, otherScope, otherRule, otherName},
	} {
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, user_type, status, is_admin, is_verified)
			VALUES ($1,$2,$3,'human','active',true,true)`, fixture.userID, orgID, fixture.username)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_credentials (user_id,password_hash,password_algo,password_updated_at,need_update_password)
			VALUES ($1,$2,'argon2id',NOW(),false)`, fixture.userID, hash)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.platform_admins (id,user_id,created_by,is_active)
			VALUES ($1,$2,$2,true)`, fixture.adminID, fixture.userID)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.platform_admin_scopes
			(id,platform_admin_id,scope_type,target_tenants,expires_at,approved_by,approved_at,is_bootstrap)
			VALUES ($1,$2,'all','{}',NOW()+INTERVAL '1 hour',$3,NOW(),true)`, fixture.scopeID, fixture.adminID, fixture.userID)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.casbin_rules (id,enforcer_id,ptype,v0,v1,v2,v3)
			VALUES ($1,$2,'p',$3,$4,'*','*')`, fixture.ruleID, enforcerID, fixture.username, orgSlug)
		require.NoError(t, err)
	}

	t.Setenv("DB_DSN", serviceDSN)
	t.Setenv("POSTGRES_DSN", serviceDSN)
	t.Setenv("DATABASE_URL", serviceDSN)
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	// This fixture intentionally creates only its own organization, not the
	// full seed baseline; startup integrity is covered by dedicated tests.
	t.Setenv("BOOTSTRAP_INTEGRITY_STRICT", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	csrf := primeCSRFCookie(t, client, server.URL)
	payload, err := json.Marshal(map[string]string{
		"applicationId": appID, "organizationSlug": orgSlug,
		"username": actorName, "password": testPassword,
	})
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/auth/login", strings.NewReader(string(payload)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	loginResp, err := client.Do(req)
	require.NoError(t, err)
	loginBody, _ := io.ReadAll(loginResp.Body)
	_ = loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode, string(loginBody))

	otherJar, err := cookiejar.New(nil)
	require.NoError(t, err)
	otherClient := &http.Client{Jar: otherJar, Timeout: 20 * time.Second}
	otherCSRF := primeCSRFCookie(t, otherClient, server.URL)
	otherPayload, err := json.Marshal(map[string]string{
		"applicationId": appID, "organizationSlug": orgSlug,
		"username": otherName, "password": testPassword,
	})
	require.NoError(t, err)
	otherLoginReq, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/auth/login", strings.NewReader(string(otherPayload)))
	require.NoError(t, err)
	otherLoginReq.Header.Set("Content-Type", "application/json")
	otherLoginReq.Header.Set("X-CSRF-Token", otherCSRF)
	otherLoginResp, err := otherClient.Do(otherLoginReq)
	require.NoError(t, err)
	otherLoginBody, _ := io.ReadAll(otherLoginResp.Body)
	_ = otherLoginResp.Body.Close()
	require.Equal(t, http.StatusOK, otherLoginResp.StatusCode, string(otherLoginBody))

	request := func(method, path, idempotency string, body any) (int, string) {
		if idempotency != "" {
			// Canonical UUIDv7-shaped key; random suffix avoids cross-run replay.
			idempotency = idempotencyPrefix + uuid.NewString()[24:]
		}
		resp := mysqlVerifyRequest(t, client, method, server.URL+path, csrf, idempotency, body)
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		return resp.StatusCode, string(raw)
	}
	status, body := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
	require.Equal(t, http.StatusOK, status, body)
	status, body = request(http.MethodGet, "/api/v1/platform-admin-scopes/"+actorScope, "", nil)
	require.Equal(t, http.StatusOK, status, body)

	status, body = request(http.MethodPost, "/api/v1/platform-admins/"+actorAdmin+":set-active",
		"01a0ea76-0c00-7000-8000-00000000f050", map[string]any{"active": false})
	require.Equal(t, http.StatusForbidden, status, body)
	status, body = request(http.MethodDelete, "/api/v1/platform-admins/"+actorAdmin,
		"01a0ea76-0c00-7000-8000-00000000f051", nil)
	require.Equal(t, http.StatusForbidden, status, body)
	var active bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT is_active FROM guliangiam.platform_admins WHERE id=$1::uuid", actorAdmin).Scan(&active))
	require.True(t, active)
	var activeSessions int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM guliangiam.sessions WHERE user_id=$1::uuid AND revoked_at IS NULL", actorUser).Scan(&activeSessions))
	require.Greater(t, activeSessions, 0)

	_, err = pool.Exec(ctx, `UPDATE guliangiam.platform_admin_scopes
		SET scope_type='targeted', target_tenants=ARRAY[$2::uuid] WHERE id=$1::uuid`, actorScope, orgID)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		status, _ := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
		return status == http.StatusForbidden
	}, 10*time.Second, 100*time.Millisecond)
	routeCases := []struct {
		method string
		path   string
		key    string
		body   any
	}{
		{http.MethodGet, "/api/v1/platform-admins/" + actorAdmin, "", nil},
		{http.MethodPost, "/api/v1/platform-admins", "01a0ea76-0c00-7000-8000-00000000f052", map[string]any{"userId": otherUser}},
		{http.MethodPatch, "/api/v1/platform-admins/" + otherAdmin, "01a0ea76-0c00-7000-8000-00000000f053", map[string]any{}},
		{http.MethodPost, "/api/v1/platform-admins/" + otherAdmin + ":set-active", "01a0ea76-0c00-7000-8000-00000000f054", map[string]any{"active": false}},
		{http.MethodDelete, "/api/v1/platform-admins/" + otherAdmin, "01a0ea76-0c00-7000-8000-00000000f055", nil},
		{http.MethodGet, "/api/v1/platform-admins/" + otherAdmin + "/scopes", "", nil},
		{http.MethodPost, "/api/v1/platform-admins/" + otherAdmin + "/scopes", "01a0ea76-0c00-7000-8000-00000000f056", map[string]any{"scopeType": "targeted", "targetTenants": []string{orgID}, "expiresAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}},
		{http.MethodDelete, "/api/v1/platform-admin-scopes/" + otherScope, "01a0ea76-0c00-7000-8000-00000000f057", nil},
		{http.MethodPost, "/api/v1/platform-admin-scopes/" + otherScope + ":approve", "01a0ea76-0c00-7000-8000-00000000f058", map[string]any{}},
	}
	for _, tc := range routeCases {
		status, body = request(tc.method, tc.path, tc.key, tc.body)
		require.Equal(t, http.StatusForbidden, status, "%s %s: %s", tc.method, tc.path, body)
	}
	var otherActive bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT is_active FROM guliangiam.platform_admins WHERE id=$1::uuid", otherAdmin).Scan(&otherActive))
	require.True(t, otherActive, "targeted denial must not deactivate another admin")

	_, err = pool.Exec(ctx, `UPDATE guliangiam.platform_admin_scopes
		SET is_bootstrap=false, approved_by=NULL, approved_at=NULL WHERE id=$1::uuid`, actorScope)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		status, _ := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
		return status == http.StatusForbidden
	}, 10*time.Second, 100*time.Millisecond)

	_, err = pool.Exec(ctx, `UPDATE guliangiam.platform_admin_scopes
		SET scope_type='all', target_tenants='{}', expires_at=NOW()+INTERVAL '1 hour',
		    is_bootstrap=true, approved_by=$2::uuid, approved_at=NOW() WHERE id=$1::uuid`, actorScope, actorUser)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		status, _ := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
		return status == http.StatusOK
	}, 10*time.Second, 100*time.Millisecond)

	status, body = request(http.MethodPost, "/api/v1/platform-admins/"+otherAdmin+":set-active",
		"01a0ea76-0c00-7000-8000-00000000f059", map[string]any{"active": false})
	require.Equal(t, http.StatusOK, status, body)
	accountResp, err := otherClient.Get(server.URL + "/api/v1/auth/account")
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, accountResp.Body)
	_ = accountResp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, accountResp.StatusCode)
	var otherActiveAfter bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT is_active FROM guliangiam.platform_admins WHERE id=$1::uuid", otherAdmin).Scan(&otherActiveAfter))
	require.False(t, otherActiveAfter)
	var otherActiveSessions int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM guliangiam.sessions WHERE user_id=$1::uuid AND revoked_at IS NULL", otherUser).Scan(&otherActiveSessions))
	require.Zero(t, otherActiveSessions)
}
