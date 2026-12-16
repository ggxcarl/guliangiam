//go:build integration

package verifications

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestLegacyEmptyScopeConsume_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real embedded UoW evidence")
	}
	t.Setenv("ENCRYPTION_KEY_CURRENT", "BX1Ab1Jz6cRDESuWCleZWGRv7RHQRAf0sqikOVcVzkg=")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	_, err = tx.Exec(ctx, `SELECT set_config('app.current_role', 'super_admin', true), set_config('app.current_organization_id', '', true)`)
	require.NoError(t, err)
	orgID, id := uuid.NewString(), uuid.NewString()
	recipient := "legacy-empty-" + id[:8] + "@example.test"
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1, $2, 'Legacy Empty Scope Verify')`, orgID, "legacy-"+id[:8])
	require.NoError(t, err)
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.verifications
		(id, organization_id, type, purpose, recipient, code, status, expires_at, created_at)
		VALUES ($1, $2, 'email', 'general', $3, '246810', 'pending', $4, $5)`, id, orgID, recipient, now.Add(10*time.Minute), now)
	require.NoError(t, err)

	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, postgresuow.New(tx))
	svc.pepper = func() ([]byte, error) { return []byte("isolated-legacy-test-pepper"), nil }
	require.NoError(t, svc.ConsumeVerificationCode(ctx, VerificationTypeEmail, recipient, "246810"))
	require.Error(t, svc.ConsumeVerificationCode(ctx, VerificationTypeEmail, recipient, "246810"),
		"a consumed legacy code must not be redeemable twice")
	var status string
	require.NoError(t, tx.QueryRow(ctx, `SELECT status FROM guliangiam.verifications WHERE id = $1`, id).Scan(&status))
	require.Equal(t, "consumed", status)
}
