package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/cred"
)

// TestUsersAdminFlagCrossTenantHTTP_PG exercises the real platform-admin
// session, route Casbin, ScopeAuthorizer, target-enforcer field PEP and target
// repository. It is intentionally opt-in through the same isolated PG DSNs as
// the role HTTP fixtures.
func TestUsersAdminFlagCrossTenantHTTP_PG(t *testing.T) {
	db, appDSN := openRoleVerifyPG(t)
	t.Setenv("DB_DRIVER", "pgx")
	for _, key := range []string{"DB_DSN", "POSTGRES_DSN", "DATABASE_URL"} {
		t.Setenv(key, appDSN)
	}
	runUsersAdminFlagCrossTenantHTTP(t, db)
}

func TestUsersAdminFlagCrossTenantHTTP_MySQL(t *testing.T) {
	db, dsn := openRoleVerifyMySQL(t)
	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", dsn)
	runUsersAdminFlagCrossTenantHTTP(t, db)
}

func runUsersAdminFlagCrossTenantHTTP(t *testing.T, db roleVerifyDB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	pg := db.driver == "pg"
	expiresInOneHour := `NOW() + INTERVAL '1 hour'`
	emptyTenants := `'{}'`
	if !pg {
		expiresInOneHour = `DATE_ADD(NOW(6), INTERVAL 1 HOUR)`
		emptyTenants = `JSON_ARRAY()`
	}

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	sourceID := uuid.NewString()
	allowedOrgID := uuid.NewString()
	deniedOrgID := uuid.NewString()
	otherOrgID := uuid.NewString()
	appID := uuid.NewString()
	actor := v30HTTPUser{id: uuid.NewString(), username: "v35-cross-actor-" + suffix}
	allowed1 := v30HTTPUser{id: uuid.NewString(), username: "v35-cross-a1-" + suffix}
	allowed2 := v30HTTPUser{id: uuid.NewString(), username: "v35-cross-a2-" + suffix}
	deniedUser := v30HTTPUser{id: uuid.NewString(), username: "v35-cross-d1-" + suffix}
	jitTarget := v30HTTPUser{id: uuid.NewString(), username: "v35-cross-jit-" + suffix}
	deniedJITTarget := v30HTTPUser{id: uuid.NewString(), username: "v35-cross-jit-denied-" + suffix}
	platformAdminID := uuid.NewString()
	scopeID := uuid.NewString()
	jitRoleID := uuid.NewString()

	f := &v30HTTPFixture{
		t: t, ctx: ctx, db: db,
		orgID: sourceID, orgSlug: "v35-cross-source-" + suffix,
		otherID: allowedOrgID, appID: appID,
		modelID: uuid.NewString(), enforcerID: uuid.NewString(),
		users: map[string]v30HTTPUser{"actor": actor},
	}
	passwordHash, err := cred.NewArgon2idProvider().Hash(v30InitialPassword)
	require.NoError(t, err)

	for _, org := range []struct{ id, slug, name string }{
		{sourceID, f.orgSlug, "Cross Source"},
		{allowedOrgID, "v35-cross-allowed-" + suffix, "Cross Allowed"},
		{deniedOrgID, "v35-cross-denied-" + suffix, "Cross Denied"},
		{otherOrgID, "v35-cross-other-" + suffix, "Cross Other"},
	} {
		f.exec(`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')`, org.id, org.slug, org.name)
	}
	f.exec(`INSERT INTO applications (id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'cross-admin-app', 'Cross Admin App', 'identity', 'web', 'active', ?)`, appID, sourceID, "cross-client-"+suffix)

	newUser := func(orgID string, u v30HTTPUser) {
		f.exec(`INSERT INTO users (id, organization_id, username, user_type, status, is_admin, is_verified)
			VALUES (?, ?, ?, 'human', 'active', false, true)`, u.id, orgID, u.username)
		f.exec(`INSERT INTO user_credentials (user_id, password_hash, password_algo, password_updated_at, need_update_password)
			VALUES (?, ?, 'argon2id', NOW(), false)`, u.id, passwordHash)
		f.exec(`INSERT INTO user_profiles (user_id, email, email_verified) VALUES (?, ?, true)`, u.id, u.username+"@example.test")
	}
	newUser(sourceID, actor)
	for _, u := range []v30HTTPUser{allowed1, allowed2, deniedUser, jitTarget, deniedJITTarget} {
		orgID := allowedOrgID
		if u.id == deniedUser.id || u.id == jitTarget.id || u.id == deniedJITTarget.id {
			orgID = deniedOrgID
		}
		newUser(orgID, u)
	}
	f.exec(`INSERT INTO platform_admins (id, user_id, created_by, is_active) VALUES (?, ?, ?, true)`, platformAdminID, actor.id, actor.id)
	f.exec(`INSERT INTO platform_admin_scopes
		(id, platform_admin_id, scope_type, target_tenants, expires_at, is_bootstrap)
		VALUES (?, ?, 'all', `+emptyTenants+`, `+expiresInOneHour+`, true)`, scopeID, platformAdminID)

	type enforcerFixture struct {
		orgID, slug, modelID, enforcerID string
	}
	source := enforcerFixture{sourceID, f.orgSlug, f.modelID, f.enforcerID}
	allowed := enforcerFixture{allowedOrgID, "v35-cross-allowed-" + suffix, uuid.NewString(), uuid.NewString()}
	denied := enforcerFixture{deniedOrgID, "v35-cross-denied-" + suffix, uuid.NewString(), uuid.NewString()}
	for _, e := range []enforcerFixture{source, allowed, denied} {
		f.exec(`INSERT INTO models (id, organization_id, name, display_name, model_text)
			VALUES (?, ?, 'cross-admin-model', 'Cross Admin Model', ?)`, e.modelID, e.orgID, v35AdminFlagModel)
		f.exec(`INSERT INTO enforcers (id, organization_id, name, display_name, model_id, is_enabled)
			VALUES (?, ?, 'cross-admin-enforcer', 'Cross Admin Enforcer', ?, true)`, e.enforcerID, e.orgID, e.modelID)
	}
	policy := func(e enforcerFixture, subject, object, action string) {
		f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
			VALUES (?, ?, 'p', ?, ?, ?, ?)`, uuid.NewString(), e.enforcerID, subject, e.slug, object, action)
	}
	// Route-level source grant is intentionally broad enough for users:write;
	// the target enforcer separately controls the sensitive isAdmin field.
	policy(source, actor.username, "users", "*")
	policy(allowed, actor.username, "users", "admin")
	policy(denied, actor.username, "users", "write")

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("preserving failed cross-tenant admin fixture source=%s allowed=%s denied=%s", sourceID, allowedOrgID, deniedOrgID)
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		_ = db.Exec(cleanupCtx, `DELETE FROM records WHERE organization_id IN (?, ?, ?, ?)`, sourceID, allowedOrgID, deniedOrgID, otherOrgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM authorization_audit_records WHERE source_tenant = ? OR target_tenant IN (?, ?, ?)`, sourceID, allowedOrgID, deniedOrgID, otherOrgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM casbin_rules WHERE enforcer_id IN (?, ?, ?)`, source.enforcerID, allowed.enforcerID, denied.enforcerID)
		_ = db.Exec(cleanupCtx, `DELETE FROM enforcers WHERE id IN (?, ?, ?)`, source.enforcerID, allowed.enforcerID, denied.enforcerID)
		_ = db.Exec(cleanupCtx, `DELETE FROM models WHERE id IN (?, ?, ?)`, source.modelID, allowed.modelID, denied.modelID)
		_ = db.Exec(cleanupCtx, `DELETE FROM access_lifecycle WHERE organization_id = ?`, sourceID)
		_ = db.Exec(cleanupCtx, `DELETE FROM roles WHERE id = ?`, jitRoleID)
		_ = db.Exec(cleanupCtx, `DELETE FROM platform_admin_scopes WHERE id = ?`, scopeID)
		_ = db.Exec(cleanupCtx, `DELETE FROM platform_admins WHERE id = ?`, platformAdminID)
		for _, id := range []string{actor.id, allowed1.id, allowed2.id, deniedUser.id, jitTarget.id, deniedJITTarget.id} {
			_ = db.Exec(cleanupCtx, `DELETE FROM access_tokens WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM refresh_tokens WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM sessions WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM user_credentials WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM user_profiles WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM users WHERE id = ?`, id)
		}
		_ = db.Exec(cleanupCtx, `DELETE FROM applications WHERE id = ?`, appID)
		_ = db.Exec(cleanupCtx, `DELETE FROM organizations WHERE id IN (?, ?, ?, ?)`, sourceID, allowedOrgID, deniedOrgID, otherOrgID)
	})

	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	t.Setenv("BOOTSTRAP_INTEGRITY_STRICT", "false")
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("RATE_LIMIT_REDIS_ADDR", "")
	t.Setenv("RATE_LIMIT_AUTH_RATE", "10000")
	t.Setenv("RATE_LIMIT_AUTH_BURST", "10000")
	t.Setenv("RATE_LIMIT_GLOBAL_RATE", "10000")
	t.Setenv("RATE_LIMIT_GLOBAL_BURST", "10000")
	t.Setenv("RATE_LIMIT_PER_IP_REQUESTS", "10000")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()
	f.baseURL = server.URL
	client := f.login(actor.username, v30InitialPassword)

	patch := func(orgID string, target v30HTTPUser) (int, []byte) {
		return client.patch("/api/v1/users/"+target.id+"?organizationId="+orgID, map[string]any{
			"isAdmin": true, "revision": 1,
		})
	}
	assertAdmin := func(orgID, userID string, want bool) {
		t.Helper()
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND id = ? AND is_admin = ?`, orgID, userID, want), "target admin flag")
	}
	setScope := func(scopeType string, targetIDs ...string) {
		t.Helper()
		if scopeType == "all" {
			f.exec(`UPDATE platform_admin_scopes SET scope_type='all', target_tenants=`+emptyTenants+`, is_bootstrap=true, approved_by=NULL, approved_at=NULL WHERE id=?`, scopeID)
			return
		}
		require.NotEmpty(t, targetIDs)
		if pg {
			f.exec(`UPDATE platform_admin_scopes SET scope_type='targeted', target_tenants=ARRAY[?::uuid], is_bootstrap=?, approved_by=NULL, approved_at=NULL WHERE id=?`, targetIDs[0], len(targetIDs) == 1, scopeID)
		} else {
			f.exec(`UPDATE platform_admin_scopes SET scope_type='targeted', target_tenants=JSON_ARRAY(?), is_bootstrap=?, approved_by=NULL, approved_at=NULL WHERE id=?`, targetIDs[0], len(targetIDs) == 1, scopeID)
		}
	}

	t.Run("all scope reaches target users admin PEP", func(t *testing.T) {
		setScope("all")
		status, body := patch(allowedOrgID, allowed1)
		require.Equal(t, http.StatusOK, status, string(body))
		assertAdmin(allowedOrgID, allowed1.id, true)
	})

	t.Run("target enforcer without users admin is forbidden before write", func(t *testing.T) {
		setScope("all")
		status, body := patch(deniedOrgID, deniedUser)
		require.Equal(t, http.StatusForbidden, status, string(body))
		require.Contains(t, string(body), "users:admin")
		assertAdmin(deniedOrgID, deniedUser.id, false)
		require.Eventually(t, func() bool {
			return f.count(`SELECT COUNT(*) FROM records
				WHERE organization_id = ? AND actor_id = ? AND action = ? AND resource_type = ? AND resource_id = ?`,
				sourceID, actor.id, "authz.users_admin_denied", "users", deniedUser.id) >= 1
		}, 5*time.Second, 50*time.Millisecond, "cross-tenant target PEP denial must be attributed to the trusted source tenant and actor")
	})

	t.Run("targeted covering scope allows grant", func(t *testing.T) {
		setScope("targeted", allowedOrgID)
		status, body := patch(allowedOrgID, allowed2)
		require.Equal(t, http.StatusOK, status, string(body))
		assertAdmin(allowedOrgID, allowed2.id, true)
	})

	t.Run("targeted other tenant is denied by scope before write", func(t *testing.T) {
		setScope("targeted", otherOrgID)
		status, body := patch(allowedOrgID, allowed1)
		require.Equal(t, http.StatusForbidden, status, string(body))
		assertAdmin(allowedOrgID, allowed1.id, true)
	})

	t.Run("none scope is denied before target PEP", func(t *testing.T) {
		setScope("targeted", otherOrgID)
		f.exec(`UPDATE platform_admin_scopes SET is_bootstrap=false WHERE id=?`, scopeID)
		status, body := patch(allowedOrgID, allowed1)
		require.Equal(t, http.StatusForbidden, status, string(body))
		assertAdmin(allowedOrgID, allowed1.id, true)
	})

	t.Run("privileged lifecycle JIT grant is exact and time bound", func(t *testing.T) {
		setScope("all")
		lifecycleID := uuid.NewString()
		wrongLifecycleID := uuid.NewString()
		expiredJITLifecycleID := uuid.NewString()
		missingLifecycleID := uuid.NewString()
		sessionIDColumn := "id"
		if pg {
			sessionIDColumn = "id::text"
		}
		sessionID, err := db.scanText(ctx, db.normalize(`SELECT `+sessionIDColumn+` FROM sessions WHERE user_id = ? AND revoked_at IS NULL ORDER BY created_at DESC LIMIT 1`), actor.id)
		require.NoError(t, err)
		f.exec(`UPDATE sessions SET is_privileged = ?, lifecycle_id = ? WHERE id = ?`, trueValue(db.driver), lifecycleID, sessionID)

		// PrivilegedAuditMiddleware rechecks the lifecycle row before the
		// handler. All three existing lifecycles below are active and inside
		// their own windows, so the wrong-lifecycle and expired-JIT assertions
		// genuinely exercise the target enforcer's JIT matching rather than
		// being rejected earlier by the session audit guard.
		f.exec(`INSERT INTO roles (id, organization_id, name, display_name, is_enabled)
			VALUES (?, ?, 'v35-jit-role', 'V35 JIT Role', true)`, jitRoleID, sourceID)
		insertLifecycle := func(id string, startsAt, expiresAt time.Time) {
			f.exec(`INSERT INTO access_lifecycle
				(id, organization_id, user_id, role_id, enforcer_id, resource, action, policy_id, starts_at, expires_at, status)
				VALUES (?, ?, ?, ?, ?, 'users', 'admin', ?, ?, ?, 'active')`,
				id, sourceID, actor.id, jitRoleID, denied.enforcerID, uuid.NewString(), startsAt, expiresAt)
		}
		now := time.Now().UTC()
		insertLifecycle(lifecycleID, now.Add(-time.Minute), now.Add(time.Hour))
		insertLifecycle(wrongLifecycleID, now.Add(-time.Minute), now.Add(time.Hour))
		insertLifecycle(expiredJITLifecycleID, now.Add(-time.Hour), now.Add(time.Hour))

		insertJIT := func(policyID, subjectLifecycle string, startsAt, expiresAt time.Time) {
			metadata := `{"source":"iga_jit","lifecycleId":"` + subjectLifecycle + `","startsAt":"` + startsAt.UTC().Format(time.RFC3339Nano) + `"}`
			f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3, v4, v5)
				VALUES (?, ?, 'p', ?, ?, 'users', 'admin', ?, ?)`,
				policyID, denied.enforcerID, actor.username, denied.slug,
				expiresAt.UTC().Format(time.RFC3339Nano), metadata)
		}
		insertJIT(uuid.NewString(), lifecycleID, now.Add(-time.Minute), now.Add(time.Hour))

		// denied.enforcerID has only the permanent users/write policy, so a
		// successful PATCH here can only be authorized by the JIT fallback.
		status, body := patch(deniedOrgID, jitTarget)
		require.Equal(t, http.StatusOK, status, string(body))
		assertAdmin(deniedOrgID, jitTarget.id, true)

		// The live JIT row is bound to lifecycleID. Changing only the session
		// lifecycle must not let that row authorize the same sensitive grant.
		f.exec(`UPDATE sessions SET lifecycle_id = ? WHERE id = ?`, wrongLifecycleID, sessionID)
		status, body = patch(deniedOrgID, deniedJITTarget)
		require.Equal(t, http.StatusForbidden, status, string(body))
		assertAdmin(deniedOrgID, deniedJITTarget.id, false)

		// The session lifecycle itself remains valid, but the matching JIT
		// policy's own window has expired and must not authorize the grant.
		insertJIT(uuid.NewString(), expiredJITLifecycleID, now.Add(-time.Hour), now.Add(-time.Minute))
		f.exec(`UPDATE sessions SET lifecycle_id = ? WHERE id = ?`, expiredJITLifecycleID, sessionID)
		status, body = patch(deniedOrgID, deniedJITTarget)
		require.Equal(t, http.StatusForbidden, status, string(body))
		assertAdmin(deniedOrgID, deniedJITTarget.id, false)

		// A privileged session whose lifecycle row disappeared is rejected as
		// an inactive grant before any write, on both dialects.
		f.exec(`UPDATE sessions SET lifecycle_id = ? WHERE id = ?`, missingLifecycleID, sessionID)
		status, body = patch(deniedOrgID, deniedJITTarget)
		require.Equal(t, http.StatusForbidden, status, string(body))
		assertAdmin(deniedOrgID, deniedJITTarget.id, false)

		// Revoking elevation in the database must take effect on the next
		// request even though login warmed the session cache.
		f.exec(`UPDATE sessions SET is_privileged = false WHERE id = ?`, sessionID)
		status, body = patch(deniedOrgID, deniedJITTarget)
		require.Equal(t, http.StatusForbidden, status, string(body))
		assertAdmin(deniedOrgID, deniedJITTarget.id, false)
	})
}
