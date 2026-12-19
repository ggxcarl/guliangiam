package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
)

func openLockIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL outbox lock integration")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	cfg, err := mysqlDriver.ParseDSN(normalized)
	require.NoError(t, err)
	if !strings.HasSuffix(cfg.DBName, "_verify") {
		t.Skipf("refusing outbox integration writes against %q; MYSQL_DSN database must end in _verify", cfg.DBName)
	}
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	db.SetMaxOpenConns(16)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var databaseName string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&databaseName))
	require.Equal(t, cfg.DBName, databaseName)
	return db
}

func requireNoEligibleOutbox(t *testing.T, db *sql.DB) {
	t.Helper()
	var count int
	require.NoError(t, db.QueryRowContext(context.Background(), `
SELECT COUNT(*) FROM outbox
WHERE (status = 'pending' AND available_at <= NOW(6))
   OR (status = 'processing'
       AND (locked_at IS NULL OR locked_at < DATE_SUB(NOW(6), INTERVAL 1 MICROSECOND)))
`).Scan(&count))
	if count != 0 {
		t.Fatalf("refusing to claim %d pre-existing eligible outbox rows; use an isolated verification database", count)
	}
}

func insertLockTestEvent(t *testing.T, ctx context.Context, repo *Repository, id string) {
	t.Helper()
	// outbox.available_at 在当前 MySQL DDL 中是 TIMESTAMP（秒精度）。
	// 向下取整，避免四舍五入把首次领取时间推到未来。
	now := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, repo.Insert(ctx, &platformoutbox.OutboxItem{
		ID:            id,
		AggregateType: "outbox-lock-test",
		AggregateID:   uuid.NewString(),
		EventType:     "outbox.lock.test",
		EventVersion:  1,
		Payload:       []byte(`{}`),
		Headers:       []byte(`{}`),
		Status:        platformoutbox.StatusPending,
		Attempts:      0,
		MaxAttempts:   5,
		AvailableAt:   now,
	}))
}

func cleanupLockTestEvents(t *testing.T, db *sql.DB, ids []string) {
	t.Helper()
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	placeholders := buildIN(ids)
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	//nolint:gosec // placeholders 仅由 len(ids) 生成，所有 ID 均通过 args 参数绑定。
	_, _ = db.ExecContext(ctx, `DELETE FROM outbox_dead_letters WHERE id IN (`+placeholders+`)`, args...)
	//nolint:gosec // placeholders 仅由 len(ids) 生成，所有 ID 均通过 args 参数绑定。
	_, err := db.ExecContext(ctx, `DELETE FROM outbox WHERE id IN (`+placeholders+`)`, args...)
	assert.NoError(t, err)
}

