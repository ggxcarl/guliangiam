package users

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
)

// TestContactLockSerializesProfileWrites_RealDB verifies the PG half of the
// contact race contract under the non-superuser application role when
// CONTACT_LOCK_PG_APP_DSN is supplied. The fixture DSN owns isolated rows; the
// app DSN proves the runtime SQL and RLS behavior.
func TestContactLockSerializesProfileWrites_RealDB(t *testing.T) {
	fixtureDSN := strings.TrimSpace(os.Getenv("CONTACT_LOCK_PG_FIXTURE_DSN"))
	appDSN := strings.TrimSpace(os.Getenv("CONTACT_LOCK_PG_APP_DSN"))
	if fixtureDSN == "" || appDSN == "" {
		t.Skip("CONTACT_LOCK_PG_FIXTURE_DSN/APP_DSN required for real PG contact lock evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	fixture, err := pgxpool.New(ctx, fixtureDSN)
	require.NoError(t, err)
	defer fixture.Close()
	app, err := pgxpool.New(ctx, appDSN)
	require.NoError(t, err)
	defer app.Close()
	var database string
	require.NoError(t, fixture.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID := uuid.NewString()
	userID := uuid.NewString()
	phone := "+86136" + strings.ReplaceAll(orgID, "-", "")[:8]
	_, err = fixture.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status)
		VALUES ($1, $2, 'Contact Lock PG Verify', 'active')`, orgID, "lock-"+orgID[:8])
	require.NoError(t, err)
	_, err = fixture.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username)
		VALUES ($1, $2, $3)`, userID, orgID, "lock-"+userID[:8])
	require.NoError(t, err)
	_, err = fixture.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, phone)
		VALUES ($1, $2, $3)`, userID, "lock-"+orgID[:8]+"@example.test", phone)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = fixture.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = fixture.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})

	// The runtime sets the tenant GUC on every pooled connection. Set it on both
	// the lock transaction and the writer pool connection used by UpdateProfile
	// so RLS sees the fixture organization exactly as in HTTP flows.
	_, err = app.Exec(ctx, `SELECT guliangiam.set_tenant_context($1::uuid, 'member')`, orgID)
	require.NoError(t, err)
	tx, err := app.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT guliangiam.set_tenant_context($1::uuid, 'member')`, orgID)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	txRepo := NewRepository(tx)
	require.NoError(t, txRepo.LockContactMutations(ctx, orgID))

	writerDone := make(chan error, 1)
	go func() {
		conn, connErr := app.Acquire(ctx)
		if connErr != nil {
			writerDone <- connErr
			return
		}
		defer conn.Release()
		tx, txErr := conn.Begin(ctx)
		if txErr != nil {
			writerDone <- txErr
			return
		}
		if _, txErr = tx.Exec(ctx, `SELECT guliangiam.set_tenant_context($1::uuid, 'member')`, orgID); txErr != nil {
			_ = tx.Rollback(ctx)
			writerDone <- txErr
			return
		}
		updateErr := NewRepository(tx).UpdateProfile(ctx, &userdomain.UserProfile{
			UserID: userID, DisplayName: "locked-writer",
			Email: "lock-" + orgID[:8] + "@example.test", Phone: phone,
			Properties: map[string]any{},
		})
		if updateErr != nil {
			_ = tx.Rollback(ctx)
			writerDone <- updateErr
			return
		}
		writerDone <- tx.Commit(ctx)
	}()
	select {
	case err := <-writerDone:
		require.FailNow(t, "profile write completed while contact lock was held", "err=%v", err)
	case <-time.After(150 * time.Millisecond):
	}
	require.NoError(t, tx.Commit(ctx))
	select {
	case err := <-writerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("profile write did not resume after contact lock release")
	}
}
