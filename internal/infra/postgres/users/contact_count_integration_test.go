//go:build integration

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
)

func TestLoginContactCounts_RealDB(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()

	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID := uuid.NewString()
	sharedEmail := "shared-" + orgID[:8] + "@example.test"
	sharedPhone := "+86139" + strings.ReplaceAll(orgID, "-", "")[:8]
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1, $2, $3)`, orgID, "count-"+orgID[:8], "Contact Count Verify")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})

	for i := 0; i < 2; i++ {
		userID := uuid.NewString()
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1, $2, $3)`, userID, orgID, "shared-"+userID[:8])
		require.NoError(t, err)
		email := sharedEmail
		if i == 1 {
			// The active unique index is case-sensitive; mixed case is the
			// historical duplicate path tracked by OPEN-API-109.
			email = strings.ToUpper(sharedEmail)
		}
		_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, phone) VALUES ($1, $2, $3)`, userID, email, sharedPhone)
		require.NoError(t, err)
	}
	// Equivalent local/E.164 spellings on separate accounts must be counted
	// together, not treated as two independent unique matches.
	variantID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1, $2, $3)`, variantID, orgID, "variant-"+variantID[:8])
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, phone) VALUES ($1, $2, $3)`, variantID, "variant-"+variantID[:8]+"@example.test", "139"+strings.ReplaceAll(orgID, "-", "")[:8])
	require.NoError(t, err)

	uniqueID := uuid.NewString()
	uniqueEmail := "unique-" + uniqueID[:8] + "@example.test"
	uniquePhone := "+86138" + strings.ReplaceAll(uniqueID, "-", "")[:8]
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1, $2, $3)`, uniqueID, orgID, "unique-"+uniqueID[:8])
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, phone) VALUES ($1, $2, $3)`, uniqueID, uniqueEmail, uniquePhone)
	require.NoError(t, err)

	repo := NewRepository(pool)
	emailCount, err := repo.CountLoginEmailUsers(ctx, orgID, strings.ToUpper(sharedEmail))
	require.NoError(t, err)
	require.Equal(t, int64(2), emailCount)
	phoneCount, err := repo.CountLoginPhoneUsers(ctx, orgID, []string{sharedPhone, "139" + strings.ReplaceAll(orgID, "-", "")[:8]})
	require.NoError(t, err)
	require.Equal(t, int64(3), phoneCount, "two E.164 rows and one local-spelling row are three distinct users")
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
