package bootstrap

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/guliangiam/guliangiam/internal/infra/cred"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// roleVerifyDB keeps the HTTP scenario identical across PG and MySQL. All
// queries below use ? placeholders; the PG adapter rewrites them positionally.
type roleVerifyDB struct {
	driver   string
	pgPool   *pgxpool.Pool
	sqlDB    *sql.DB
	exec     func(context.Context, string, ...any) error
	scanInt  func(context.Context, string, ...any) (int, error)
	scanText func(context.Context, string, ...any) (string, error)
	roleIDs  func(context.Context, string, string) ([]string, error)
}

func (db roleVerifyDB) normalize(query string) string {
	if db.driver != "pg" {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			fmt.Fprintf(&b, "$%d", n)
			continue
		}
		b.WriteRune(r)
	}
	// The PG fixture connection sets search_path=guliangiam, so unqualified
	// table names resolve without rewriting string literals (notably Casbin
	// resource names such as guliangiam.users).
	return b.String()
}

func (db roleVerifyDB) Exec(ctx context.Context, query string, args ...any) error {
	return db.exec(ctx, db.normalize(query), args...)
}

func (db roleVerifyDB) Count(ctx context.Context, query string, args ...any) (int, error) {
	return db.scanInt(ctx, db.normalize(query), args...)
}

func openRoleVerifyPG(t *testing.T) (roleVerifyDB, string) {
	t.Helper()
	fixtureDSN := strings.TrimSpace(os.Getenv("ROLE_INHERITANCE_PG_FIXTURE_DSN"))
	if fixtureDSN == "" {
		fixtureDSN = strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_PG_FIXTURE_DSN"))
	}
	appDSN := strings.TrimSpace(os.Getenv("ROLE_INHERITANCE_PG_APP_DSN"))
	if appDSN == "" {
		appDSN = strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_PG_APP_DSN"))
	}
	if fixtureDSN == "" || appDSN == "" {
		t.Skip("ROLE_INHERITANCE_PG_FIXTURE_DSN/APP_DSN required for real PG role inheritance HTTP evidence")
	}
	if !strings.Contains(fixtureDSN, "search_path=") {
		separator := "?"
		if strings.Contains(fixtureDSN, "?") {
			separator = "&"
		}
		fixtureDSN += separator + "search_path=guliangiam"
	}
	pool, err := pgxpool.New(context.Background(), fixtureDSN)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	var database string
	require.NoError(t, pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}
	return roleVerifyDB{
		driver: "pg",
		pgPool: pool,
		exec: func(ctx context.Context, query string, args ...any) error {
			_, err := pool.Exec(ctx, query, args...)
			return err
		},
		scanInt: func(ctx context.Context, query string, args ...any) (int, error) {
			var value int
			err := pool.QueryRow(ctx, query, args...).Scan(&value)
			return value, err
		},
		scanText: func(ctx context.Context, query string, args ...any) (string, error) {
			var value string
			err := pool.QueryRow(ctx, query, args...).Scan(&value)
			return value, err
		},
		roleIDs: func(ctx context.Context, orgID, suffix string) ([]string, error) {
			rows, err := pool.Query(ctx, `SELECT id::text FROM guliangiam.roles
				WHERE organization_id=$1::uuid AND name LIKE '%' || $2`, orgID, suffix)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					return nil, err
				}
				ids = append(ids, id)
			}
			return ids, rows.Err()
		},
	}, appDSN
}

func openRoleVerifyMySQL(t *testing.T) (roleVerifyDB, string) {
	t.Helper()
	db := openMySQLVerifyDB(t)
	t.Cleanup(func() { _ = db.Close() })
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	return roleVerifyDB{
		driver: "mysql",
		sqlDB:  db,
		exec: func(ctx context.Context, query string, args ...any) error {
			_, err := db.ExecContext(ctx, query, args...)
			return err
		},
		scanInt: func(ctx context.Context, query string, args ...any) (int, error) {
			var value int
			err := db.QueryRowContext(ctx, query, args...).Scan(&value)
			return value, err
		},
		scanText: func(ctx context.Context, query string, args ...any) (string, error) {
			var value string
			err := db.QueryRowContext(ctx, query, args...).Scan(&value)
			return value, err
		},
		roleIDs: func(ctx context.Context, orgID, suffix string) ([]string, error) {
			rows, err := db.QueryContext(ctx,
				"SELECT id FROM roles WHERE organization_id = ? AND name LIKE CONCAT('%', ?)", orgID, suffix)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					return nil, err
				}
				ids = append(ids, id)
			}
			return ids, rows.Err()
		},
	}, dsn
}