func TestLockBatchMySQLConcurrentWorkersDoNotDuplicate(t *testing.T) {
	db := openLockIntegrationDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	// Never delete pre-existing rows: require an idle isolated outbox and use
	// uniquely generated event IDs. Leftover synthetic rows must be investigated
	// rather than silently removed by a test.
	requireNoEligibleOutbox(t, db)

	const eventCount = 12
	ids := make([]string, eventCount)
	repo := NewRepository(db)
	for i := range ids {
		ids[i] = uuid.NewString()
		insertLockTestEvent(t, ctx, repo, ids[i])
	}
	t.Cleanup(func() { cleanupLockTestEvents(t, db, ids) })

	const workerCount = 4
	var (
		mu      sync.Mutex
		claimed = make(map[string]string, eventCount)
		wg      sync.WaitGroup
		errCh   = make(chan error, workerCount)
	)
	for worker := 0; worker < workerCount; worker++ {
		workerID := fmt.Sprintf("worker-%d", worker)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				items, err := repo.LockBatch(ctx, 2, workerID, time.Hour)
				if err != nil {
					errCh <- err
					return
				}
				if len(items) == 0 {
					return
				}
				mu.Lock()
				for _, item := range items {
					if previous, exists := claimed[item.ID]; exists {
						errCh <- fmt.Errorf("event %s claimed by %s and %s", item.ID, previous, workerID)
					}
					claimed[item.ID] = workerID
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}

	require.Len(t, claimed, eventCount)
	for id, workerID := range claimed {
		var revision int64
		require.NoError(t, db.QueryRowContext(ctx, `SELECT revision FROM outbox WHERE id = ?`, id).Scan(&revision))
		require.NoError(t, repo.MarkSuccess(ctx, id, workerID, revision, time.Now().UTC()))
	}
}

func TestMarkDeadMySQLCopiesOwnedEventAndOrganization(t *testing.T) {
	db := openLockIntegrationDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	requireNoEligibleOutbox(t, db)
	repo := NewRepository(db)
	id := uuid.NewString()
	insertLockTestEvent(t, ctx, repo, id)
	t.Cleanup(func() { cleanupLockTestEvents(t, db, []string{id}) })

	claimed, err := repo.LockBatch(ctx, 1, "dead-worker", time.Hour)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.NoError(t, repo.MarkDead(ctx, id, "dead-worker", claimed[0].Revision, "permanent test failure", time.Now().UTC()))

	var status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM outbox WHERE id = ?`, id).Scan(&status))
	assert.Equal(t, "dead", status)
	var letters, orgMatches int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(organization_id <=> (SELECT organization_id FROM outbox WHERE id = ?)), 0) FROM outbox_dead_letters WHERE id = ?`, id, id).Scan(&letters, &orgMatches))
	assert.Equal(t, 1, letters)
	assert.Equal(t, 1, orgMatches)
}

func TestLockBatchMySQLReclaimsOnlyExpiredOrOrphanedLeases(t *testing.T) {
	db := openLockIntegrationDB(t)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	requireNoEligibleOutbox(t, db)

	for _, testCase := range []struct {
		name       string
		prepareSQL string
	}{
		{
			name:       "expired",
			prepareSQL: `UPDATE outbox SET locked_at = DATE_SUB(NOW(6), INTERVAL 2 HOUR) WHERE id = ?`,
		},
		{
			name:       "null_locked_at",
			prepareSQL: `UPDATE outbox SET locked_at = NULL WHERE id = ?`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			repo := NewRepository(db)
			id := uuid.NewString()
			insertLockTestEvent(t, ctx, repo, id)
			t.Cleanup(func() { cleanupLockTestEvents(t, db, []string{id}) })

			first, err := repo.LockBatch(ctx, 10, "old-worker", time.Hour)
			require.NoError(t, err)
			require.Len(t, first, 1)
			require.Equal(t, id, first[0].ID)

			fresh, err := repo.LockBatch(ctx, 10, "new-worker", time.Hour)
			require.NoError(t, err)
			require.Empty(t, fresh, "a live lease must not be stolen")

			_, err = db.ExecContext(ctx, testCase.prepareSQL, id)
			require.NoError(t, err)

			reclaimed, err := repo.LockBatch(ctx, 10, "new-worker", time.Hour)
			require.NoError(t, err)
			require.Len(t, reclaimed, 1)
			assert.Equal(t, id, reclaimed[0].ID)
			require.NotNil(t, reclaimed[0].LockedBy)
			assert.Equal(t, "new-worker", *reclaimed[0].LockedBy)
			require.ErrorIs(t,
				repo.MarkSuccess(ctx, id, "old-worker", first[0].Revision, time.Now().UTC()),
				platformoutbox.ErrLeaseLost,
				"the stale worker must not ACK after its lease was reclaimed",
			)
			// A stale owner cannot move the event to dead letter after takeover.
			err = repo.MarkDead(ctx, id, "old-worker", first[0].Revision, "stale", time.Now().UTC())
			require.ErrorIs(t, err, platformoutbox.ErrLeaseLost)
			var deadLetters int
			require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_dead_letters WHERE id = ?`, id).Scan(&deadLetters))
			assert.Zero(t, deadLetters, "stale dead-letter insert must roll back")
			require.NoError(t, repo.MarkSuccess(ctx, id, "new-worker", reclaimed[0].Revision, time.Now().UTC()))
		})
	}
}
