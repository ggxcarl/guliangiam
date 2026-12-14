//go:build integration

package verifications

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestCreateAndReadPurposeUser_RealDB(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify")
	orgID, userID := uuid.NewString(), uuid.NewString()
	_, err = pool.Exec(ctx, "INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1, $2, $3)", orgID, "purpose-"+orgID[:8], "Purpose Verify")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1, $2, $3)", userID, orgID, "purpose-"+userID[:8])
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.verifications WHERE organization_id=$1", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.users WHERE organization_id=$1", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.organizations WHERE id=$1", orgID)
	})

	now := time.Now().UTC()
	repo := NewRepository(pool)
	for _, tc := range []struct{ name, purpose, userID string }{
		{name: "bound", purpose: domain.PurposeContactVerification, userID: userID},
		{name: "anonymous", purpose: domain.PurposeLogin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.NewString()
			recipient := tc.name + "-" + id[:8] + "@example.test"
			created := &domain.Verification{ID: id, OrganizationID: orgID, Type: "email", Purpose: tc.purpose, UserID: tc.userID, Recipient: recipient, Code: "hash", Status: "pending", ExpiresAt: now.Add(time.Hour), CreatedAt: now}
			require.NoError(t, repo.Create(ctx, created))
			got, err := repo.GetByID(ctx, id)
			require.NoError(t, err)
			require.Equal(t, tc.purpose, got.Purpose)
			require.Equal(t, tc.userID, got.UserID)
			active, err := repo.GetActiveByRecipientAndCode(ctx, orgID, recipient, "hash", "email")
			require.NoError(t, err)
			require.Equal(t, tc.purpose, active.Purpose)
			require.Equal(t, tc.userID, active.UserID)
		})
	}
}
