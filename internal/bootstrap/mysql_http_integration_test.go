package bootstrap

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/cred"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
)

const (
	mysqlVerifyOrgID        = "01a0ea76-0c00-7000-8000-00000000f001"
	mysqlVerifyAppID        = "01a0ea76-0c00-7000-8000-00000000f002"
	mysqlVerifyUserID       = "01a0ea76-0c00-7000-8000-00000000f003"
	mysqlVerifyAdminID      = "01a0ea76-0c00-7000-8000-00000000f004"
	mysqlVerifyScopeID      = "01a0ea76-0c00-7000-8000-00000000f005"
	mysqlVerifyModelID      = "01a0ea76-0c00-7000-8000-00000000f006"
	mysqlVerifyEnforcerID   = "01a0ea76-0c00-7000-8000-00000000f007"
	mysqlVerifyRuleID       = "01a0ea76-0c00-7000-8000-00000000f008"
	mysqlVerifyChannelID    = "01a0ea76-0c00-7000-8000-00000000f009"
	mysqlVerifyIdempotency  = "01a0ea76-0c00-7000-8000-00000000f00a"
	mysqlVerifyUser2ID      = "01a0ea76-0c00-7000-8000-00000000f00b"
	mysqlVerifyAdmin2ID     = "01a0ea76-0c00-7000-8000-00000000f00c"
	mysqlVerifyScope2ID     = "01a0ea76-0c00-7000-8000-00000000f00d"
	mysqlVerifyPaymentID    = "01a0ea76-0c00-7000-8000-00000000f00e"
	mysqlVerifyBatchID      = "01a0ea76-0c00-7000-8000-00000000f00f"
	mysqlVerifyItemID       = "01a0ea76-0c00-7000-8000-00000000f010"
	mysqlVerifyOrg2ID       = "01a0ea76-0c00-7000-8000-00000000f015"
	mysqlVerifyPayment2ID   = "01a0ea76-0c00-7000-8000-00000000f016"
	mysqlVerifyBatch2ID     = "01a0ea76-0c00-7000-8000-00000000f017"
	mysqlVerifyItem2ID      = "01a0ea76-0c00-7000-8000-00000000f018"
	mysqlVerifyDisabledID   = "01a0ea76-0c00-7000-8000-00000000f019"
	mysqlVerifyMfaUserID    = "01a0ea76-0c00-7000-8000-00000000f021"
	mysqlVerifyMfaMethodID  = "01a0ea76-0c00-7000-8000-00000000f022"
	mysqlVerifyMfaAccessID  = "01a0ea76-0c00-7000-8000-00000000f023"
	mysqlVerifyMfaRefreshID = "01a0ea76-0c00-7000-8000-00000000f024"
	mysqlVerifyMfaDeviceID  = "01a0ea76-0c00-7000-8000-00000000f025"
	mysqlVerifyContactID    = "01a0ea76-0c00-7000-8000-00000000f026"
	mysqlVerifyJITUserID    = "01a0ea76-0c00-7000-8000-00000000f027"
	mysqlVerifyJITRoleID    = "01a0ea76-0c00-7000-8000-00000000f028"
	mysqlVerifyJITLifeID    = "01a0ea76-0c00-7000-8000-00000000f029"
	mysqlVerifyJITPolicyID  = "01a0ea76-0c00-7000-8000-00000000f02a"
	mysqlVerifyJITRolePolID = "01a0ea76-0c00-7000-8000-00000000f02b"
	mysqlVerifyJITLegacyGID = "01a0ea76-0c00-7000-8000-00000000f02c"
	mysqlVerifyJITEventID   = "01a0ea76-0c00-7000-8000-00000000f02d"
	mysqlVerifyJITRevokeKey = "01a0ea76-0c00-7000-8000-00000000f02e"
	mysqlVerifyProvider1ID  = "01a0ea76-0c00-7000-8000-00000000f05a"
	mysqlVerifyProvider2ID  = "01a0ea76-0c00-7000-8000-00000000f05b"
	mysqlVerifyPassword     = "MySQL-Verify-2026!"
)

func openMySQLVerifyDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL HTTP integration")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if !strings.HasSuffix(database, "_verify") {
		t.Skipf("MySQL HTTP integration requires an isolated *_verify database, got %q", database)
	}
	return db
}

func execMySQLVerifyFixture(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(ctx, query, args...)
	require.NoError(t, err)
}

