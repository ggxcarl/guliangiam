package users

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestAdminFlagGuardConcurrentDemotions_RealDB isolates the MySQL last-admin
// algorithm from HTTP/Casbin. Two READ COMMITTED transactions lock the same
// organization, count active administrators with FOR UPDATE and demote one
// row each. Exactly one commit may succeed; the other must observe count=1 and
// roll back before its update.
func TestAdminFlagGuardConcurrentDemotions_RealDB(t *testing.T) {
	db := openIntegrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	orgID := uuid.NewString()
	firstID, secondID := uuid.NewString(), uuid.NewString()
	_, err := db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')`,
		orgID, "admin-race-"+orgID[:8], "Admin Race Verify")
	require.NoError(t, err)
	for _, id := range []string{firstID, secondID} {
		_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, status, is_admin, revision)
			VALUES (?, ?, ?, 'active', true, 1)`, id, orgID, "admin-race-"+id[:8])
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	type outcome struct {
		id    string
		count int64
		err   error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	var wg sync.WaitGroup
	for _, id := range []string{firstID, secondID} {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
			if err != nil {
				results <- outcome{id: id, err: err}
				return
			}
			defer func() { _ = tx.Rollback() }()
			repo := NewRepository(tx)
			if err := repo.LockAdminFlagMutations(ctx, orgID); err != nil {
				results <- outcome{id: id, err: err}
				return
			}
			count, err := repo.CountActiveAdmins(ctx, orgID)
			if err != nil {
				results <- outcome{id: id, err: err}
				return
			}
			if count <= 1 {
				results <- outcome{id: id, count: count, err: errLastAdminRaceRejected}
				return
			}
			_, err = tx.ExecContext(ctx, `UPDATE users SET is_admin = false, revision = revision + 1 WHERE id = ? AND organization_id = ?`, id, orgID)
			if err == nil {
				err = tx.Commit()
			}
			results <- outcome{id: id, count: count, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	committed, rejected := 0, 0
	for result := range results {
		t.Logf("admin race user=%s count=%d err=%v", result.id, result.count, result.err)
		switch {
		case result.err == nil:
			committed++
		case errors.Is(result.err, errLastAdminRaceRejected):
			rejected++
		default:
			t.Fatalf("unexpected transaction error for %s: %v", result.id, result.err)
		}
	}
	require.Equal(t, 1, committed)
	require.Equal(t, 1, rejected)
	remaining, err := NewRepository(db).CountActiveAdmins(ctx, orgID)
	require.NoError(t, err)
	require.Equal(t, int64(1), remaining)
}

var errLastAdminRaceRejected = errors.New("last active administrator rejected")
