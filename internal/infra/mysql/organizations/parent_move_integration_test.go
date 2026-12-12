package organizations_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	apporganizations "github.com/guliangiam/guliangiam/internal/app/organizations"
	mysqlorganizations "github.com/guliangiam/guliangiam/internal/infra/mysql/organizations"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// TestParentMoveConcurrentSwapCannotCreateCycleMySQL drives two real app-level
// PATCH transactions. Both nodes initially share a root and each becomes the
// other's parent. The global transaction-scoped row lock makes the second
// validation observe the first commit and reject the would-be cycle.
func TestParentMoveConcurrentSwapCannotCreateCycleMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL parent-move concurrency evidence")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	require.NoError(t, err)
	if !strings.HasSuffix(cfg.DBName, "_verify") {
		t.Skipf("refusing parent-move test against %q; database name must end in _verify", cfg.DBName)
	}
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)

	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	db.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var currentDB string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&currentDB))
	require.Equal(t, cfg.DBName, currentDB)

	rootID := uuid.NewString()
	aID := uuid.NewString()
	bID := uuid.NewString()
	ids := []string{rootID, aID, bID}
	for index, id := range ids {
		parent := any(nil)
		if index > 0 {
			parent = rootID
		}
		_, err := db.ExecContext(ctx, `
INSERT INTO organizations (id, parent_id, slug, display_name, status, created_at, updated_at, revision)
VALUES (?, ?, ?, ?, 'active', NOW(6), NOW(6), 1)`,
			id, parent, "parent-move-"+id, "parent-move-"+id)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		// Children first: the self-referencing FK is RESTRICT.
		_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id IN (?, ?, ?)", aID, bID, rootID)
	})

	svc := apporganizations.NewService(clock.SystemClock{}, platformuuid.V7Generator{}, mysqluow.New(db))
	svc.PolicyInheritance = mysqlorganizations.NewRepository(db)
	move := func(ctx context.Context, id, newParent string) error {
		return svc.PatchOrganization(ctx, apporganizations.PatchOrganizationCommand{
			ID: id, ParentID: &newParent,
		})
	}
	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		errs[0] = move(ctx, aID, bID)
	}()
	go func() {
		defer wg.Done()
		<-start
		errs[1] = move(ctx, bID, aID)
	}()
	close(start)
	wg.Wait()

	successes := 0
	rejections := 0
	for _, moveErr := range errs {
		if moveErr == nil {
			successes++
			continue
		}
		appErr := apperrors.FromError(moveErr)
		require.Equal(t, apperrors.CodeUnprocessableEntity, appErr.Code, "cycle rejection: %v", moveErr)
		rejections++
	}
	require.Equal(t, 1, successes, "exactly one remount may commit")
	require.Equal(t, 1, rejections, "the stale second parent chain must be rejected")

	parents := make(map[string]string, 2)
	var parentA, parentB string
	require.NoError(t, db.QueryRowContext(ctx,
		"SELECT COALESCE(parent_id, '') FROM organizations WHERE id = ?", aID).Scan(&parentA))
	require.NoError(t, db.QueryRowContext(ctx,
		"SELECT COALESCE(parent_id, '') FROM organizations WHERE id = ?", bID).Scan(&parentB))
	parents[aID], parents[bID] = parentA, parentB
	require.False(t, parents[aID] == bID && parents[bID] == aID, "cycle committed: %#v", parents)
}