func seedMySQLVerifyAdmin(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO organizations (id, slug, display_name, status)
		VALUES (?, 'mysql-verify', 'MySQL Verify', 'active')`, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO applications
		(id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'mysql-verify-app', 'MySQL Verify App', 'identity', 'web', 'active', 'mysql-verify-client')`,
		mysqlVerifyAppID, mysqlVerifyOrgID)
	hash, err := cred.NewArgon2idProvider().Hash(mysqlVerifyPassword)
	require.NoError(t, err)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO users
		(id, organization_id, username, user_type, status, is_admin, is_verified)
		VALUES (?, ?, 'mysql-admin', 'human', 'active', true, true)`, mysqlVerifyUserID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_credentials
		(user_id, password_hash, password_algo, password_updated_at, need_update_password)
		VALUES (?, ?, 'argon2id', NOW(6), false)`, mysqlVerifyUserID, hash)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO platform_admins (id, user_id, created_by, is_active)
		VALUES (?, ?, ?, true)`, mysqlVerifyAdminID, mysqlVerifyUserID, mysqlVerifyUserID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO platform_admin_scopes
		(id, platform_admin_id, scope_type, target_tenants, expires_at, approved_by, approved_at, is_bootstrap)
		VALUES (?, ?, 'all', JSON_ARRAY(), DATE_ADD(NOW(6), INTERVAL 1 YEAR), NULL, NULL, true)`,
		mysqlVerifyScopeID, mysqlVerifyAdminID)
	modelText := `[request_definition]
r = sub, dom, obj, act
[policy_definition]
p = sub, dom, obj, act
[role_definition]
g = _, _, _
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = g(r.sub, p.sub, r.dom) && r.dom == p.dom && r.obj == p.obj && r.act == p.act`
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO models
		(id, organization_id, name, display_name, model_text)
		VALUES (?, ?, 'mysql-verify-model', 'MySQL Verify Model', ?)`,
		mysqlVerifyModelID, mysqlVerifyOrgID, modelText)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO enforcers
		(id, organization_id, name, display_name, model_id, is_enabled)
		VALUES (?, ?, 'mysql-verify-enforcer', 'MySQL Verify Enforcer', ?, true)`,
		mysqlVerifyEnforcerID, mysqlVerifyOrgID, mysqlVerifyModelID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO casbin_rules
		(id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', 'mysql-admin', 'mysql-verify', '*', '*')`,
		mysqlVerifyRuleID, mysqlVerifyEnforcerID)

	// Second distinct platform admin for the recon maker/checker approval.
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO users
		(id, organization_id, username, user_type, status, is_admin, is_verified)
		VALUES (?, ?, 'mysql-approver', 'human', 'active', true, true)`, mysqlVerifyUser2ID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_credentials
		(user_id, password_hash, password_algo, password_updated_at, need_update_password)
		VALUES (?, ?, 'argon2id', NOW(6), false)`, mysqlVerifyUser2ID, hash)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO platform_admins (id, user_id, created_by, is_active)
		VALUES (?, ?, ?, true)`, mysqlVerifyAdmin2ID, mysqlVerifyUser2ID, mysqlVerifyUserID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO platform_admin_scopes
		(id, platform_admin_id, scope_type, target_tenants, expires_at, approved_by, approved_at, is_bootstrap)
		VALUES (?, ?, 'all', JSON_ARRAY(), DATE_ADD(NOW(6), INTERVAL 1 YEAR), NULL, NULL, true)`,
		mysqlVerifyScope2ID, mysqlVerifyAdmin2ID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO casbin_rules
		(id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', 'mysql-approver', 'mysql-verify', '*', '*')`,
		"01a0ea76-0c00-7000-8000-00000000f011", mysqlVerifyEnforcerID)

	// Payment history and a resolved-ready reconciliation item.
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO payments
		(id, organization_id, name, display_name, provider, type, products, currency, price, status, created_at, updated_at, revision)
		VALUES (?, ?, 'http-payment', 'HTTP Payment', 'alipay', 'one-time', JSON_ARRAY(), 'CNY', 10.0000, 'succeeded', NOW(6), NOW(6), 1)`,
		mysqlVerifyPaymentID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO pay_recon_batches
		(id, organization_id, channel, batch_date, status, diff_count, created_at, updated_at, revision)
		VALUES (?, ?, 'alipay', CURDATE(), 'completed', 1, NOW(6), NOW(6), 1)`,
		mysqlVerifyBatchID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO pay_recon_items
		(id, batch_id, diff_type, local_payment_id, channel_amount, local_amount, resolved, resolution_state, created_at)
		VALUES (?, ?, 'amount_mismatch', ?, 11.0000, 10.0000, false, 'pending', NOW(6))`,
		mysqlVerifyItemID, mysqlVerifyBatchID, mysqlVerifyPaymentID)

	// Independent second tenant with its own payment/recon resources. The
	// authenticated session remains in the first organization for path-ID
	// cross-tenant attempts.
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO organizations (id, slug, display_name, status)
		VALUES (?, 'mysql-verify-other', 'MySQL Verify Other', 'active')`, mysqlVerifyOrg2ID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO payments
		(id, organization_id, name, display_name, provider, type, products, currency, price, status, created_at, updated_at, revision)
		VALUES (?, ?, 'other-payment', 'Other Payment', 'alipay', 'one-time', JSON_ARRAY(), 'CNY', 20.0000, 'succeeded', NOW(6), NOW(6), 1)`,
		mysqlVerifyPayment2ID, mysqlVerifyOrg2ID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO pay_recon_batches
		(id, organization_id, channel, batch_date, status, diff_count, created_at, updated_at, revision)
		VALUES (?, ?, 'alipay', CURDATE(), 'completed', 1, NOW(6), NOW(6), 1)`,
		mysqlVerifyBatch2ID, mysqlVerifyOrg2ID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO pay_recon_items
		(id, batch_id, diff_type, local_payment_id, channel_amount, local_amount, resolved, resolution_state, created_at)
		VALUES (?, ?, 'amount_mismatch', ?, 21.0000, 20.0000, false, 'pending', NOW(6))`,
		mysqlVerifyItem2ID, mysqlVerifyBatch2ID, mysqlVerifyPayment2ID)
}

func cleanupMySQLVerifyAdmin(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// 固定 ID + 本测试 organization；先清子表，避免外键阻断组织删除。
	statements := []struct {
		query string
		args  []any
	}{
		{`DELETE FROM idempotency_keys WHERE idempotency_key = ? OR organization_id = ?`, []any{mysqlVerifyIdempotency, mysqlVerifyOrgID}},
		{`DELETE FROM pay_recon_items WHERE batch_id IN (?, ?)`, []any{mysqlVerifyBatchID, mysqlVerifyBatch2ID}},
		{`DELETE FROM pay_recon_batches WHERE id IN (?, ?) OR organization_id IN (?, ?)`, []any{mysqlVerifyBatchID, mysqlVerifyBatch2ID, mysqlVerifyOrgID, mysqlVerifyOrg2ID}},
		{`DELETE FROM payments WHERE id IN (?, ?) OR organization_id IN (?, ?)`, []any{mysqlVerifyPaymentID, mysqlVerifyPayment2ID, mysqlVerifyOrgID, mysqlVerifyOrg2ID}},
		{`DELETE FROM pay_channel_configs WHERE id = ? OR organization_id = ?`, []any{mysqlVerifyChannelID, mysqlVerifyOrgID}},
		{`DELETE FROM access_lifecycle WHERE id = ? OR organization_id = ?`, []any{mysqlVerifyJITLifeID, mysqlVerifyOrgID}},
		{`DELETE FROM user_role_bindings WHERE user_id = ?`, []any{mysqlVerifyJITUserID}},
		{`DELETE FROM roles WHERE id = ?`, []any{mysqlVerifyJITRoleID}},
		{`DELETE FROM casbin_rules WHERE enforcer_id = ?`, []any{mysqlVerifyEnforcerID}},
		{`DELETE FROM enforcers WHERE id = ?`, []any{mysqlVerifyEnforcerID}},
		{`DELETE FROM models WHERE id = ?`, []any{mysqlVerifyModelID}},
		{`DELETE FROM platform_admin_scopes WHERE platform_admin_id IN (?, ?)`, []any{mysqlVerifyAdminID, mysqlVerifyAdmin2ID}},
		{`DELETE FROM platform_admins WHERE id IN (?, ?)`, []any{mysqlVerifyAdminID, mysqlVerifyAdmin2ID}},
		{`DELETE FROM verifications WHERE id = ? OR organization_id = ?`, []any{mysqlVerifyContactID, mysqlVerifyOrgID}},
		{`DELETE FROM trusted_devices WHERE user_id IN (?, ?, ?, ?, ?)`, []any{mysqlVerifyUserID, mysqlVerifyUser2ID, mysqlVerifyDisabledID, mysqlVerifyMfaUserID, mysqlVerifyJITUserID}},
		{`DELETE FROM access_tokens WHERE user_id IN (?, ?, ?, ?, ?)`, []any{mysqlVerifyUserID, mysqlVerifyUser2ID, mysqlVerifyDisabledID, mysqlVerifyMfaUserID, mysqlVerifyJITUserID}},
		{`DELETE FROM refresh_tokens WHERE user_id IN (?, ?, ?, ?, ?)`, []any{mysqlVerifyUserID, mysqlVerifyUser2ID, mysqlVerifyDisabledID, mysqlVerifyMfaUserID, mysqlVerifyJITUserID}},
		{`DELETE FROM sessions WHERE user_id IN (?, ?, ?, ?, ?)`, []any{mysqlVerifyUserID, mysqlVerifyUser2ID, mysqlVerifyDisabledID, mysqlVerifyMfaUserID, mysqlVerifyJITUserID}},
		{`DELETE FROM user_credentials WHERE user_id IN (?, ?, ?, ?, ?)`, []any{mysqlVerifyUserID, mysqlVerifyUser2ID, mysqlVerifyDisabledID, mysqlVerifyMfaUserID, mysqlVerifyJITUserID}},
		{`DELETE FROM user_profiles WHERE user_id IN (?, ?, ?, ?, ?)`, []any{mysqlVerifyUserID, mysqlVerifyUser2ID, mysqlVerifyDisabledID, mysqlVerifyMfaUserID, mysqlVerifyJITUserID}},
		{`DELETE FROM records WHERE organization_id = ?`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM outbox WHERE organization_id = ?`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM authorization_audit_records WHERE source_tenant IN (?, ?) OR target_tenant IN (?, ?)`, []any{mysqlVerifyOrgID, mysqlVerifyOrg2ID, mysqlVerifyOrgID, mysqlVerifyOrg2ID}},
		{`DELETE FROM secret_rotation_audit WHERE provider_id IN (SELECT id FROM providers WHERE organization_id = ?)`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM provider_secrets WHERE provider_id IN (SELECT id FROM providers WHERE organization_id = ?)`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM provider_configs WHERE provider_id IN (SELECT id FROM providers WHERE organization_id = ?)`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM providers WHERE organization_id = ?`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM users WHERE id IN (?, ?, ?, ?, ?)`, []any{mysqlVerifyUserID, mysqlVerifyUser2ID, mysqlVerifyDisabledID, mysqlVerifyMfaUserID, mysqlVerifyJITUserID}},
		{`DELETE FROM applications WHERE id = ?`, []any{mysqlVerifyAppID}},
		{`DELETE FROM organizations WHERE id IN (?, ?)`, []any{mysqlVerifyOrgID, mysqlVerifyOrg2ID}},
	}
	for _, statement := range statements {
		_, _ = db.ExecContext(ctx, statement.query, statement.args...)
	}
}

func mysqlVerifyRequest(t *testing.T, client *http.Client, method, url, csrf, idempotencyKey string, body any) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, url, reader)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := client.Do(req)
	require.NoError(t, err)
	return resp
}

func TestMySQLHTTPPlatformAdminGovernanceAllScopeAndSelfProtection(t *testing.T) {
	db := openMySQLVerifyDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	cleanupMySQLVerifyAdmin(t, db)
	seedMySQLVerifyAdmin(t, ctx, db)
	insertProvider := func(id, org, name string) {
		execMySQLVerifyFixture(t, ctx, db, `INSERT INTO providers
			(id, organization_id, name, display_name, category, provider_type, client_secret, client_secret2, password, app_secret)
			VALUES (?, ?, ?, ?, 'oauth', 'oidc', '', '', '', '')`, id, org, name, name)
	}
	insertProvider(mysqlVerifyProvider1ID, mysqlVerifyOrgID, "global-scope-own")
	insertProvider(mysqlVerifyProvider2ID, mysqlVerifyOrg2ID, "global-scope-other")
	t.Cleanup(func() {
		execMySQLVerifyFixture(t, context.Background(), db, `DELETE FROM providers WHERE id IN (?,?)`, mysqlVerifyProvider1ID, mysqlVerifyProvider2ID)
	})
	t.Cleanup(func() { cleanupMySQLVerifyAdmin(t, db) })

	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", os.Getenv("MYSQL_DSN"))
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	csrfResp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
	_, _ = io.Copy(io.Discard, csrfResp.Body)
	_ = csrfResp.Body.Close()
	var csrf string
	for _, cookie := range csrfResp.Cookies() {
		if cookie.Name == "csrf_token" {
			csrf = cookie.Value
		}
	}
	require.NotEmpty(t, csrf)
	loginResp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/auth/login", csrf, "", map[string]string{
		"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
		"username": "mysql-admin", "password": mysqlVerifyPassword,
	})
	loginBody, _ := io.ReadAll(loginResp.Body)
	_ = loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode, string(loginBody))

	otherJar, err := cookiejar.New(nil)
	require.NoError(t, err)
	otherClient := &http.Client{Jar: otherJar, Timeout: 20 * time.Second}
	otherCSRFResp := mysqlVerifyRequest(t, otherClient, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
	_, _ = io.Copy(io.Discard, otherCSRFResp.Body)
	_ = otherCSRFResp.Body.Close()
	var otherCSRF string
	for _, cookie := range otherCSRFResp.Cookies() {
		if cookie.Name == "csrf_token" {
			otherCSRF = cookie.Value
		}
	}
	require.NotEmpty(t, otherCSRF)
	otherLoginResp := mysqlVerifyRequest(t, otherClient, http.MethodPost, server.URL+"/api/v1/auth/login", otherCSRF, "", map[string]string{
		"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
		"username": "mysql-approver", "password": mysqlVerifyPassword,
	})
	otherLoginBody, _ := io.ReadAll(otherLoginResp.Body)
	_ = otherLoginResp.Body.Close()
	require.Equal(t, http.StatusOK, otherLoginResp.StatusCode, string(otherLoginBody))

	request := func(method, path, idempotency string, body any) (int, string) {
		resp := mysqlVerifyRequest(t, client, method, server.URL+path, csrf, idempotency, body)
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		return resp.StatusCode, string(raw)
	}
	status, body := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
	require.Equal(t, http.StatusOK, status, body)
	status, body = request(http.MethodGet, "/api/v1/platform-admin-scopes/"+mysqlVerifyScopeID, "", nil)
	require.Equal(t, http.StatusOK, status, body)
	status, body = request(http.MethodPost, "/api/v1/platform-admins/"+mysqlVerifyAdminID+":set-active",
		"01a0ea76-0c00-7000-8000-00000000f030", map[string]any{"active": false})
	require.Equal(t, http.StatusForbidden, status, body)
	status, body = request(http.MethodDelete, "/api/v1/platform-admins/"+mysqlVerifyAdminID,
		"01a0ea76-0c00-7000-8000-00000000f031", nil)
	require.Equal(t, http.StatusForbidden, status, body)
	var active bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT is_active FROM platform_admins WHERE id=?`, mysqlVerifyAdminID).Scan(&active))
	require.True(t, active)
	var activeSessions int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id=? AND revoked_at IS NULL`, mysqlVerifyUserID).Scan(&activeSessions))
	require.Greater(t, activeSessions, 0)

	execMySQLVerifyFixture(t, ctx, db,
		`UPDATE platform_admin_scopes SET scope_type='targeted', target_tenants=JSON_ARRAY(?) WHERE id=?`,
		mysqlVerifyOrgID, mysqlVerifyScopeID)
	require.Eventually(t, func() bool {
		status, _ := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
		return status == http.StatusForbidden
	}, 10*time.Second, 100*time.Millisecond)
	for _, path := range []string{"/api/v1/global/users", "/api/v1/global/providers"} {
		status, body = request(http.MethodGet, path+"?organizationId="+mysqlVerifyOrg2ID, "", nil)
		require.Equal(t, http.StatusForbidden, status, "%s must deny an unauthorized explicit target: %s", path, body)
		status, body = request(http.MethodGet, path, "", nil)
		require.Equal(t, http.StatusOK, status, "%s: %s", path, body)
		require.NotContains(t, body, mysqlVerifyOrg2ID, "%s leaked another tenant without an explicit target", path)
		require.Contains(t, body, mysqlVerifyOrgID, "%s lost the session tenant filter", path)
	}
	routeCases := []struct {
		method string
		path   string
		key    string
		body   any
	}{
		{http.MethodGet, "/api/v1/platform-admins/" + mysqlVerifyAdminID, "", nil},
		{http.MethodPost, "/api/v1/platform-admins", "01a0ea76-0c00-7000-8000-00000000f032", map[string]any{"userId": mysqlVerifyUser2ID}},
		{http.MethodPatch, "/api/v1/platform-admins/" + mysqlVerifyAdmin2ID, "01a0ea76-0c00-7000-8000-00000000f033", map[string]any{}},
		{http.MethodPost, "/api/v1/platform-admins/" + mysqlVerifyAdmin2ID + ":set-active", "01a0ea76-0c00-7000-8000-00000000f034", map[string]any{"active": false}},
		{http.MethodDelete, "/api/v1/platform-admins/" + mysqlVerifyAdmin2ID, "01a0ea76-0c00-7000-8000-00000000f035", nil},
		{http.MethodGet, "/api/v1/platform-admins/" + mysqlVerifyAdmin2ID + "/scopes", "", nil},
		{http.MethodPost, "/api/v1/platform-admins/" + mysqlVerifyAdmin2ID + "/scopes", "01a0ea76-0c00-7000-8000-00000000f036", map[string]any{"scopeType": "targeted", "targetTenants": []string{mysqlVerifyOrgID}, "expiresAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}},
		{http.MethodDelete, "/api/v1/platform-admin-scopes/" + mysqlVerifyScope2ID, "01a0ea76-0c00-7000-8000-00000000f037", nil},
		{http.MethodPost, "/api/v1/platform-admin-scopes/" + mysqlVerifyScope2ID + ":approve", "01a0ea76-0c00-7000-8000-00000000f038", map[string]any{}},
	}
	for _, tc := range routeCases {
		status, body = request(tc.method, tc.path, tc.key, tc.body)
		require.Equal(t, http.StatusForbidden, status, "%s %s: %s", tc.method, tc.path, body)
	}
	execMySQLVerifyFixture(t, ctx, db, `UPDATE platform_admin_scopes SET is_bootstrap=false WHERE id=?`, mysqlVerifyScopeID)
	require.Eventually(t, func() bool {
		status, _ := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
		return status == http.StatusForbidden
	}, 10*time.Second, 100*time.Millisecond)
	execMySQLVerifyFixture(t, ctx, db,
		`UPDATE platform_admin_scopes SET scope_type='all', target_tenants=JSON_ARRAY(), expires_at=DATE_ADD(NOW(6), INTERVAL 1 HOUR), is_bootstrap=true WHERE id=?`, mysqlVerifyScopeID)
	require.Eventually(t, func() bool {
		status, _ := request(http.MethodGet, "/api/v1/platform-admins", "", nil)
		return status == http.StatusOK
	}, 10*time.Second, 100*time.Millisecond)
	status, body = request(http.MethodPost, "/api/v1/platform-admins/"+mysqlVerifyAdmin2ID+":set-active",
		"01a0ea76-0c00-7000-8000-00000000f039", map[string]any{"active": false})
	require.Equal(t, http.StatusOK, status, body)
	accountResp, err := otherClient.Get(server.URL + "/api/v1/auth/account")
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, accountResp.Body)
	_ = accountResp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, accountResp.StatusCode)
	var otherActive bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT is_active FROM platform_admins WHERE id=?`, mysqlVerifyAdmin2ID).Scan(&otherActive))
	require.False(t, otherActive)
	var otherActiveSessions int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id=? AND revoked_at IS NULL`, mysqlVerifyUser2ID).Scan(&otherActiveSessions))
	require.Zero(t, otherActiveSessions)
}

func TestMySQLHTTPProviderConfigMaskingAndTenantScope(t *testing.T) {
	db := openMySQLVerifyDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	cleanupMySQLVerifyAdmin(t, db)
	seedMySQLVerifyAdmin(t, ctx, db)
	t.Cleanup(func() { cleanupMySQLVerifyAdmin(t, db) })

	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", os.Getenv("MYSQL_DSN"))
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	csrfResp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
	_, _ = io.Copy(io.Discard, csrfResp.Body)
	_ = csrfResp.Body.Close()
	var csrf string
	for _, cookie := range csrfResp.Cookies() {
		if cookie.Name == "csrf_token" {
			csrf = cookie.Value
		}
	}
	require.NotEmpty(t, csrf)
	loginResp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/auth/login", csrf, "", map[string]string{
		"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
		"username": "mysql-admin", "password": mysqlVerifyPassword,
	})
	loginBody, _ := io.ReadAll(loginResp.Body)
	_ = loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode, string(loginBody))

	createResp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/providers", csrf, "01a0ea76-0c00-7000-8000-00000000f01c", map[string]any{
		"organizationId": mysqlVerifyOrgID,
		"name":           "mysql-config-verify", "displayName": "MySQL Config Verify",
		"category": "oauth", "providerType": "oidc",
	})
	// CreateProviderRequest has no ID field; a generated id is returned.
	createBody, _ := io.ReadAll(createResp.Body)
	_ = createResp.Body.Close()
	require.Equal(t, http.StatusCreated, createResp.StatusCode, string(createBody))
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(createBody, &created))
	require.NotEmpty(t, created.ID)

	var providerRevision int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT revision FROM providers WHERE id=?`, created.ID).Scan(&providerRevision))
	patchProviderResp := mysqlVerifyRequest(t, client, http.MethodPatch,
		server.URL+"/api/v1/providers/"+created.ID+"?organizationId="+mysqlVerifyOrgID,
		csrf, "01a0ea76-0c00-7000-8000-00000000f023",
		map[string]any{"displayName": "MySQL Config Verify Updated", "revision": providerRevision})
	patchProviderBody, _ := io.ReadAll(patchProviderResp.Body)
	_ = patchProviderResp.Body.Close()
	require.Equal(t, http.StatusOK, patchProviderResp.StatusCode, string(patchProviderBody))

	secret := "mysql-config-secret-value"
	nested := map[string]any{
		"clientSecret": secret,
		"tokenUrl":     "https://idp.example.com/token",
		"items":        []any{map[string]any{"apiKey": secret, "publicKey": "public-value"}},
	}
	putConfig := func(provider, org string, config map[string]any, idempotency string) int {
		resp := mysqlVerifyRequest(t, client, http.MethodPut,
			server.URL+"/api/v1/providers/"+provider+"/config?organizationId="+org,
			csrf, idempotency, map[string]any{"configType": "default", "config": config})
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	require.Equal(t, http.StatusOK, putConfig(created.ID, mysqlVerifyOrgID, nested, "01a0ea76-0c00-7000-8000-00000000f01d"))

	getConfig := func(provider, org string) (int, map[string]any) {
		resp := mysqlVerifyRequest(t, client, http.MethodGet,
			server.URL+"/api/v1/providers/"+provider+"/config?organizationId="+org, csrf, "", nil)
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		if resp.StatusCode != http.StatusOK {
			return resp.StatusCode, nil
		}
		var payload struct {
			Config map[string]any `json:"config"`
		}
		require.NoError(t, json.Unmarshal(body, &payload), string(body))
		return resp.StatusCode, payload.Config
	}
	status, masked := getConfig(created.ID, mysqlVerifyOrgID)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "******", masked["clientSecret"])
	require.Equal(t, "https://idp.example.com/token", masked["tokenUrl"])
	items, ok := masked["items"].([]any)
	require.True(t, ok)
	item := items[0].(map[string]any)
	require.Equal(t, "******", item["apiKey"])
	require.Equal(t, "public-value", item["publicKey"])
	rawConfig, err := json.Marshal(masked)
	require.NoError(t, err)
	require.NotContains(t, string(rawConfig), secret)

	// Submitting the read-back mask must preserve the stored secret, while a
	// genuine new value rotates it and an explicit empty value clears it.
	require.Equal(t, http.StatusOK, putConfig(created.ID, mysqlVerifyOrgID, masked, "01a0ea76-0c00-7000-8000-00000000f01e"))
	var stored string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT JSON_UNQUOTE(JSON_EXTRACT(config, '$.clientSecret')) FROM provider_configs WHERE provider_id=? AND config_type='default'`,
		created.ID).Scan(&stored))
	require.Equal(t, secret, stored)

	nested["clientSecret"] = "rotated-secret-value"
	require.Equal(t, http.StatusOK, putConfig(created.ID, mysqlVerifyOrgID, nested, "01a0ea76-0c00-7000-8000-00000000f020"))
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT JSON_UNQUOTE(JSON_EXTRACT(config, '$.clientSecret')) FROM provider_configs WHERE provider_id=? AND config_type='default'`,
		created.ID).Scan(&stored))
	require.Equal(t, "rotated-secret-value", stored)
	nested["clientSecret"] = ""
	require.Equal(t, http.StatusOK, putConfig(created.ID, mysqlVerifyOrgID, nested, "01a0ea76-0c00-7000-8000-00000000f021"))
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT JSON_UNQUOTE(JSON_EXTRACT(config, '$.clientSecret')) FROM provider_configs WHERE provider_id=? AND config_type='default'`,
		created.ID).Scan(&stored))
	require.Empty(t, stored)

	reservedResp := mysqlVerifyRequest(t, client, http.MethodPut,
		server.URL+"/api/v1/providers/"+created.ID+"/config?organizationId="+mysqlVerifyOrgID,
		csrf, "01a0ea76-0c00-7000-8000-00000000f022",
		map[string]any{"configType": "_provider_registry_v1", "config": map[string]any{"family": "payment"}})
	_, _ = io.Copy(io.Discard, reservedResp.Body)
	_ = reservedResp.Body.Close()
	require.Equal(t, http.StatusForbidden, reservedResp.StatusCode)

	status, _ = getConfig(created.ID, mysqlVerifyOrg2ID)
	require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status)
}

func TestMySQLHTTPDisabledUserSessionRevocation(t *testing.T) {
	db := openMySQLVerifyDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	cleanupMySQLVerifyAdmin(t, db)
	seedMySQLVerifyAdmin(t, ctx, db)
	t.Cleanup(func() { cleanupMySQLVerifyAdmin(t, db) })

	hash, err := cred.NewArgon2idProvider().Hash(mysqlVerifyPassword)
	require.NoError(t, err)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO users
		(id, organization_id, username, user_type, status, is_admin, is_verified)
		VALUES (?, ?, 'mysql-disabled-user', 'human', 'active', false, true)`, mysqlVerifyDisabledID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_credentials
		(user_id, password_hash, password_algo, password_updated_at, need_update_password)
		VALUES (?, ?, 'argon2id', NOW(6), false)`, mysqlVerifyDisabledID, hash)

	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", os.Getenv("MYSQL_DSN"))
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()

	newClientAndCSRF := func() (*http.Client, string) {
		jar, jarErr := cookiejar.New(nil)
		require.NoError(t, jarErr)
		client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
		resp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		var csrf string
		for _, cookie := range resp.Cookies() {
			if cookie.Name == "csrf_token" {
				csrf = cookie.Value
			}
		}
		require.NotEmpty(t, csrf)
		return client, csrf
	}
	login := func(client *http.Client, csrf, username string) {
		resp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/auth/login", csrf, "", map[string]string{
			"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
			"username": username, "password": mysqlVerifyPassword,
		})
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
	}
	assertAccountStatus := func(client *http.Client, csrf string, want int) {
		resp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/account", csrf, "", nil)
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		require.Equal(t, want, resp.StatusCode, string(body))
	}

	adminClient, adminCSRF := newClientAndCSRF()
	login(adminClient, adminCSRF, "mysql-admin")
	userClient, userCSRF := newClientAndCSRF()
	login(userClient, userCSRF, "mysql-disabled-user")
	assertAccountStatus(userClient, userCSRF, http.StatusOK)

	var revision int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT revision FROM users WHERE id=?`, mysqlVerifyDisabledID).Scan(&revision))
	patchResp := mysqlVerifyRequest(t, adminClient, http.MethodPatch,
		server.URL+"/api/v1/users/"+mysqlVerifyDisabledID+"?organizationId="+mysqlVerifyOrgID,
		adminCSRF, "01a0ea76-0c00-7000-8000-00000000f01b",
		map[string]any{"status": "disabled", "revision": revision})
	patchBody, _ := io.ReadAll(patchResp.Body)
	_ = patchResp.Body.Close()
	require.Equal(t, http.StatusOK, patchResp.StatusCode, string(patchBody))

	assertAccountStatus(userClient, userCSRF, http.StatusUnauthorized)
	assertAccountStatus(adminClient, adminCSRF, http.StatusOK)

	reloginClient, reloginCSRF := newClientAndCSRF()
	resp := mysqlVerifyRequest(t, reloginClient, http.MethodPost, server.URL+"/api/v1/auth/login", reloginCSRF, "", map[string]string{
		"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
		"username": "mysql-disabled-user", "password": mysqlVerifyPassword,
	})
	loginBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode, string(loginBody))

	var activeSessions int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sessions WHERE user_id=? AND revoked_at IS NULL AND session_state='active'`,
		mysqlVerifyDisabledID).Scan(&activeSessions))
	require.Zero(t, activeSessions, "deactivating write must revoke existing sessions in MySQL")
}

func TestMySQLHTTPMfaFactorRemovalRevokesTargetSessions(t *testing.T) {
	db := openMySQLVerifyDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	cleanupMySQLVerifyAdmin(t, db)
	seedMySQLVerifyAdmin(t, ctx, db)
	t.Cleanup(func() { cleanupMySQLVerifyAdmin(t, db) })

	hash, err := cred.NewArgon2idProvider().Hash(mysqlVerifyPassword)
	require.NoError(t, err)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO users
		(id, organization_id, username, user_type, status, is_admin, is_verified, revision)
		VALUES (?, ?, 'mysql-mfa-user', 'human', 'active', false, true, 1)`, mysqlVerifyMfaUserID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_credentials
		(user_id, password_hash, password_algo, password_updated_at, need_update_password)
		VALUES (?, ?, 'argon2id', NOW(6), false)`, mysqlVerifyMfaUserID, hash)
	// Keep the factor disabled so password login creates the session directly;
	// deleting the stored factor row is still the access-revocation event under test.
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_mfa_methods
		(id, user_id, method_type, enabled, verified, display_name, revision)
		VALUES (?, ?, 'totp', false, true, 'Test TOTP', 1)`, mysqlVerifyMfaMethodID, mysqlVerifyMfaUserID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO access_tokens
		(id, user_id, application_id, token_hash, token_prefix, expires_at)
		VALUES (?, ?, ?, ?, 'mfa-at-', DATE_ADD(NOW(6), INTERVAL 1 HOUR))`,
		mysqlVerifyMfaAccessID, mysqlVerifyMfaUserID, mysqlVerifyAppID, "mfa-access-hash-"+mysqlVerifyMfaAccessID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO refresh_tokens
		(id, user_id, application_id, token_hash, token_prefix, expires_at)
		VALUES (?, ?, ?, ?, 'mfa-rt-', DATE_ADD(NOW(6), INTERVAL 1 HOUR))`,
		mysqlVerifyMfaRefreshID, mysqlVerifyMfaUserID, mysqlVerifyAppID, "mfa-refresh-hash-"+mysqlVerifyMfaRefreshID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO trusted_devices
		(id, organization_id, user_id, device_credential_id, device_public_key, ua_hash, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, DATE_ADD(NOW(6), INTERVAL 1 DAY))`,
		mysqlVerifyMfaDeviceID, mysqlVerifyOrgID, mysqlVerifyMfaUserID,
		strings.Repeat("a", 64), []byte("test-public-key"), strings.Repeat("b", 64))
	newEmail := "mfa-user-new@example.test"
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO verifications
		(id, organization_id, type, recipient, code, status, expires_at)
		VALUES (?, ?, 'email', ?, '123456', 'pending', DATE_ADD(NOW(6), INTERVAL 10 MINUTE))`,
		mysqlVerifyContactID, mysqlVerifyOrgID, newEmail)

	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", os.Getenv("MYSQL_DSN"))
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()

	newClientAndCSRF := func() (*http.Client, string) {
		jar, jarErr := cookiejar.New(nil)
		require.NoError(t, jarErr)
		client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
		resp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		var csrf string
		for _, cookie := range resp.Cookies() {
			if cookie.Name == "csrf_token" {
				csrf = cookie.Value
			}
		}
		require.NotEmpty(t, csrf)
		return client, csrf
	}
	login := func(client *http.Client, csrf, username string) {
		resp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/auth/login", csrf, "", map[string]string{
			"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
			"username": username, "password": mysqlVerifyPassword,
		})
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
	}
	assertAccountStatus := func(client *http.Client, csrf string, want int) {
		resp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/account", csrf, "", nil)
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		require.Equal(t, want, resp.StatusCode, string(body))
	}

	adminClient, adminCSRF := newClientAndCSRF()
	login(adminClient, adminCSRF, "mysql-admin")
	userClient, userCSRF := newClientAndCSRF()
	login(userClient, userCSRF, "mysql-mfa-user")
	assertAccountStatus(userClient, userCSRF, http.StatusOK)

	bindResp := mysqlVerifyRequest(t, userClient, http.MethodPatch, server.URL+"/api/v1/auth/account",
		userCSRF, "", map[string]any{"email": "mfa-user-new@example.test", "verificationCode": "123456"})
	bindBody, readErr := io.ReadAll(bindResp.Body)
	_ = bindResp.Body.Close()
	require.NoError(t, readErr)
	require.Equal(t, http.StatusOK, bindResp.StatusCode, string(bindBody))
	var boundEmail string
	var emailVerified bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT p.email, p.email_verified FROM user_profiles p WHERE p.user_id=?`, mysqlVerifyMfaUserID).Scan(&boundEmail, &emailVerified))
	require.Equal(t, "mfa-user-new@example.test", boundEmail)
	require.True(t, emailVerified)

	// Login updates last_signin_at and the account PATCH advances users.revision;
	// use the current row version just as the detail page would after refreshing.
	var mfaRevision int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT revision FROM users WHERE id=?`, mysqlVerifyMfaUserID).Scan(&mfaRevision))
	putResp := mysqlVerifyRequest(t, adminClient, http.MethodPut,
		server.URL+"/api/v1/users/"+mysqlVerifyMfaUserID+"/mfa-methods?organizationId="+mysqlVerifyOrgID,
		adminCSRF, "", map[string]any{"revision": mfaRevision, "items": []any{}})
	putBody, readErr := io.ReadAll(putResp.Body)
	_ = putResp.Body.Close()
	require.NoError(t, readErr)
	require.Equal(t, http.StatusOK, putResp.StatusCode, string(putBody))

	assertAccountStatus(userClient, userCSRF, http.StatusUnauthorized)
	assertAccountStatus(adminClient, adminCSRF, http.StatusOK)
	var activeSessions int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sessions WHERE user_id=? AND revoked_at IS NULL AND session_state='active'`,
		mysqlVerifyMfaUserID).Scan(&activeSessions))
	require.Zero(t, activeSessions)
	var revokedAccess, revokedRefresh *time.Time
	require.NoError(t, db.QueryRowContext(ctx, `SELECT revoked_at FROM access_tokens WHERE id=?`, mysqlVerifyMfaAccessID).Scan(&revokedAccess))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT revoked_at FROM refresh_tokens WHERE id=?`, mysqlVerifyMfaRefreshID).Scan(&revokedRefresh))
	require.NotNil(t, revokedAccess, "factor removal must revoke standalone access tokens")
	require.NotNil(t, revokedRefresh, "factor removal must revoke refresh tokens")
	var revokedDevice *time.Time
	require.NoError(t, db.QueryRowContext(ctx, `SELECT revoked_at FROM trusted_devices WHERE id=?`, mysqlVerifyMfaDeviceID).Scan(&revokedDevice))
	require.NotNil(t, revokedDevice, "factor removal must revoke trusted-device MFA substitutes")
}

