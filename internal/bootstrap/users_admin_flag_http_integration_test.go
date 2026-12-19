package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/guliangiam/guliangiam/internal/infra/cred"
	httpmiddleware "github.com/guliangiam/guliangiam/internal/platform/middleware"
)

// TestUsersAdminFlagHTTP_PG and _MySQL exercise the real route middleware,
// Casbin exact-grant PEP, session identity, transactional last-admin guard and
// PostgreSQL/MySQL repositories. They use a fresh organization/enforcer and
// clean every fixture they create.
func TestUsersAdminFlagHTTP_PG(t *testing.T) {
	db, appDSN := openRoleVerifyPG(t)
	t.Setenv("DB_DRIVER", "pgx")
	for _, key := range []string{"DB_DSN", "POSTGRES_DSN", "DATABASE_URL"} {
		t.Setenv(key, appDSN)
	}
	runUsersAdminFlagHTTP(t, db)
}

func TestUsersAdminFlagHTTP_MySQL(t *testing.T) {
	db, dsn := openRoleVerifyMySQL(t)
	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", dsn)
	runUsersAdminFlagHTTP(t, db)
}

func runUsersAdminFlagHTTP(t *testing.T, db roleVerifyDB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	f := &v30HTTPFixture{
		t: t, ctx: ctx, db: db,
		orgID: uuid.NewString(), orgSlug: "v35-admin-" + suffix,
		appID: uuid.NewString(), modelID: uuid.NewString(), enforcerID: uuid.NewString(),
		users: make(map[string]v30HTTPUser),
	}
	passwordHash, err := cred.NewArgon2idProvider().Hash(v30InitialPassword)
	require.NoError(t, err)
	f.exec(`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'V35 Admin Flag', 'active')`, f.orgID, f.orgSlug)
	f.exec(`INSERT INTO applications (id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'v35-admin-app', 'V35 Admin App', 'identity', 'web', 'active', ?)`, f.appID, f.orgID, "v35-client-"+suffix)

	newUser := func(key string, isAdmin bool) v30HTTPUser {
		u := v30HTTPUser{id: uuid.NewString(), username: "v35-" + key + "-" + suffix, email: "v35-" + key + "-" + suffix + "@example.test"}
		f.users[key] = u
		f.exec(`INSERT INTO users (id, organization_id, username, user_type, status, is_admin, is_verified)
			VALUES (?, ?, ?, 'human', 'active', ?, true)`, u.id, f.orgID, u.username, isAdmin)
		f.exec(`INSERT INTO user_credentials (user_id, password_hash, password_algo, password_updated_at, need_update_password)
			VALUES (?, ?, 'argon2id', NOW(), false)`, u.id, passwordHash)
		f.exec(`INSERT INTO user_profiles (user_id, email, email_verified) VALUES (?, ?, true)`, u.id, u.email)
		return u
	}
	newUser("last-admin", true)
	newUser("second-admin", true)
	newUser("race-admin-a", true)
	newUser("race-admin-b", true)
	newUser("self-admin", true)
	newUser("delegated-admin", true)
	newUser("operator", false)
	newUser("write-only", false)
	newUser("wildcard-write", false)
	newUser("target", false)
	newUser("cache-target", false)

	writeRole := "v35-users-write-" + suffix
	adminRole := "v35-users-admin-" + suffix
	wildcardRole := "v35-users-wildcard-" + suffix
	f.exec(`INSERT INTO models (id, organization_id, name, display_name, model_text)
		VALUES (?, ?, 'v35-admin-model', 'V35 Admin Model', ?)`, f.modelID, f.orgID, v35AdminFlagModel)
	f.exec(`INSERT INTO enforcers (id, organization_id, name, display_name, model_id, is_enabled)
		VALUES (?, ?, 'v35-admin-enforcer', 'V35 Admin Enforcer', ?, true)`, f.enforcerID, f.orgID, f.modelID)
	policy := func(subject, object, action string) {
		f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
			VALUES (?, ?, 'p', ?, ?, ?, ?)`, uuid.NewString(), f.enforcerID, subject, f.orgSlug, object, action)
	}
	group := func(username, role string) {
		f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
			VALUES (?, ?, 'g', ?, ?, ?, '')`, uuid.NewString(), f.enforcerID, username, role, f.orgSlug)
	}
	policy(writeRole, "users", "write")
	policy(adminRole, "users", "admin")
	policy(wildcardRole, "users", "*")
	for _, key := range []string{"write-only", "wildcard-write", "delegated-admin", "self-admin", "operator"} {
		group(f.users[key].username, writeRole)
	}
	group(f.users["operator"].username, adminRole)
	group(f.users["wildcard-write"].username, wildcardRole)

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("preserving failed V35 admin fixture org=%s", f.orgID)
			return
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ids := make([]string, 0, len(f.users))
		for _, u := range f.users {
			ids = append(ids, u.id)
		}
		_ = db.Exec(cleanupCtx, `DELETE FROM idempotency_keys WHERE organization_id = ?`, f.orgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM outbox WHERE organization_id = ?`, f.orgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM records WHERE organization_id = ?`, f.orgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM authorization_audit_records WHERE source_tenant = ? OR target_tenant = ?`, f.orgID, f.orgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM casbin_rules WHERE enforcer_id = ?`, f.enforcerID)
		_ = db.Exec(cleanupCtx, `DELETE FROM enforcers WHERE id = ?`, f.enforcerID)
		_ = db.Exec(cleanupCtx, `DELETE FROM models WHERE id = ?`, f.modelID)
		for _, id := range ids {
			_ = db.Exec(cleanupCtx, `DELETE FROM access_tokens WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM refresh_tokens WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM sessions WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM user_credentials WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM user_profiles WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM users WHERE id = ?`, id)
		}
		_ = db.Exec(cleanupCtx, `DELETE FROM applications WHERE id = ?`, f.appID)
		_ = db.Exec(cleanupCtx, `DELETE FROM organizations WHERE id = ?`, f.orgID)
	})

	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	t.Setenv("BOOTSTRAP_INTEGRITY_STRICT", "false")
	permissionRedisAddr := strings.TrimSpace(os.Getenv("PERMISSION_REDIS_TEST_ADDR"))
	if permissionRedisAddr != "" {
		t.Setenv("SESSION_CACHE_DRIVER", "redis")
		t.Setenv("REDIS_ADDR", permissionRedisAddr)
		t.Setenv("REDIS_PASSWORD", "")
		t.Setenv("REDIS_DB", "15")
	} else {
		t.Setenv("REDIS_ADDR", "")
	}
	t.Setenv("RATE_LIMIT_REDIS_ADDR", "")
	t.Setenv("RATE_LIMIT_AUTH_RATE", "10000")
	t.Setenv("RATE_LIMIT_AUTH_BURST", "10000")
	t.Setenv("RATE_LIMIT_GLOBAL_RATE", "10000")
	t.Setenv("RATE_LIMIT_GLOBAL_BURST", "10000")
	t.Setenv("RATE_LIMIT_PER_IP_REQUESTS", "10000")
	// Env-driven limits are read during package initialization. Raise the
	// process-local buckets for this scenario and restore them afterwards,
	// matching the V30 HTTP fixture's treatment of repeated real logins.
	limitConfigs := []*httpmiddleware.RateLimiterConfig{
		&httpmiddleware.AuthRateLimit,
		&httpmiddleware.PasswordResetRateLimit,
		&httpmiddleware.DefaultAPIRateLimit,
	}
	savedRates := make([]rate.Limit, len(limitConfigs))
	savedBursts := make([]int, len(limitConfigs))
	for i, config := range limitConfigs {
		savedRates[i], savedBursts[i] = config.Rate, config.Burst
		config.Rate, config.Burst = 10000, 10000
	}
	t.Cleanup(func() {
		for i, config := range limitConfigs {
			config.Rate, config.Burst = savedRates[i], savedBursts[i]
		}
	})
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()
	f.baseURL = server.URL

	login := func(key string) *v30HTTPClient { return f.login(f.users[key].username, v30InitialPassword) }
	patchAdmin := func(client *v30HTTPClient, target v30HTTPUser, value bool, revision int64) (int, []byte) {
		return client.patch("/api/v1/users/"+target.id+"?organizationId="+f.orgID, map[string]any{
			"isAdmin": value, "revision": revision,
		})
	}
	adminCount := func() int {
		return f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND is_admin = true AND deleted_at IS NULL`, f.orgID)
	}
	revision := func(key string) int64 {
		value, err := db.scanInt(ctx, db.normalize(`SELECT revision FROM users WHERE id = ?`), f.users[key].id)
		require.NoError(t, err)
		return int64(value)
	}

	t.Run("ordinary users write cannot create an administrator", func(t *testing.T) {
		before := adminCount()
		client := login("write-only")
		status, body := client.post("/api/v1/users", map[string]any{
			"organizationId": f.orgID, "username": "v35-created-admin-" + suffix,
			"userType": "human", "status": "active", "isAdmin": true,
			"profile": map[string]any{"displayName": "Forbidden Admin"},
		})
		require.Equal(t, http.StatusForbidden, status, string(body))
		require.Equal(t, before, adminCount())
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, f.orgID, "v35-created-admin-"+suffix))
		require.Eventually(t, func() bool {
			return f.count(`SELECT COUNT(*) FROM records WHERE organization_id = ? AND actor_id = ? AND action = ? AND resource_type = ?`,
				f.orgID, f.users["write-only"].id, "authz.users_admin_denied", "users") == 1
		}, 5*time.Second, 50*time.Millisecond, "field-level denial audit must be persisted with the trusted actor")
	})

	t.Run("wildcard users write cannot grant admin", func(t *testing.T) {
		client := login("wildcard-write")
		status, body := patchAdmin(client, f.users["target"], true, 1)
		require.Equal(t, http.StatusForbidden, status, string(body))
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM users WHERE id = ? AND is_admin = ?`, f.users["target"].id, trueValue(db.driver)))
	})

	t.Run("explicit users admin delegation can grant and revoke", func(t *testing.T) {
		client := login("operator")
		status, body := patchAdmin(client, f.users["target"], true, 1)
		require.Equal(t, http.StatusOK, status, string(body))
		status, body = patchAdmin(client, f.users["target"], false, 2)
		require.Equal(t, http.StatusOK, status, string(body))
	})

	t.Run("ordinary profile patch remains compatible without admin grant", func(t *testing.T) {
		client := login("write-only")
		status, body := client.patch("/api/v1/users/"+f.users["target"].id+"?organizationId="+f.orgID, map[string]any{
			"tag": "ordinary-write", "revision": 3,
		})
		require.Equal(t, http.StatusOK, status, string(body))
	})

	t.Run("self demotion is forbidden even with users admin", func(t *testing.T) {
		client := login("self-admin")
		status, body := patchAdmin(client, f.users["self-admin"], false, 1)
		require.Equal(t, http.StatusForbidden, status, string(body))
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM users WHERE id = ? AND is_admin = ?`, f.users["self-admin"].id, trueValue(db.driver)))
	})

	t.Run("last active administrator cannot be demoted or disabled", func(t *testing.T) {
		// Keep exactly one active is_admin row. The operator has users:admin
		// through Casbin but is not itself the legacy is_admin principal.
		f.exec(`UPDATE users SET is_admin = false WHERE organization_id = ? AND id <> ?`, f.orgID, f.users["last-admin"].id)
		client := login("operator")
		status, body := patchAdmin(client, f.users["last-admin"], false, 1)
		require.Equal(t, http.StatusConflict, status, string(body))

		// A disabled admin row does not protect the active last administrator.
		f.exec(`UPDATE users SET is_admin = true, status = 'disabled' WHERE id = ?`, f.users["second-admin"].id)
		status, body = client.patch("/api/v1/users/"+f.users["last-admin"].id+"?organizationId="+f.orgID, map[string]any{
			"status": "disabled", "revision": 1,
		})
		require.Equal(t, http.StatusConflict, status, string(body))
	})

	t.Run("concurrent demotions cannot remove the last two administrators", func(t *testing.T) {
		// Leave exactly the two race targets active. Both requests carry the
		// current revision and an independent operator session. The per-tenant
		// admin lock must serialize count+write: one commits, the other observes
		// the remaining active administrator count of one and is rejected.
		f.exec(`UPDATE users SET is_admin = false WHERE organization_id = ? AND id NOT IN (?, ?)`,
			f.orgID, f.users["race-admin-a"].id, f.users["race-admin-b"].id)
		f.exec(`UPDATE users SET is_admin = true WHERE id IN (?, ?)`,
			f.users["race-admin-a"].id, f.users["race-admin-b"].id)
		type result struct {
			status int
			body   []byte
		}
		clientA, clientB := login("operator"), login("operator")
		revisionA, revisionB := revision("race-admin-a"), revision("race-admin-b")
		start := make(chan struct{})
		results := make(chan result, 2)
		var wg sync.WaitGroup
		for _, tc := range []struct {
			key      string
			client   *v30HTTPClient
			revision int64
		}{
			{key: "race-admin-a", client: clientA, revision: revisionA},
			{key: "race-admin-b", client: clientB, revision: revisionB},
		} {
			tc := tc
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				status, body := patchAdmin(tc.client, f.users[tc.key], false, tc.revision)
				results <- result{status: status, body: body}
			}()
		}
		close(start)
		wg.Wait()
		close(results)
		successes, conflicts := 0, 0
		for result := range results {
			switch result.status {
			case http.StatusOK:
				successes++
			case http.StatusConflict:
				conflicts++
				require.Contains(t, string(result.body), "last_active_admin")
			default:
				t.Fatalf("unexpected concurrent demotion status=%d body=%s", result.status, result.body)
			}
		}
		require.Equal(t, 1, successes)
		require.Equal(t, 1, conflicts)
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND is_admin = true AND deleted_at IS NULL`, f.orgID))
	})

	t.Run("permission cache observes admin flag grant and removal immediately", func(t *testing.T) {
		// The cached user starts non-admin. Granting is_admin switches the
		// permission resolver to the full admin set; revoking must restore the
		// role-derived set without waiting for the five-minute TTL.
		cached := login("cache-target")
		status, body := cached.get("/api/v1/auth/permissions")
		require.Equal(t, http.StatusOK, status, string(body))
		require.NotContains(t, decodeActions(body), "users:admin")

		operator := login("operator")
		status, body = patchAdmin(operator, f.users["cache-target"], true, revision("cache-target"))
		require.Equal(t, http.StatusOK, status, string(body))
		status, body = cached.get("/api/v1/auth/permissions")
		require.Equal(t, http.StatusOK, status, string(body))
		require.Contains(t, decodeActions(body), "users:admin")

		status, body = patchAdmin(operator, f.users["cache-target"], false, revision("cache-target"))
		require.Equal(t, http.StatusOK, status, string(body))
		status, body = cached.get("/api/v1/auth/permissions")
		require.Equal(t, http.StatusOK, status, string(body))
		require.NotContains(t, decodeActions(body), "users:admin")
	})

	if permissionRedisAddr != "" {
		t.Run("independent runtime observes permission invalidation over Redis", func(t *testing.T) {
			runtimeB, err := NewRuntimeFromEnv(ctx)
			require.NoError(t, err)
			t.Cleanup(runtimeB.Close)
			serverB := httptest.NewServer(NewChiRouter(runtimeB))
			defer serverB.Close()

			// The target logs in through B and warms B's local projection. The
			// operator writes through A, so only Redis can connect B to the write.
			cachedB := f.newClient()
			cachedB.baseURL = serverB.URL
			status, body := cachedB.post("/api/v1/auth/login", map[string]any{
				"organizationSlug": f.orgSlug,
				"applicationId":    f.appID,
				"username":         f.users["cache-target"].username,
				"password":         v30InitialPassword,
			})
			require.Equal(t, http.StatusOK, status, string(body))
			status, body = cachedB.get("/api/v1/auth/permissions")
			require.Equal(t, http.StatusOK, status, string(body))
			require.NotContains(t, decodeActions(body), "users:admin")

			operator := login("operator")
			status, body = patchAdmin(operator, f.users["cache-target"], true, revision("cache-target"))
			require.Equal(t, http.StatusOK, status, string(body))
			require.Eventually(t, func() bool {
				status, body = cachedB.get("/api/v1/auth/permissions")
				return status == http.StatusOK && slices.Contains(decodeActions(body), "users:admin")
			}, 5*time.Second, 50*time.Millisecond, "runtime B must observe the grant without a restart or TTL wait")

			status, body = patchAdmin(operator, f.users["cache-target"], false, revision("cache-target"))
			require.Equal(t, http.StatusOK, status, string(body))
			require.Eventually(t, func() bool {
				status, body = cachedB.get("/api/v1/auth/permissions")
				return status == http.StatusOK && !slices.Contains(decodeActions(body), "users:admin")
			}, 5*time.Second, 50*time.Millisecond, "runtime B must drop the revoked permission without a restart or TTL wait")
		})
	}
}

const v35AdminFlagModel = `[request_definition]
r = sub, dom, obj, act

[policy_definition]
p = sub, dom, obj, act

[role_definition]
g = _, _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = (r.sub == p.sub || g(r.sub, p.sub, r.dom)) && r.dom == p.dom && (p.obj == "*" || r.obj == p.obj) && (p.act == "*" || r.act == p.act)`

func decodeActions(body []byte) []string {
	var payload struct {
		Actions []string `json:"actions"`
		Data    struct {
			Actions []string `json:"actions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	if len(payload.Actions) > 0 {
		return payload.Actions
	}
	return payload.Data.Actions
}
