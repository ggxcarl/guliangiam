package bootstrap

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	casbininfra "github.com/guliangiam/guliangiam/internal/infra/casbin"
	mysqlcasbin "github.com/guliangiam/guliangiam/internal/infra/mysql/casbin"
	mysqloutbox "github.com/guliangiam/guliangiam/internal/infra/mysql/outbox"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
	"github.com/stretchr/testify/require"
)

// TestRoleProjectionWorkerMySQLRetry exercises the real MySQL 8 outbox lease,
// retry and success paths with the real users projection handler. It reuses
// the isolated *_verify database guard from the HTTP integration fixtures.
func TestRoleProjectionWorkerMySQLRetry(t *testing.T) {
	db := openMySQLVerifyDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	t.Cleanup(func() { _ = db.Close() })

	var pending int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM outbox WHERE status IN ('pending','processing')").Scan(&pending))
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
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Projection Verify', 'active')`, orgID, orgSlug)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO enforcers (id, organization_id, name, display_name, is_enabled) VALUES (?, ?, ?, 'Projection Enforcer', true)`, enforcerID, orgID, "enforcer-"+suffix)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, userID, orgID, username)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO roles (id, organization_id, name, display_name, is_enabled) VALUES (?, ?, ?, ?, true), (?, ?, ?, ?, true)`, roleID, orgID, roleName, roleName, jitRoleID, orgID, jitRoleName, jitRoleName)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO user_role_bindings (user_id, role_id, source) VALUES (?, ?, 'manual'), (?, ?, 'iga_jit')`, userID, roleID, userID, jitRoleID)
	execMySQLVerifyFixture(t, ctx, db, `INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2) VALUES (?, ?, 'g', ?, ?, ?)`, uuid.NewString(), enforcerID, username, jitRoleName, orgSlug)

	var worker *platformoutbox.Worker
	t.Cleanup(func() {
		if worker != nil {
			worker.Stop()
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		deletes := []struct {
			query string
			args  []any
		}{
			{`DELETE FROM outbox WHERE id = ?`, []any{eventID}},
			{`DELETE FROM casbin_rules WHERE enforcer_id = ?`, []any{enforcerID}},
			{`DELETE FROM user_role_bindings WHERE user_id = ?`, []any{userID}},
			{`DELETE FROM roles WHERE id = ?`, []any{roleID}},
			{`DELETE FROM roles WHERE id = ?`, []any{jitRoleID}},
			{`DELETE FROM users WHERE id = ?`, []any{userID}},
			{`DELETE FROM enforcers WHERE id = ?`, []any{enforcerID}},
			{`DELETE FROM organizations WHERE id = ?`, []any{orgID}},
		}
		for _, delete := range deletes {
			if _, err := db.ExecContext(cleanupCtx, delete.query, delete.args...); err != nil {
				t.Errorf("cleanup %s: %v", delete.query, err)
			}
		}
	})

	projectionPayload := []byte(`{"userId":"` + userID + `"}`)
	execMySQLVerifyFixture(t, ctx, db, `
INSERT INTO outbox
    (id, organization_id, aggregate_type, aggregate_id, event_type, event_version, payload, headers, status, attempts, max_attempts, available_at)
VALUES (?, ?, ?, ?, 'user.role_bindings.projection_requested', 1, ?, '{}', 'pending', 0, 12, NOW(6))`,
		eventID, orgID, appusers.RoleProjectionAggregateType, userID, string(projectionPayload))

	uow := mysqluow.New(db)
	manager := &flakyRolePolicyManager{failures: 1, delegate: casbininfra.NewManager(mysqlcasbin.NewStore(db))}
	handler := appusers.NewRoleProjectionOutboxHandler(uow, manager)
	registry := platformoutbox.MapRegistry{appusers.RoleProjectionAggregateType: handler}
	repo := mysqloutbox.NewRepository(db)
	workerID := "role-projection-mysql-test-" + suffix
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
		if err := db.QueryRowContext(context.Background(), `SELECT status, attempts, last_error FROM outbox WHERE id = ?`, eventID).Scan(&status, &attempts, &lastError); err != nil {
			return false
		}
		return status == "pending" && attempts == 1 && lastError != nil && strings.Contains(*lastError, "injected casbin outage")
	}, 10*time.Second, 20*time.Millisecond, "first failure must be persisted as retry with attempts=1")
	execMySQLVerifyFixture(t, ctx, db, `UPDATE outbox SET available_at = NOW(6) WHERE id = ? AND status = 'pending' AND attempts = 1`, eventID)

	require.Eventually(t, func() bool {
		var status string
		var attempts int
		var processedAt *time.Time
		if err := db.QueryRowContext(context.Background(), `SELECT status, attempts, processed_at FROM outbox WHERE id = ?`, eventID).Scan(&status, &attempts, &processedAt); err != nil {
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
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM casbin_rules WHERE enforcer_id = ? AND ptype = 'g' AND v0 = ? AND v1 = ?`, enforcerID, username, jitRoleName).Scan(&staleJITEdges))
	require.Zero(t, staleJITEdges, "worker must remove legacy JIT inheritance edges")

	item := &platformoutbox.OutboxItem{ID: eventID, OrganizationID: &orgID, Payload: projectionPayload}
	require.NoError(t, handler.Handle(ctx, item))
	var groupingRows int
	require.NoError(t, db.QueryRowContext(ctx, `
SELECT count(*) FROM casbin_rules
WHERE enforcer_id = ? AND ptype = 'g' AND v0 = ? AND v1 = ? AND v2 = ?`, enforcerID, username, roleName, orgSlug).Scan(&groupingRows))
	require.Equal(t, 1, groupingRows)
}