func TestMySQLHTTPJITRoleDoesNotGrantOrdinaryInheritance(t *testing.T) {
	db := openMySQLVerifyDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	cleanupMySQLVerifyAdmin(t, db)
	seedMySQLVerifyAdmin(t, ctx, db)
	t.Cleanup(func() { cleanupMySQLVerifyAdmin(t, db) })

	hash, err := cred.NewArgon2idProvider().Hash(mysqlVerifyPassword)
	require.NoError(t, err)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO users
		(id, organization_id, username, user_type, status, is_admin, is_verified, revision)
		VALUES (?, ?, 'mysql-jit-user', 'human', 'active', false, true, 1)`, mysqlVerifyJITUserID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_credentials
		(user_id, password_hash, password_algo, password_updated_at, need_update_password)
		VALUES (?, ?, 'argon2id', NOW(6), false)`, mysqlVerifyJITUserID, hash)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO roles
		(id, organization_id, name, display_name, is_enabled)
		VALUES (?, ?, 'jit-users-reader', 'JIT Users Reader', true)`, mysqlVerifyJITRoleID, mysqlVerifyOrgID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_role_bindings
		(user_id, role_id, source, starts_at, expires_at, lifecycle_id)
		VALUES (?, ?, 'iga_jit', DATE_SUB(NOW(6), INTERVAL 1 MINUTE), DATE_ADD(NOW(6), INTERVAL 1 HOUR), ?)`,
		mysqlVerifyJITUserID, mysqlVerifyJITRoleID, mysqlVerifyJITLifeID)
	// This represents inheritance written by the pre-fix projection. The
	// ordinary request must not inherit the role's broad p-policy.
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO casbin_rules
		(id, enforcer_id, ptype, v0, v1, v2)
		VALUES (?, ?, 'g', 'mysql-jit-user', 'jit-users-reader', 'mysql-verify')`, mysqlVerifyJITLegacyGID, mysqlVerifyEnforcerID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO casbin_rules
		(id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', 'jit-users-reader', 'mysql-verify', '*', '*')`, mysqlVerifyJITRolePolID, mysqlVerifyEnforcerID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO access_lifecycle
		(id, organization_id, user_id, role_id, enforcer_id, resource, action, policy_id, starts_at, expires_at, status)
		VALUES (?, ?, ?, ?, ?, 'users', 'read', ?, DATE_SUB(NOW(6), INTERVAL 1 MINUTE), DATE_ADD(NOW(6), INTERVAL 1 HOUR), 'active')`,
		mysqlVerifyJITLifeID, mysqlVerifyOrgID, mysqlVerifyJITUserID, mysqlVerifyJITRoleID, mysqlVerifyEnforcerID, mysqlVerifyJITPolicyID)
	metadata := `{"source":"iga_jit","lifecycleId":"` + mysqlVerifyJITLifeID + `","startsAt":"` + time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano) + `"}`
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO casbin_rules
		(id, enforcer_id, ptype, v0, v1, v2, v3, v4, v5)
		VALUES (?, ?, 'p', 'mysql-jit-user', 'mysql-verify', 'users', 'read', ?, ?)`,
		mysqlVerifyJITPolicyID, mysqlVerifyEnforcerID, time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), metadata)

	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", os.Getenv("MYSQL_DSN"))
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()

	// Let the real worker reconcile the pre-fix grouping edge before making
	// the ordinary-session assertion. This verifies convergence, not an
	// unsupported claim that stale edges are filtered at load time.
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO outbox
		(id, organization_id, aggregate_type, aggregate_id, event_type, event_version, payload, headers, status, attempts, max_attempts, available_at)
		VALUES (?, ?, 'user_role_projection', ?, 'user.role_bindings.projection_requested', 1, ?, '{}', 'pending', 0, 12, NOW(6))`,
		mysqlVerifyJITEventID, mysqlVerifyOrgID, mysqlVerifyJITUserID, `{"userId":"`+mysqlVerifyJITUserID+`"}`)
	require.Eventually(t, func() bool {
		var status string
		if err := db.QueryRowContext(context.Background(), `SELECT status FROM outbox WHERE id=?`, mysqlVerifyJITEventID).Scan(&status); err != nil {
			return false
		}
		return status == "succeeded"
	}, 15*time.Second, 50*time.Millisecond)
	var legacyEdges int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM casbin_rules WHERE id=? AND ptype='g'`, mysqlVerifyJITLegacyGID).Scan(&legacyEdges))
	require.Zero(t, legacyEdges)

	newClientAndCSRF := func() (*http.Client, string) {
		jar, jarErr := cookiejar.New(nil)
		require.NoError(t, jarErr)
		client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
		csrfResp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
		_, _ = io.Copy(io.Discard, csrfResp.Body)
		_ = csrfResp.Body.Close()
		var csrf string
		for _, cookie := range csrfResp.Cookies() {
			if cookie.Name == "csrf_token" {
				csrf = cookie.Value
			}
		}
		require.NotEmpty(t, csrf)
		return client, csrf
	}
	login := func(client *http.Client, csrf, username string) {
		loginResp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/auth/login", csrf, "", map[string]string{
			"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
			"username": username, "password": mysqlVerifyPassword,
		})
		loginBody, _ := io.ReadAll(loginResp.Body)
		_ = loginResp.Body.Close()
		require.Equal(t, http.StatusOK, loginResp.StatusCode, string(loginBody))
	}
	client, csrf := newClientAndCSRF()
	login(client, csrf, "mysql-jit-user")
	adminClient, adminCSRF := newClientAndCSRF()
	login(adminClient, adminCSRF, "mysql-admin")

	getStatus := func(path string) int {
		resp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+path, csrf, "", nil)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	require.Equal(t, http.StatusForbidden, getStatus("/api/v1/users?organizationId="+mysqlVerifyOrgID),
		"ordinary session must not inherit the JIT role's wildcard policy")

	var sessionID string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT id FROM sessions WHERE user_id=? AND session_state='active' ORDER BY created_at DESC LIMIT 1`, mysqlVerifyJITUserID).Scan(&sessionID))
	execMySQLVerifyFixture(t, ctx, db, `UPDATE sessions SET is_privileged=true, lifecycle_id=? WHERE id=?`, mysqlVerifyJITLifeID, sessionID)
	require.Equal(t, http.StatusOK, getStatus("/api/v1/users?organizationId="+mysqlVerifyOrgID),
		"matching privileged lifecycle and declared users:read policy must allow")
	require.Equal(t, http.StatusForbidden, getStatus("/api/v1/roles?organizationId="+mysqlVerifyOrgID),
		"JIT grant must not expand beyond its declared resource/action")

	deleteWhileActive := mysqlVerifyRequest(t, adminClient, http.MethodDelete,
		server.URL+"/api/v1/roles/"+mysqlVerifyJITRoleID+"?organizationId="+mysqlVerifyOrgID,
		adminCSRF, "", nil)
	_, _ = io.Copy(io.Discard, deleteWhileActive.Body)
	_ = deleteWhileActive.Body.Close()
	require.Equal(t, http.StatusConflict, deleteWhileActive.StatusCode,
		"role deletion must not cascade away active lifecycle before JIT artifacts are reclaimed")
	var roleStillExists, lifecycleStillExists int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM roles WHERE id=?`, mysqlVerifyJITRoleID).Scan(&roleStillExists))
	require.Equal(t, 1, roleStillExists)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM access_lifecycle WHERE id=? AND status='active'`, mysqlVerifyJITLifeID).Scan(&lifecycleStillExists))
	require.Equal(t, 1, lifecycleStillExists)

	revokeResp := mysqlVerifyRequest(t, adminClient, http.MethodPatch,
		server.URL+"/api/v1/iga/access-lifecycle/"+mysqlVerifyJITLifeID+"/status?organizationId="+mysqlVerifyOrgID,
		adminCSRF, mysqlVerifyJITRevokeKey, map[string]any{"status": "revoked"})
	revokeBody, _ := io.ReadAll(revokeResp.Body)
	_ = revokeResp.Body.Close()
	require.Equal(t, http.StatusOK, revokeResp.StatusCode, string(revokeBody))
	require.Eventually(t, func() bool {
		return getStatus("/api/v1/auth/account") == http.StatusUnauthorized
	}, 10*time.Second, 50*time.Millisecond, "privileged session must be revoked by lifecycle reclaim")
	var remainingBindings, remainingPolicies, revokedSessions int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM user_role_bindings WHERE lifecycle_id=?`, mysqlVerifyJITLifeID).Scan(&remainingBindings))
	require.Zero(t, remainingBindings)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM casbin_rules WHERE id=? AND ptype='p'`, mysqlVerifyJITPolicyID).Scan(&remainingPolicies))
	require.Zero(t, remainingPolicies)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM sessions WHERE id=? AND revoked_at IS NOT NULL AND is_privileged=false`, sessionID).Scan(&revokedSessions))
	require.Equal(t, 1, revokedSessions)
}