const (
	roleVerifyPassword = "Role-Inheritance-Verify-2026!"
	roleVerifyModel    = `[request_definition]
r = sub, dom, obj, act

[policy_definition]
p = sub, dom, obj, act

[role_definition]
g = _, _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub, r.dom) && r.dom == p.dom && r.obj == p.obj && r.act == p.act`
)

type roleVerifyRole struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	IsEnabled bool     `json:"isEnabled"`
	RoleIDs   []string `json:"roleIds"`
	Revision  int64    `json:"revision"`
}

type roleVerifyList struct {
	Items []roleVerifyRole `json:"items"`
}

func TestRoleInheritanceHTTP_PG(t *testing.T) {
	db, appDSN := openRoleVerifyPG(t)
	t.Setenv("DB_DRIVER", "pgx")
	t.Setenv("DB_DSN", appDSN)
	t.Setenv("POSTGRES_DSN", appDSN)
	t.Setenv("DATABASE_URL", appDSN)
	runRoleInheritanceHTTP(t, db)
}

func TestRoleInheritanceHTTP_MySQL(t *testing.T) {
	db, dsn := openRoleVerifyMySQL(t)
	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", dsn)
	runRoleInheritanceHTTP(t, db)
}

func runRoleInheritanceHTTP(t *testing.T, db roleVerifyDB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	orgID, appID := uuid.NewString(), uuid.NewString()
	otherOrgID := uuid.NewString()
	modelID, enforcerID := uuid.NewString(), uuid.NewString()
	orgSlug := "role-inherit-" + suffix
	adminID, userID := uuid.NewString(), uuid.NewString()
	adminName := "role-inherit-admin-" + suffix
	userName := "role-inherit-user-" + suffix
	parentName := "role-inherit-parent-" + suffix
	// Deliberately make the target username equal to the child role name.
	// Marked role edges must not be mistaken for this user's direct g rows.
	childName := userName
	idempotencyPrefix := "01a0ea76-0c00-7000-b000-"
	ruleIDs := []string{uuid.NewString(), uuid.NewString()}
	hash, err := cred.NewArgon2idProvider().Hash(roleVerifyPassword)
	require.NoError(t, err)

	exec := func(query string, args ...any) {
		t.Helper()
		require.NoError(t, db.Exec(ctx, query, args...))
	}
	exec(`INSERT INTO organizations (id, slug, display_name, status)
		VALUES (?, ?, 'Role Inheritance Verify', 'active')`, orgID, orgSlug)
	exec(`INSERT INTO applications
		(id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'role-inherit-app', 'Role Inheritance App', 'identity', 'web', 'active', ?)`,
		appID, orgID, "role-inherit-client-"+suffix)
	exec(`INSERT INTO models (id, organization_id, name, display_name, model_text)
		VALUES (?, ?, 'role-inherit-model', 'Role Inheritance Model', ?)`, modelID, orgID, roleVerifyModel)
	exec(`INSERT INTO enforcers (id, organization_id, name, display_name, model_id, is_enabled)
		VALUES (?, ?, 'role-inherit-enforcer', 'Role Inheritance Enforcer', ?, true)`, enforcerID, orgID, modelID)

	// Both users are non-admin: every target decision below comes from Casbin,
	// not an is_admin bypass or platform scope.
	for _, fixture := range []struct{ id, name string }{
		{adminID, adminName}, {userID, userName},
	} {
		exec(`INSERT INTO users (id, organization_id, username, user_type, status, is_admin, is_verified)
			VALUES (?, ?, ?, 'human', 'active', false, true)`, fixture.id, orgID, fixture.name)
		exec(`INSERT INTO user_credentials (user_id, password_hash, password_algo, password_updated_at, need_update_password)
			VALUES (?, ?, 'argon2id', NOW(), false)`, fixture.id, hash)
	}
	// Administrator manages roles/bindings; target has a direct roles:read p
	// rule. The latter must survive every role deletion and same-name edge.
	exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', ?, ?, '*', '*')`, ruleIDs[0], enforcerID, adminName, orgSlug)
	exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', ?, ?, 'roles', 'read')`, ruleIDs[1], enforcerID, userName, orgSlug)

	cleanup := func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cleanupCancel()
		// Names are unique per run; resolve role IDs before deleting them so
		// child references and outbox aggregate IDs can be removed explicitly.
		var roleIDs []string
		if rows, err := db.roleIDs(cleanupCtx, orgID, suffix); err == nil {
			roleIDs = rows
		} else {
			t.Errorf("role inheritance cleanup lookup: %v", err)
		}
		statements := []struct {
			query string
			args  []any
		}{
			{`DELETE FROM invitations WHERE organization_id = ?`, []any{orgID}},
			{`DELETE FROM idempotency_keys WHERE organization_id = ? AND idempotency_key LIKE ?`, []any{orgID, idempotencyPrefix + "%"}},
			{`DELETE FROM authorization_audit_records WHERE actor_id = ?`, []any{adminID}},
			{`DELETE FROM outbox WHERE organization_id = ? AND aggregate_id IN (?, ?)`, []any{orgID, userID, adminID}},
			{`DELETE FROM casbin_rules WHERE id IN (?, ?)`, []any{ruleIDs[0], ruleIDs[1]}},
			{`DELETE FROM casbin_rules WHERE enforcer_id = ? AND (v0 LIKE ? OR v1 LIKE ?)`, []any{enforcerID, "role-inherit-%" + suffix, "role-inherit-%" + suffix}},
			{`DELETE FROM trusted_devices WHERE user_id IN (?, ?)`, []any{adminID, userID}},
			{`DELETE FROM access_tokens WHERE user_id IN (?, ?)`, []any{adminID, userID}},
			{`DELETE FROM refresh_tokens WHERE user_id IN (?, ?)`, []any{adminID, userID}},
			{`DELETE FROM sessions WHERE user_id IN (?, ?)`, []any{adminID, userID}},
			{`DELETE FROM user_role_bindings WHERE user_id = ?`, []any{userID}},
			{`DELETE FROM user_credentials WHERE user_id IN (?, ?)`, []any{adminID, userID}},
			{`DELETE FROM user_profiles WHERE user_id IN (?, ?)`, []any{adminID, userID}},
			{`DELETE FROM users WHERE id IN (?, ?)`, []any{adminID, userID}},
		}
		if len(roleIDs) > 0 {
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(roleIDs)), ",")
			args := make([]any, len(roleIDs))
			for i, id := range roleIDs {
				args[i] = id
			}
			statements = append(statements,
				struct {
					query string
					args  []any
				}{`DELETE FROM outbox WHERE aggregate_id IN (` + placeholders + `)`, args},
				struct {
					query string
					args  []any
				}{`DELETE FROM roles WHERE id IN (` + placeholders + `) AND organization_id = ?`, append(args, orgID)},
			)
		}
		statements = append(statements,
			struct {
				query string
				args  []any
			}{`DELETE FROM casbin_rules WHERE enforcer_id = ?`, []any{enforcerID}},
			struct {
				query string
				args  []any
			}{`DELETE FROM enforcers WHERE id = ? AND organization_id = ?`, []any{enforcerID, orgID}},
			struct {
				query string
				args  []any
			}{`DELETE FROM models WHERE id = ? AND organization_id = ?`, []any{modelID, orgID}},
			struct {
				query string
				args  []any
			}{`DELETE FROM applications WHERE id = ? AND organization_id = ?`, []any{appID, orgID}},
			struct {
				query string
				args  []any
			}{`DELETE FROM roles WHERE organization_id = ?`, []any{otherOrgID}},
			struct {
				query string
				args  []any
			}{`DELETE FROM organizations WHERE id = ?`, []any{otherOrgID}},
			struct {
				query string
				args  []any
			}{`DELETE FROM organizations WHERE id = ?`, []any{orgID}},
		)
		for _, statement := range statements {
			if err := db.Exec(cleanupCtx, statement.query, statement.args...); err != nil {
				t.Errorf("role inheritance cleanup: %v", err)
			}
		}
	}
	t.Cleanup(cleanup)

	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()

	login := func(username string) (*http.Client, string) {
		jar, err := cookiejar.New(nil)
		require.NoError(t, err)
		client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
		csrf := primeCSRFCookie(t, client, server.URL)
		payload, err := json.Marshal(map[string]string{
			"applicationId": appID, "organizationSlug": orgSlug,
			"username": username, "password": roleVerifyPassword,
		})
		require.NoError(t, err)
		req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/auth/login", strings.NewReader(string(payload)))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", csrf)
		resp, err := client.Do(req)
		require.NoError(t, err)
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		return client, csrf
	}
	adminClient, adminCSRF := login(adminName)
	userClient, userCSRF := login(userName)
	_ = userCSRF // GET requests do not require CSRF; retained for symmetry.

	request := func(client *http.Client, csrf, method, path string, body any) (int, []byte) {
		key := ""
		if method != http.MethodGet {
			key = idempotencyPrefix + uuid.NewString()[24:]
		}
		resp := mysqlVerifyRequest(t, client, method, server.URL+path, csrf, key, body)
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr)
		return resp.StatusCode, raw
	}
	adminRequest := func(method, path string, body any) (int, []byte) {
		return request(adminClient, adminCSRF, method, path, body)
	}
	createRole := func(name string, parentIDs []string) roleVerifyRole {
		status, raw := adminRequest(http.MethodPost, "/api/v1/roles", map[string]any{
			"organizationId": orgID, "name": name, "displayName": name,
			"description": "temporary inheritance verification", "roleIds": parentIDs,
			"isEnabled": true,
		})
		require.Equal(t, http.StatusCreated, status, string(raw))
		status, raw = adminRequest(http.MethodGet, "/api/v1/roles?page=1&pageSize=100&keyword="+name, nil)
		require.Equal(t, http.StatusOK, status, string(raw))
		var list roleVerifyList
		require.NoError(t, json.Unmarshal(raw, &list), string(raw))
		for _, role := range list.Items {
			if role.Name == name {
				return role
			}
		}
		t.Fatalf("created role %s not found: %s", name, raw)
		return roleVerifyRole{}
	}
	getRole := func(id string) roleVerifyRole {
		status, raw := adminRequest(http.MethodGet, "/api/v1/roles/"+id, nil)
		require.Equal(t, http.StatusOK, status, string(raw))
		var role roleVerifyRole
		require.NoError(t, json.Unmarshal(raw, &role), string(raw))
		return role
	}
	patchRole := func(id string, revision int64, body map[string]any) (int, []byte) {
		body["revision"] = revision
		return adminRequest(http.MethodPatch, "/api/v1/roles/"+id, body)
	}
	waitUsersStatus := func(want int) {
		t.Helper()
		var last int
		var lastBody []byte
		require.Eventually(t, func() bool {
			last, lastBody = request(userClient, "", http.MethodGet, "/api/v1/users?page=1&pageSize=1", nil)
			return last == want
		}, 30*time.Second, 200*time.Millisecond, "users:read did not converge to %d; last=%d body=%s", want, last, lastBody)
	}

	parent := createRole(parentName, nil)
	child := createRole(childName, []string{parent.ID})
	exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', ?, ?, 'users', 'read')`, uuid.NewString(), enforcerID, parentName, orgSlug)

	status, raw := adminRequest(http.MethodPut, "/api/v1/users/"+userID+"/role-bindings", map[string]any{
		"items": []map[string]string{{"roleId": child.ID}},
	})
	require.Equal(t, http.StatusOK, status, string(raw))
	waitUsersStatus(http.StatusOK)
	status, raw = request(userClient, "", http.MethodGet, "/api/v1/roles?page=1&pageSize=1", nil)
	require.Equal(t, http.StatusOK, status, "same-name direct p policy must survive: %s", raw)

	// Detach child from parent: the marked role edge must disappear and the
	// child's direct user edge alone must no longer grant users:read.
	child = getRole(child.ID)
	status, raw = patchRole(child.ID, child.Revision, map[string]any{"roleIds": []string{}})
	require.Equal(t, http.StatusOK, status, string(raw))
	waitUsersStatus(http.StatusForbidden)
	status, raw = request(userClient, "", http.MethodGet, "/api/v1/roles?page=1&pageSize=1", nil)
	require.Equal(t, http.StatusOK, status, "direct same-name user p policy was removed: %s", raw)

	// Reattach and prove the grant is restored through role→role inheritance.
	child = getRole(child.ID)
	status, raw = patchRole(child.ID, child.Revision, map[string]any{"roleIds": []string{parent.ID}})
	require.Equal(t, http.StatusOK, status, string(raw))
	waitUsersStatus(http.StatusOK)

	// Disabling the parent cuts the edge; re-enabling restores it.
	parent = getRole(parent.ID)
	status, raw = patchRole(parent.ID, parent.Revision, map[string]any{"isEnabled": false})
	require.Equal(t, http.StatusOK, status, string(raw))
	waitUsersStatus(http.StatusForbidden)
	parent = getRole(parent.ID)
	status, raw = patchRole(parent.ID, parent.Revision, map[string]any{"isEnabled": true})
	require.Equal(t, http.StatusOK, status, string(raw))
	waitUsersStatus(http.StatusOK)

	// Cycles and missing/cross-tenant parents fail before the role update.
	parent = getRole(parent.ID)
	status, raw = patchRole(parent.ID, parent.Revision, map[string]any{"roleIds": []string{child.ID}})
	require.Equal(t, http.StatusUnprocessableEntity, status, string(raw))
	parentAfterReject := getRole(parent.ID)
	require.Empty(t, parentAfterReject.RoleIDs)
	child = getRole(child.ID)
	status, raw = patchRole(child.ID, child.Revision, map[string]any{"roleIds": []string{uuid.NewString()}})
	require.Equal(t, http.StatusUnprocessableEntity, status, string(raw))
	childAfterReject := getRole(child.ID)
	require.Equal(t, []string{parent.ID}, childAfterReject.RoleIDs)

	// A real role in another organization is equally invisible as a parent.
	otherRoleID := uuid.NewString()
	exec(`INSERT INTO organizations (id, slug, display_name, status)
		VALUES (?, ?, 'Role Inheritance Foreign', 'active')`, otherOrgID, "role-inherit-foreign-"+suffix)
	exec(`INSERT INTO roles (id, organization_id, name, display_name, is_enabled)
		VALUES (?, ?, 'foreign-parent', 'Foreign Parent', true)`, otherRoleID, otherOrgID)
	status, raw = patchRole(child.ID, childAfterReject.Revision, map[string]any{"roleIds": []string{otherRoleID}})
	require.Equal(t, http.StatusUnprocessableEntity, status, string(raw))
	childAfterReject = getRole(child.ID)
	require.Equal(t, []string{parent.ID}, childAfterReject.RoleIDs)

	// Invitation creation consumes the same tenant-scoped role lookup before
	// inserting an invitation or audit row.
	status, raw = adminRequest(http.MethodPost, "/api/v1/invitations", map[string]any{
		"organizationId": orgID, "email": "foreign-role-invite@example.invalid",
		"roleIds": []string{otherRoleID}, "validDays": 1,
	})
	require.Equal(t, http.StatusNotFound, status, string(raw))
	invitationCount, countErr := db.Count(ctx,
		"SELECT COUNT(*) FROM invitations WHERE organization_id = ? AND email = ?",
		orgID, "foreign-role-invite@example.invalid")
	require.NoError(t, countErr)
	require.Zero(t, invitationCount)

	// Deleting a referenced parent removes it from child.RoleIDs and revokes
	// inherited access; the child and direct user p policy remain intact.
	parent = getRole(parent.ID)
	status, raw = adminRequest(http.MethodDelete, "/api/v1/roles/"+parent.ID, nil)
	require.Equal(t, http.StatusOK, status, string(raw))
	waitUsersStatus(http.StatusForbidden)
	child = getRole(child.ID)
	require.Empty(t, child.RoleIDs, "deleted parent must be removed from child roleIds")
	status, raw = request(userClient, "", http.MethodGet, "/api/v1/roles?page=1&pageSize=1", nil)
	require.Equal(t, http.StatusOK, status, "role deletion must not delete same-name user p policy: %s", raw)

	status, raw = adminRequest(http.MethodDelete, "/api/v1/roles/"+child.ID, nil)
	require.Equal(t, http.StatusOK, status, string(raw))
	waitUsersStatus(http.StatusForbidden)
}
