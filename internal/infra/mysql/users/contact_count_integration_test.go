package users

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
)

func TestLoginContactCounts_RealDB(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID := uuid.NewString()
	sharedEmail := "shared-" + orgID[:8] + "@example.test"
	sharedPhone := "+86139" + strings.ReplaceAll(orgID, "-", "")[:8]
	_, err := db.ExecContext(ctx, "INSERT INTO `organizations` (id, slug, display_name, status) VALUES (?, ?, ?, 'active')", orgID, "count-"+orgID[:8], "Contact Count Verify")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM `users` WHERE organization_id = ?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM `organizations` WHERE id = ?", orgID)
	})

	for i := 0; i < 2; i++ {
		userID := uuid.NewString()
		_, err = db.ExecContext(ctx, "INSERT INTO `users` (id, organization_id, username) VALUES (?, ?, ?)", userID, orgID, "shared-"+userID[:8])
		require.NoError(t, err)
		email := sharedEmail
		if i == 1 {
			// MySQL's active unique index is case-insensitive; use a second
			// distinct mailbox while keeping the phone genuinely shared.
			email = "shared-two-" + orgID[:8] + "@example.test"
		}
		_, err = db.ExecContext(ctx, "INSERT INTO `user_profiles` (user_id, email, phone) VALUES (?, ?, ?)", userID, email, sharedPhone)
		require.NoError(t, err)
	}
	uniqueID := uuid.NewString()
	uniqueEmail := "unique-" + uniqueID[:8] + "@example.test"
	uniquePhone := "+86138" + strings.ReplaceAll(uniqueID, "-", "")[:8]
	_, err = db.ExecContext(ctx, "INSERT INTO `users` (id, organization_id, username) VALUES (?, ?, ?)", uniqueID, orgID, "unique-"+uniqueID[:8])
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO `user_profiles` (user_id, email, phone) VALUES (?, ?, ?)", uniqueID, uniqueEmail, uniquePhone)
	require.NoError(t, err)

	repo := NewRepository(db)
	emailCount, err := repo.CountLoginEmailUsers(ctx, orgID, strings.ToUpper(sharedEmail))
	require.NoError(t, err)
	require.Equal(t, int64(1), emailCount)
	phoneCount, err := repo.CountLoginPhoneUsers(ctx, orgID, []string{sharedPhone})
	require.NoError(t, err)
	require.Equal(t, int64(2), phoneCount)
	emailCount, err = repo.CountLoginEmailUsers(ctx, orgID, uniqueEmail)
	require.NoError(t, err)
	require.Equal(t, int64(1), emailCount)
	phoneCount, err = repo.CountLoginPhoneUsers(ctx, orgID, []string{uniquePhone})
	require.NoError(t, err)
	require.Equal(t, int64(1), phoneCount)
	otherOrg := uuid.NewString()
	emailCount, err = repo.CountLoginEmailUsers(ctx, otherOrg, sharedEmail)
	require.NoError(t, err)
	require.Zero(t, emailCount)
}