func TestMySQLHTTPLoginManagementReadAndPaymentConfig(t *testing.T) {
	db := openMySQLVerifyDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	// 允许进程上次被强杀后重跑；只清理本组固定 ID/组织的数据。
	cleanupMySQLVerifyAdmin(t, db)
	seedMySQLVerifyAdmin(t, ctx, db)
	t.Cleanup(func() { cleanupMySQLVerifyAdmin(t, db) })

	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", os.Getenv("MYSQL_DSN"))
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)

	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}

	csrfResp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
	_, _ = io.Copy(io.Discard, csrfResp.Body)
	_ = csrfResp.Body.Close()
	var csrf string
	for _, cookie := range csrfResp.Cookies() {
		if cookie.Name == "csrf_token" {
			csrf = cookie.Value
		}
	}
	require.NotEmpty(t, csrf)

	loginResp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/auth/login", csrf, "", map[string]string{
		"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
		"username": "mysql-admin", "password": mysqlVerifyPassword,
	})
	loginBody, _ := io.ReadAll(loginResp.Body)
	_ = loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode, string(loginBody))

	orgResp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/organizations?page=1&pageSize=10", csrf, "", nil)
	orgBody, _ := io.ReadAll(orgResp.Body)
	_ = orgResp.Body.Close()
	require.Equal(t, http.StatusOK, orgResp.StatusCode, string(orgBody))

	listResp := mysqlVerifyRequest(t, client, http.MethodGet, server.URL+"/api/v1/pay-channel-configs?organizationId="+mysqlVerifyOrgID, csrf, "", nil)
	listBody, _ := io.ReadAll(listResp.Body)
	_ = listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode, string(listBody))

	createResp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/pay-channel-configs", csrf, mysqlVerifyIdempotency, map[string]any{
		"id":             mysqlVerifyChannelID,
		"organizationId": mysqlVerifyOrgID,
		"channel":        "alipay",
		"environment":    "sandbox",
		"config":         map[string]string{"appId": "mysql-verify-app", "privateKey": "not-a-real-key"},
	})
	createBody, _ := io.ReadAll(createResp.Body)
	_ = createResp.Body.Close()
	require.Equal(t, http.StatusCreated, createResp.StatusCode, string(createBody))

	replayResp := mysqlVerifyRequest(t, client, http.MethodPost, server.URL+"/api/v1/pay-channel-configs", csrf, mysqlVerifyIdempotency, map[string]any{
		"id":             mysqlVerifyChannelID,
		"organizationId": mysqlVerifyOrgID,
		"channel":        "alipay",
		"environment":    "sandbox",
		"config":         map[string]string{"appId": "mysql-verify-app", "privateKey": "not-a-real-key"},
	})
	replayBody, _ := io.ReadAll(replayResp.Body)
	_ = replayResp.Body.Close()
	require.Equal(t, http.StatusCreated, replayResp.StatusCode, string(replayBody))
	require.JSONEq(t, string(createBody), string(replayBody))

	var channelCount int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pay_channel_configs WHERE id = ? AND organization_id = ?`,
		mysqlVerifyChannelID, mysqlVerifyOrgID).Scan(&channelCount))
	require.Equal(t, 1, channelCount, "same idempotency key must not create a second config")

	getResp := mysqlVerifyRequest(t, client, http.MethodGet,
		server.URL+"/api/v1/pay-channel-configs/"+mysqlVerifyChannelID+"?organizationId="+mysqlVerifyOrgID,
		csrf, "", nil)
	getBody, _ := io.ReadAll(getResp.Body)
	_ = getResp.Body.Close()
	require.Equal(t, http.StatusOK, getResp.StatusCode, string(getBody))

	// Payment history must use the MySQL repository and trusted tenant scope.
	paymentsResp := mysqlVerifyRequest(t, client, http.MethodGet,
		server.URL+"/api/v1/payments?organizationId="+mysqlVerifyOrgID+"&page=1&pageSize=10", csrf, "", nil)
	paymentsBody, _ := io.ReadAll(paymentsResp.Body)
	_ = paymentsResp.Body.Close()
	require.Equal(t, http.StatusOK, paymentsResp.StatusCode, string(paymentsBody))
	require.Contains(t, string(paymentsBody), mysqlVerifyPaymentID)

	resolveResp := mysqlVerifyRequest(t, client, http.MethodPost,
		server.URL+"/api/v1/pay-recon-items/"+mysqlVerifyItemID+":resolve?organizationId="+mysqlVerifyOrgID,
		csrf, "01a0ea76-0c00-7000-8000-00000000f012", map[string]any{"note": "verified against channel report"})
	resolveBody, _ := io.ReadAll(resolveResp.Body)
	_ = resolveResp.Body.Close()
	require.Equal(t, http.StatusOK, resolveResp.StatusCode, string(resolveBody))

	// The resolver cannot self-approve; the distinct approver must log in and
	// complete the second-person review through the real HTTP stack.
	selfApproveResp := mysqlVerifyRequest(t, client, http.MethodPost,
		server.URL+"/api/v1/pay-recon-items/"+mysqlVerifyItemID+":approve?organizationId="+mysqlVerifyOrgID,
		csrf, "01a0ea76-0c00-7000-8000-00000000f013", map[string]any{})
	_, _ = io.Copy(io.Discard, selfApproveResp.Body)
	_ = selfApproveResp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, selfApproveResp.StatusCode)

	approverJar, err := cookiejar.New(nil)
	require.NoError(t, err)
	approverClient := &http.Client{Jar: approverJar, Timeout: 20 * time.Second}
	approverCSRFResp := mysqlVerifyRequest(t, approverClient, http.MethodGet, server.URL+"/api/v1/auth/contact", "", "", nil)
	_, _ = io.Copy(io.Discard, approverCSRFResp.Body)
	_ = approverCSRFResp.Body.Close()
	var approverCSRF string
	for _, cookie := range approverCSRFResp.Cookies() {
		if cookie.Name == "csrf_token" {
			approverCSRF = cookie.Value
		}
	}
	require.NotEmpty(t, approverCSRF)
	approverLoginResp := mysqlVerifyRequest(t, approverClient, http.MethodPost, server.URL+"/api/v1/auth/login", approverCSRF, "", map[string]string{
		"applicationId": mysqlVerifyAppID, "organizationSlug": "mysql-verify",
		"username": "mysql-approver", "password": mysqlVerifyPassword,
	})
	approverLoginBody, _ := io.ReadAll(approverLoginResp.Body)
	_ = approverLoginResp.Body.Close()
	require.Equal(t, http.StatusOK, approverLoginResp.StatusCode, string(approverLoginBody))

	approveResp := mysqlVerifyRequest(t, approverClient, http.MethodPost,
		server.URL+"/api/v1/pay-recon-items/"+mysqlVerifyItemID+":approve?organizationId="+mysqlVerifyOrgID,
		approverCSRF, "01a0ea76-0c00-7000-8000-00000000f014", map[string]any{})
	approveBody, _ := io.ReadAll(approveResp.Body)
	_ = approveResp.Body.Close()
	require.Equal(t, http.StatusOK, approveResp.StatusCode, string(approveBody))

	var resolutionState, approvedBy string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT resolution_state, approved_by FROM pay_recon_items WHERE id=?`, mysqlVerifyItemID).
		Scan(&resolutionState, &approvedBy))
	require.Equal(t, "approved", resolutionState)
	require.Equal(t, mysqlVerifyUser2ID, approvedBy)
	var approvalRecords, approvalOutbox int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM records WHERE organization_id=? AND action='payment.recon.item.approved' AND resource_id=?`,
		mysqlVerifyOrgID, mysqlVerifyItemID).Scan(&approvalRecords))
	require.Equal(t, 1, approvalRecords)
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM outbox WHERE organization_id=? AND event_type='payment.recon.item.approved' AND aggregate_id=?`,
		mysqlVerifyOrgID, mysqlVerifyItemID).Scan(&approvalOutbox))
	require.Equal(t, 1, approvalOutbox)

	// An all-scope administrator may target the independent second tenant, but
	// the first tenant's batch ID must not make its items visible under that
	// target. MySQL has no RLS, so the explicit organization predicate is the
	// boundary under test. A nonexistent target is a separate audit-FK case and
	// must not be substituted for a real cross-tenant data isolation fixture.
	forgedResp := mysqlVerifyRequest(t, client, http.MethodGet,
		server.URL+"/api/v1/pay-recon-batches/"+mysqlVerifyBatchID+"/items?organizationId="+mysqlVerifyOrg2ID,
		csrf, "", nil)
	forgedBody, _ := io.ReadAll(forgedResp.Body)
	_ = forgedResp.Body.Close()
	require.Equal(t, http.StatusOK, forgedResp.StatusCode, string(forgedBody))
	require.JSONEq(t, "[]", string(forgedBody),
		"a batch from another organization must produce an empty item list")
	require.NotContains(t, string(forgedBody), mysqlVerifyItemID)

	constraintsResp := mysqlVerifyRequest(t, client, http.MethodGet,
		server.URL+"/api/v1/organizations/"+mysqlVerifyOrgID+"/parent-move-constraints", csrf, "", nil)
	constraintsBody, _ := io.ReadAll(constraintsResp.Body)
	_ = constraintsResp.Body.Close()
	require.Equal(t, http.StatusOK, constraintsResp.StatusCode, string(constraintsBody))
	require.Contains(t, string(constraintsBody), `"organizationId":"`+mysqlVerifyOrgID+`"`)

	patchParentResp := mysqlVerifyRequest(t, client, http.MethodPatch,
		server.URL+"/api/v1/organizations/"+mysqlVerifyOrgID,
		csrf, "01a0ea76-0c00-7000-8000-00000000f01a",
		map[string]any{"displayName": "MySQL Verify Renamed"})
	patchParentBody, _ := io.ReadAll(patchParentResp.Body)
	_ = patchParentResp.Body.Close()
	require.Equal(t, http.StatusOK, patchParentResp.StatusCode, string(patchParentBody))
	var renamed string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT display_name FROM organizations WHERE id=?`, mysqlVerifyOrgID).Scan(&renamed))
	require.Equal(t, "MySQL Verify Renamed", renamed)

	// Restrict the first admin to its own tenant, then verify both explicit
	// cross-tenant targeting and path-ID confusion against a real second org.
	execMySQLVerifyFixture(t, ctx, db,
		`UPDATE platform_admin_scopes SET scope_type='targeted', target_tenants=JSON_ARRAY(?) WHERE platform_admin_id=?`,
		mysqlVerifyOrgID, mysqlVerifyAdminID)
	foreignListResp := mysqlVerifyRequest(t, client, http.MethodGet,
		server.URL+"/api/v1/payments?organizationId="+mysqlVerifyOrg2ID, csrf, "", nil)
	_, _ = io.Copy(io.Discard, foreignListResp.Body)
	_ = foreignListResp.Body.Close()
	require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, foreignListResp.StatusCode)

	foreignPaymentResp := mysqlVerifyRequest(t, client, http.MethodGet,
		server.URL+"/api/v1/payments/"+mysqlVerifyPayment2ID+"?organizationId="+mysqlVerifyOrgID, csrf, "", nil)
	_, _ = io.Copy(io.Discard, foreignPaymentResp.Body)
	_ = foreignPaymentResp.Body.Close()
	require.Equal(t, http.StatusNotFound, foreignPaymentResp.StatusCode)

	foreignItemsResp := mysqlVerifyRequest(t, client, http.MethodGet,
		server.URL+"/api/v1/pay-recon-batches/"+mysqlVerifyBatch2ID+"/items?organizationId="+mysqlVerifyOrgID, csrf, "", nil)
	foreignItemsBody, _ := io.ReadAll(foreignItemsResp.Body)
	_ = foreignItemsResp.Body.Close()
	require.Equal(t, http.StatusOK, foreignItemsResp.StatusCode)
	require.NotContains(t, string(foreignItemsBody), mysqlVerifyItem2ID,
		"the batch-items query must filter by trusted organization even when the batch ID belongs to another tenant")

	foreignResolveResp := mysqlVerifyRequest(t, client, http.MethodPost,
		server.URL+"/api/v1/pay-recon-items/"+mysqlVerifyItem2ID+":resolve?organizationId="+mysqlVerifyOrgID,
		csrf, "01a0ea76-0c00-7000-8000-00000000f019", map[string]any{"note": "must not cross tenants"})
	_, _ = io.Copy(io.Discard, foreignResolveResp.Body)
	_ = foreignResolveResp.Body.Close()
	require.Equal(t, http.StatusNotFound, foreignResolveResp.StatusCode)
	var otherState string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT resolution_state FROM pay_recon_items WHERE id=?`, mysqlVerifyItem2ID).Scan(&otherState))
	require.Equal(t, "pending", otherState)

	createOrgResp := mysqlVerifyRequest(t, client, http.MethodPost,
		server.URL+"/api/v1/organizations?organizationId="+mysqlVerifyOrgID,
		csrf, "01a0ea76-0c00-7000-8000-00000000f01b",
		map[string]any{
			"slug": "must-not-provision-" + mysqlVerifyOrgID, "displayName": "Must Not Provision",
			"status": "active", "parentId": mysqlVerifyOrgID,
		})
	createOrgBody, _ := io.ReadAll(createOrgResp.Body)
	_ = createOrgResp.Body.Close()
	require.Equal(t, http.StatusForbidden, createOrgResp.StatusCode, string(createOrgBody))
	var createdCount int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM organizations WHERE slug=?`, "must-not-provision-"+mysqlVerifyOrgID).Scan(&createdCount))
	require.Zero(t, createdCount)
}
