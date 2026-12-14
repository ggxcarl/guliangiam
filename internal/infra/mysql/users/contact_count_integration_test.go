package users

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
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