// TestContactLockCurrentReadSeesConcurrentBind reproduces the REPEATABLE READ
// race directly: the account-level transaction establishes its snapshot before
// a second transaction binds the same phone. After waiting for the organization
// lock, the count must be a current read and observe both accounts. The writer
// uses the same repository profile path as normal management/LDAP/JIT writes.
func TestContactLockCurrentReadSeesConcurrentBind(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	orgID := uuid.NewString()
	phone := "+86137" + strings.ReplaceAll(orgID, "-", "")[:8]
	firstID := uuid.NewString()
	secondID := uuid.NewString()
	_, err := db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')`,
		orgID, "lock-"+orgID[:8], "Contact Lock Verify")
	require.NoError(t, err)
	for _, id := range []string{firstID, secondID} {
		_, err = db.ExecContext(ctx, "INSERT INTO `users` (id, organization_id, username) VALUES (?, ?, ?)", id, orgID, "lock-"+id[:8])
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, "INSERT INTO `user_profiles` (user_id, email, phone) VALUES (?, ?, ?)", firstID, "lock-first-"+orgID[:8]+"@example.test", phone)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM `users` WHERE organization_id = ?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM `organizations` WHERE id = ?", orgID)
	})

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	txRepo := NewRepository(tx)
	// Establish the consistent-read snapshot BEFORE the competing commit.
	_, err = tx.ExecContext(ctx, "SELECT id FROM users WHERE id = ?", firstID)
	require.NoError(t, err)
	var snapshotCount int64
	require.NoError(t, tx.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT u.id) FROM users u JOIN user_profiles p ON p.user_id=u.id
		 WHERE u.organization_id=? AND u.deleted_at IS NULL AND p.phone IN (?)`, orgID, phone).Scan(&snapshotCount)) //nolint:gocritic // deliberate consistent snapshot before FOR UPDATE
	require.Equal(t, int64(1), snapshotCount)

	// The competing writer commits a duplicate without waiting for the first
	// transaction (which has not taken the contact lock yet).
	_, err = db.ExecContext(ctx, "INSERT INTO `user_profiles` (user_id, email, phone) VALUES (?, ?, ?)",
		secondID, "lock-second-"+orgID[:8]+"@example.test", phone)
	require.NoError(t, err)

	require.NoError(t, txRepo.LockContactMutations(ctx, orgID))
	belongs, err := txRepo.LoginContactBelongsToUser(ctx, orgID, firstID, "phone", phone, []string{phone})
	require.NoError(t, err)
	require.True(t, belongs)
	belongs, err = txRepo.LoginContactBelongsToUser(ctx, orgID, secondID, "phone", phone, []string{phone})
	require.NoError(t, err)
	require.True(t, belongs, "the competing bind is visible to the current-read ownership guard too")
	currentCount, err := txRepo.CountLoginPhoneUsers(ctx, orgID, []string{phone})
	require.NoError(t, err)
	require.Equal(t, int64(2), currentCount, "FOR UPDATE must read the competing committed row despite the earlier RR snapshot")

	// A normal profile write takes the same organization lock and therefore
	// cannot interleave between the ambiguity COUNT and the caller's terminal
	// proof write/commit.
	writerDone := make(chan error, 1)
	go func() {
		writerDone <- NewRepository(db).UpdateProfile(ctx, &userdomain.UserProfile{
			UserID: secondID, DisplayName: "locked-writer",
			Email: "lock-second-" + orgID[:8] + "@example.test", Phone: phone,
			Properties: map[string]any{},
		}) //nolint:govet // intentionally concurrent with the locked transaction
	}()
	select {
	case err := <-writerDone:
		require.FailNow(t, "profile write completed while the account-level transaction held the contact lock", "err=%v", err)
	case <-time.After(150 * time.Millisecond):
	}
	require.NoError(t, tx.Commit())
	select {
	case err := <-writerDone:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("profile write did not resume after the contact lock was released")
	}
}

func TestContactOwnershipGuardRejectsStaleRebind_RealDB(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	orgID := uuid.NewString()
	userID := uuid.NewString()
	oldPhone := "+86136" + strings.ReplaceAll(orgID, "-", "")[:8]
	newPhone := "+86135" + strings.ReplaceAll(orgID, "-", "")[:8]
	_, err := db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')`,
		orgID, "stale-"+orgID[:8], "Stale Contact Verify")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO `users` (id, organization_id, username) VALUES (?, ?, ?)", userID, orgID, "stale-"+userID[:8])
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO `user_profiles` (user_id, email, phone) VALUES (?, ?, ?)",
		userID, "stale-"+orgID[:8]+"@example.test", oldPhone)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM `users` WHERE organization_id = ?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM `organizations` WHERE id = ?", orgID)
	})

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	repo := NewRepository(tx)
	// Establish the snapshot before the competing rebind.
	_, err = tx.ExecContext(ctx, "SELECT id FROM users WHERE id = ?", userID)
	require.NoError(t, err)

	// A committed management/LDAP/JIT write replaces the account's phone after
	// login/reset loaded the old user aggregate.
	_, err = db.ExecContext(ctx, "UPDATE `user_profiles` SET phone = ? WHERE user_id = ?", newPhone, userID)
	require.NoError(t, err)

	require.NoError(t, repo.LockContactMutations(ctx, orgID))
	matches, err := repo.LoginContactBelongsToUser(ctx, orgID, userID, "phone", oldPhone, []string{oldPhone})
	require.NoError(t, err)
	require.False(t, matches, "a code for the pre-rebind phone must not authenticate/reset the rebound account")
	require.NoError(t, tx.Commit())
}
