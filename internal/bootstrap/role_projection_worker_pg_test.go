package bootstrap

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	"github.com/guliangiam/guliangiam/internal/infra/casbin"
	pgoutbox "github.com/guliangiam/guliangiam/internal/infra/postgres/outbox"
	pguow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

type flakyRolePolicyManager struct {
	mu       sync.Mutex
	failures int
	calls    int
	roles    []string
	delegate *casbin.Manager
}

func (m *flakyRolePolicyManager) SyncUserRoles(ctx context.Context, orgID, orgSlug, username string, roles []string) error {
	m.mu.Lock()
	m.calls++
	m.roles = append([]string(nil), roles...)
	fail := m.failures > 0
	if fail {
		m.failures--
	}
	m.mu.Unlock()
	if fail {
		return apperrors.NewUnavailable("injected casbin outage")
	}
	return m.delegate.SyncUserRoles(ctx, orgID, orgSlug, username, roles)
}

func (m *flakyRolePolicyManager) CleanupDeletedRole(context.Context, string, string, string, bool) error {
	return nil
}

// TestRoleProjectionWorkerPGRetry exercises the real PostgreSQL outbox lease,
// retry and success paths with the real users projection handler. It requires
// an isolated *_verify/*integration database and never targets the default DB.
func TestRoleProjectionWorkerPGRetry(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PG role-projection worker evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	// Register before fixture cleanup so LIFO ordering removes rows while the
	// pool is still open; t.Cleanup runs after the test function returns.
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.Contains(database, "verify")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}
	var pending int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.outbox WHERE status IN ('pending','processing')`).Scan(&pending))
	if pending != 0 {
		t.Skipf("shared verification DB has %d pending/processing outbox events; refusing to run broad worker", pending)
	}

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	orgID, enforcerID, roleID, jitRoleID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	orgSlug := "projection-" + suffix
	username := "projection-user-" + suffix
	roleName := "projection-role-" + suffix
	jitRoleName := "projection-jit-role-" + suffix
	eventID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1,$2,$3)`, orgID, orgSlug, "Projection Verify")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.enforcers (id, organization_id, name, display_name, is_enabled) VALUES ($1,$2,$3,$4,true)`, enforcerID, orgID, "enforcer-"+suffix, "Projection Enforcer")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1,$2,$3)`, userID, orgID, username)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.roles (id, organization_id, name, display_name, is_enabled) VALUES ($1,$2,$3,$4,true), ($5,$2,$6,$6,true)`, roleID, orgID, roleName, roleName, jitRoleID, jitRoleName)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_role_bindings (user_id, role_id, source) VALUES ($1,$2,'manual'),($1,$3,'iga_jit')`, userID, roleID, jitRoleID)
	require.NoError(t, err)
	// Simulate an inheritance edge written by the previous projection logic.
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.casbin_rules (id, enforcer_id, ptype, v0, v1, v2) VALUES ($1,$2,'g',$3,$4,$5)`, uuid.NewString(), enforcerID, username, jitRoleName, orgSlug)
	require.NoError(t, err)
	var worker *platformoutbox.Worker
	t.Cleanup(func() {
		if worker != nil {
			worker.Stop()
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		deletes := []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM guliangiam.outbox WHERE id=$1`, []any{eventID}},
			{`DELETE FROM guliangiam.casbin_rules WHERE enforcer_id=$1`, []any{enforcerID}},
			{`DELETE FROM guliangiam.user_role_bindings WHERE user_id=$1`, []any{userID}},
			{`DELETE FROM guliangiam.roles WHERE id=$1`, []any{roleID}},
			{`DELETE FROM guliangiam.roles WHERE id=$1`, []any{jitRoleID}},
			{`DELETE FROM guliangiam.users WHERE id=$1`, []any{userID}},
			{`DELETE FROM guliangiam.enforcers WHERE id=$1`, []any{enforcerID}},
			{`DELETE FROM guliangiam.organizations WHERE id=$1`, []any{orgID}},
		}
		for _, delete := range deletes {
			if _, err := pool.Exec(cleanupCtx, delete.sql, delete.args...); err != nil {
				t.Errorf("cleanup %s: %v", delete.sql, err)
			}
		}
	})

	projectionPayload := []byte(`{"userId":"` + userID + `"}`)
	_, err = pool.Exec(ctx, `
INSERT INTO guliangiam.outbox
    (id, organization_id, aggregate_type, aggregate_id, event_type, event_version, payload, headers, status, attempts, max_attempts, available_at)
VALUES ($1,$2,$3,$4,'user.role_bindings.projection_requested',1,$5,'{}','pending',0,12,now())`,
		eventID, orgID, appusers.RoleProjectionAggregateType, userID, projectionPayload)
	require.NoError(t, err)

	uow := pguow.New(pool, pool)
	manager := &flakyRolePolicyManager{failures: 1, delegate: casbin.NewManager(casbin.NewAdapter(pool))}
	handler := appusers.NewRoleProjectionOutboxHandler(uow, manager)
	registry := platformoutbox.MapRegistry{appusers.RoleProjectionAggregateType: handler}
	repo := pgoutbox.NewRepository(pool, pool)
	workerID := "role-projection-test-" + suffix
	worker = platformoutbox.NewWorker(repo, registry, workerID,
		platformoutbox.WithPollInterval(20*time.Millisecond),
		platformoutbox.WithBackoff(time.Hour, time.Hour),
		platformoutbox.WithBatchSize(1),
	)
	worker.Start(ctx)

	require.Eventually(t, func() bool {
		var status string
		var attempts int
		var lastError *string
		if err := pool.QueryRow(context.Background(), `SELECT status, attempts, last_error FROM guliangiam.outbox WHERE id=$1`, eventID).Scan(&status, &attempts, &lastError); err != nil {
			return false
		}
		return status == "pending" && attempts == 1 && lastError != nil && strings.Contains(*lastError, "injected casbin outage")
	}, 10*time.Second, 20*time.Millisecond, "first failure must be persisted as retry with attempts=1")
	_, err = pool.Exec(ctx, `UPDATE guliangiam.outbox SET available_at=now() WHERE id=$1 AND status='pending' AND attempts=1`, eventID)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		var status string
		var attempts int
		var processedAt *time.Time
		if err := pool.QueryRow(context.Background(), `SELECT status, attempts, processed_at FROM guliangiam.outbox WHERE id=$1`, eventID).Scan(&status, &attempts, &processedAt); err != nil {
			return false
		}
		return status == "succeeded" && attempts == 1 && processedAt != nil
	}, 10*time.Second, 20*time.Millisecond, "second delivery must succeed without incrementing attempts")

	manager.mu.Lock()
	calls := manager.calls
	roles := append([]string(nil), manager.roles...)
	manager.mu.Unlock()
	require.Equal(t, 2, calls)
	require.Equal(t, []string{roleName}, roles, "JIT binding must not enter ordinary Casbin role names")
	var staleJITEdges int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.casbin_rules WHERE enforcer_id=$1 AND ptype='g' AND v0=$2 AND v1=$3`, enforcerID, username, jitRoleName).Scan(&staleJITEdges))
	require.Zero(t, staleJITEdges, "worker must remove legacy JIT inheritance edges")

	// Replay the same committed event through the real handler: replacement is
	// idempotent and must not duplicate grouping rows.
	item := &platformoutbox.OutboxItem{ID: eventID, OrganizationID: &orgID, Payload: projectionPayload}
	require.NoError(t, handler.Handle(ctx, item))
	var groupingRows int
	require.NoError(t, pool.QueryRow(ctx, `
SELECT count(*) FROM guliangiam.casbin_rules
WHERE enforcer_id=$1 AND ptype='g' AND v0=$2 AND v1=$3 AND v2=$4`, enforcerID, username, roleName, orgSlug).Scan(&groupingRows))
	require.Equal(t, 1, groupingRows)
}
