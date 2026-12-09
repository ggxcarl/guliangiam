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
	mysqlVerifyOrgID       = "01a0ea76-0c00-7000-8000-00000000f001"
	mysqlVerifyAppID       = "01a0ea76-0c00-7000-8000-00000000f002"
	mysqlVerifyUserID      = "01a0ea76-0c00-7000-8000-00000000f003"
	mysqlVerifyAdminID     = "01a0ea76-0c00-7000-8000-00000000f004"
	mysqlVerifyScopeID     = "01a0ea76-0c00-7000-8000-00000000f005"
	mysqlVerifyModelID     = "01a0ea76-0c00-7000-8000-00000000f006"
	mysqlVerifyEnforcerID  = "01a0ea76-0c00-7000-8000-00000000f007"
	mysqlVerifyRuleID      = "01a0ea76-0c00-7000-8000-00000000f008"
	mysqlVerifyChannelID   = "01a0ea76-0c00-7000-8000-00000000f009"
	mysqlVerifyIdempotency = "01a0ea76-0c00-7000-8000-00000000f00a"
	mysqlVerifyPassword    = "MySQL-Verify-2026!"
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
		{`DELETE FROM pay_channel_configs WHERE id = ? OR organization_id = ?`, []any{mysqlVerifyChannelID, mysqlVerifyOrgID}},
		{`DELETE FROM casbin_rules WHERE enforcer_id = ?`, []any{mysqlVerifyEnforcerID}},
		{`DELETE FROM enforcers WHERE id = ?`, []any{mysqlVerifyEnforcerID}},
		{`DELETE FROM models WHERE id = ?`, []any{mysqlVerifyModelID}},
		{`DELETE FROM platform_admin_scopes WHERE platform_admin_id = ?`, []any{mysqlVerifyAdminID}},
		{`DELETE FROM platform_admins WHERE id = ?`, []any{mysqlVerifyAdminID}},
		{`DELETE FROM sessions WHERE user_id = ?`, []any{mysqlVerifyUserID}},
		{`DELETE FROM user_credentials WHERE user_id = ?`, []any{mysqlVerifyUserID}},
		{`DELETE FROM user_profiles WHERE user_id = ?`, []any{mysqlVerifyUserID}},
		{`DELETE FROM records WHERE organization_id = ?`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM outbox WHERE organization_id = ?`, []any{mysqlVerifyOrgID}},
		{`DELETE FROM users WHERE id = ?`, []any{mysqlVerifyUserID}},
		{`DELETE FROM applications WHERE id = ?`, []any{mysqlVerifyAppID}},
		{`DELETE FROM organizations WHERE id = ?`, []any{mysqlVerifyOrgID}},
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
}
