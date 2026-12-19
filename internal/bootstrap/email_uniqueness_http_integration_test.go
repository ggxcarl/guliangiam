package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/cred"
)

func TestEmailUniquenessHTTP_PG(t *testing.T) {
	db, appDSN := openRoleVerifyPG(t)
	t.Setenv("DB_DRIVER", "pgx")
	for _, key := range []string{"DB_DSN", "POSTGRES_DSN", "DATABASE_URL"} {
		t.Setenv(key, appDSN)
	}
	runEmailUniquenessHTTP(t, db)
}

func TestEmailUniquenessHTTP_MySQL(t *testing.T) {
	db, dsn := openRoleVerifyMySQL(t)
	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", dsn)
	runEmailUniquenessHTTP(t, db)
}

func runEmailUniquenessHTTP(t *testing.T, db roleVerifyDB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	f := &v30HTTPFixture{
		t: t, ctx: ctx, db: db,
		orgID: uuid.NewString(), orgSlug: "v35-email-" + suffix,
		otherID: uuid.NewString(), appID: uuid.NewString(), modelID: uuid.NewString(), enforcerID: uuid.NewString(),
		users: make(map[string]v30HTTPUser),
	}
	passwordHash, err := cred.NewArgon2idProvider().Hash(v30InitialPassword)
	require.NoError(t, err)
	f.exec(`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Email HTTP', 'active')`, f.orgID, f.orgSlug)
	f.exec(`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Email HTTP Other', 'active')`, f.otherID, "v35-email-other-"+suffix)
	f.exec(`INSERT INTO applications (id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'email-app', 'Email App', 'identity', 'web', 'active', ?)`, f.appID, f.orgID, "email-client-"+suffix)
	admin := v30HTTPUser{id: uuid.NewString(), username: "v35-email-admin-" + suffix}
	f.users["admin"] = admin
	f.exec(`INSERT INTO users (id, organization_id, username, user_type, status, is_admin, is_verified)
		VALUES (?, ?, ?, 'human', 'active', false, true)`, admin.id, f.orgID, admin.username)
	f.exec(`INSERT INTO user_credentials (user_id, password_hash, password_algo, password_updated_at, need_update_password)
		VALUES (?, ?, 'argon2id', NOW(), false)`, admin.id, passwordHash)
	role := "v35-email-write-" + suffix
	f.exec(`INSERT INTO models (id, organization_id, name, display_name, model_text) VALUES (?, ?, 'v35-email-model', 'Email Model', ?)`, f.modelID, f.orgID, v35AdminFlagModel)
	f.exec(`INSERT INTO enforcers (id, organization_id, name, display_name, model_id, is_enabled) VALUES (?, ?, 'v35-email-enforcer', 'Email Enforcer', ?, true)`, f.enforcerID, f.orgID, f.modelID)
	f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3) VALUES (?, ?, 'p', ?, ?, 'users', '*')`, uuid.NewString(), f.enforcerID, role, f.orgSlug)
	f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3) VALUES (?, ?, 'g', ?, ?, ?, '')`, uuid.NewString(), f.enforcerID, admin.username, role, f.orgSlug)

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("preserving failed email HTTP fixture org=%s", f.orgID)
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		_ = db.Exec(cleanupCtx, `DELETE FROM idempotency_keys WHERE organization_id = ?`, f.orgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM outbox WHERE organization_id = ?`, f.orgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM records WHERE organization_id = ?`, f.orgID)
		_ = db.Exec(cleanupCtx, `DELETE FROM casbin_rules WHERE enforcer_id = ?`, f.enforcerID)
		_ = db.Exec(cleanupCtx, `DELETE FROM enforcers WHERE id = ?`, f.enforcerID)
		_ = db.Exec(cleanupCtx, `DELETE FROM models WHERE id = ?`, f.modelID)
		_ = db.Exec(cleanupCtx, `DELETE FROM user_profiles WHERE organization_id IN (?, ?)`, f.orgID, f.otherID)
		_ = db.Exec(cleanupCtx, `DELETE FROM user_credentials WHERE user_id = ?`, admin.id)
		_ = db.Exec(cleanupCtx, `DELETE FROM sessions WHERE user_id = ?`, admin.id)
		_ = db.Exec(cleanupCtx, `DELETE FROM users WHERE organization_id IN (?, ?)`, f.orgID, f.otherID)
		_ = db.Exec(cleanupCtx, `DELETE FROM applications WHERE id = ?`, f.appID)
		_ = db.Exec(cleanupCtx, `DELETE FROM organizations WHERE id IN (?, ?)`, f.orgID, f.otherID)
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
	client := f.login(admin.username, v30InitialPassword)

	create := func(orgID, username, email string) (int, []byte) {
		return client.post("/api/v1/users", map[string]any{
			"organizationId": orgID, "username": username, "userType": "human", "status": "active",
			"password": v30InitialPassword,
			"profile":  map[string]any{"displayName": username, "email": email},
		})
	}
	email := "MixedCase-" + suffix + "@Example.test"
	status, body := create(f.orgID, "first-"+suffix, email)
	require.Equal(t, http.StatusCreated, status, string(body))
	var firstCreated struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &firstCreated), string(body))
	require.NotEmpty(t, firstCreated.ID)
	require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM user_profiles WHERE organization_id = ? AND email = ?`, f.orgID, strings.ToLower(email)))

	status, body = create(f.orgID, "second-"+suffix, strings.ToLower(email))
	require.Equal(t, http.StatusConflict, status, string(body))
	require.Contains(t, string(body), "email_conflict")
	require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, f.orgID, "second-"+suffix), "failed profile insert must roll back the user row")

	// Platform-style explicit cross-tenant target is not available to this
	// ordinary admin, so seed the same email in the other organization through
	// its own user and verify the database-level cross-tenant allowance in the
	// companion test. Here a forged body must remain pinned to f.orgID.
	status, body = create(f.orgID, "third-"+suffix, strings.ToUpper(email))
	require.Equal(t, http.StatusConflict, status, string(body))

	status, body = create(f.orgID, "first-"+suffix, "another-email-"+suffix+"@example.test")
	require.Equal(t, http.StatusConflict, status, string(body))
	require.Contains(t, string(body), "username_conflict", "pre-read duplicate must use the same reason")

	// Two existing accounts bind the same new address concurrently. Both app
	// transactions take the organization contact lock before reading/writing;
	// the database unique index remains the final guard on every other writer.
	var userIDsForRace []string
	for i := 0; i < 2; i++ {
		username := "race-" + suffix + "-" + string(rune('a'+i))
		raceEmail := "race-" + suffix + "-" + string(rune('a'+i)) + "@example.test"
		status, body = create(f.orgID, username, raceEmail)
		require.Equal(t, http.StatusCreated, status, string(body))
		var created struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal(body, &created), string(body))
		userIDsForRace = append(userIDsForRace, created.ID)
	}
	sharedNewEmail := "Race-Winner-" + suffix + "@Example.test"
	start := make(chan struct{})
	results := make(chan struct {
		userIndex int
		status    int
		body      []byte
	}, len(userIDsForRace))
	var wg sync.WaitGroup
	for i, userID := range userIDsForRace {
		wg.Add(1)
		go func(index int, userID string) {
			defer wg.Done()
			<-start
			status, body := client.put("/api/v1/users/"+userID+"/profile?organizationId="+f.orgID, map[string]any{
				"displayName": "race",
				"email":       sharedNewEmail,
				"properties":  map[string]any{},
			})
			results <- struct {
				userIndex int
				status    int
				body      []byte
			}{index, status, body}
		}(i, userID)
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
			require.Contains(t, string(result.body), "email_conflict")
		default:
			t.Fatalf("concurrent profile bind user=%d status=%d body=%s", result.userIndex, result.status, result.body)
		}
	}
	require.Equal(t, 1, successes, "exactly one concurrent bind may commit")
	require.Equal(t, 1, conflicts, "the losing concurrent bind must receive 409")
	require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM user_profiles WHERE organization_id = ? AND email = ?`, f.orgID, strings.ToLower(sharedNewEmail)))

	// The username pre-read in CreateUser cannot serialize two concurrent
	// requests. The database unique index is the final guard and must retain a
	// client-actionable conflict instead of becoming an opaque 500.
	duplicateUsername := "concurrent-name-" + suffix
	usernameEmails := []string{
		"username-race-a-" + suffix + "@example.test",
		"username-race-b-" + suffix + "@example.test",
	}
	start = make(chan struct{})
	type createResult struct {
		index  int
		status int
		body   []byte
	}
	createResults := make(chan createResult, 2)
	for i := 0; i < 2; i++ {
		go func(index int) {
			<-start
			status, body := create(f.orgID, duplicateUsername, usernameEmails[index])
			createResults <- createResult{index: index, status: status, body: body}
		}(i)
	}
	close(start)
	createSuccesses, createConflicts := 0, 0
	for i := 0; i < 2; i++ {
		result := <-createResults
		switch result.status {
		case http.StatusCreated:
			createSuccesses++
		case http.StatusConflict:
			createConflicts++
			require.Contains(t, string(result.body), "username_conflict", "body=%s", result.body)
		default:
			t.Fatalf("concurrent username create user=%d status=%d body=%s", result.index, result.status, result.body)
		}
	}
	require.Equal(t, 1, createSuccesses)
	require.Equal(t, 1, createConflicts)
	require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, f.orgID, duplicateUsername))
	require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM user_profiles WHERE organization_id = ? AND email IN (?, ?)`, f.orgID, usernameEmails[0], usernameEmails[1]),
		"only the winning aggregate may leave a profile row")
}
