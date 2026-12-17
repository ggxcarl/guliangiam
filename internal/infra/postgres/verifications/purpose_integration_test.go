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
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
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

	t.Run("newer other purpose does not mask scoped active code", func(t *testing.T) {
		recipient := "shared-purpose-" + orgID[:8] + "@example.test"
		older := &domain.Verification{ID: uuid.NewString(), OrganizationID: orgID, Type: "email", Purpose: domain.PurposeContactVerification, UserID: userID, Recipient: recipient, Code: "older-hash", Status: "pending", ExpiresAt: now.Add(time.Hour), CreatedAt: now}
		newer := &domain.Verification{ID: uuid.NewString(), OrganizationID: orgID, Type: "email", Purpose: domain.PurposeContactBinding, UserID: userID, Recipient: recipient, Code: "newer-hash", Status: "pending", ExpiresAt: now.Add(time.Hour), CreatedAt: now.Add(time.Minute)}
		require.NoError(t, repo.Create(ctx, older))
		require.NoError(t, repo.Create(ctx, newer))
		got, err := repo.GetActiveByRecipientAndPurpose(ctx, orgID, recipient, "email", domain.PurposeContactVerification)
		require.NoError(t, err)
		require.Equal(t, older.ID, got.ID)
		_, err = repo.GetActiveByRecipientAndPurpose(ctx, orgID, recipient, "email", domain.PurposePasswordReset)
		require.Error(t, err)

		otherUserID := uuid.NewString()
		_, err = pool.Exec(ctx, "INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1, $2, $3)", otherUserID, orgID, "purpose-"+otherUserID[:8])
		require.NoError(t, err)
		sharedCodeRecipient := "same-code-" + orgID[:8] + "@example.test"
		target := &domain.Verification{ID: uuid.NewString(), OrganizationID: orgID, Type: "email", Purpose: domain.PurposeContactVerification, UserID: userID, Recipient: sharedCodeRecipient, Code: "same-hash", Status: "pending", ExpiresAt: now.Add(time.Hour), CreatedAt: now}
		other := &domain.Verification{ID: uuid.NewString(), OrganizationID: orgID, Type: "email", Purpose: domain.PurposeContactVerification, UserID: otherUserID, Recipient: sharedCodeRecipient, Code: "same-hash", Status: "pending", ExpiresAt: now.Add(time.Hour), CreatedAt: now.Add(time.Minute)}
		require.NoError(t, repo.Create(ctx, target))
		require.NoError(t, repo.Create(ctx, other))
		bound, boundErr := repo.GetActiveBoundByRecipientAndCode(ctx, orgID, sharedCodeRecipient, "same-hash", "email", domain.PurposeContactVerification, userID, "")
		require.NoError(t, boundErr)
		require.Equal(t, target.ID, bound.ID)
		_, boundErr = repo.GetActiveBoundByRecipientAndCode(ctx, orgID, sharedCodeRecipient, "same-hash", "email", domain.PurposeContactVerification, uuid.NewString(), "")
		require.Error(t, boundErr)

		// Anonymous signup/reset has no expected user, but may carry an explicit
		// application UUID. The empty user parameter must not be cast to uuid.
		_, boundErr = repo.GetActiveBoundByRecipientAndCode(ctx, orgID, sharedCodeRecipient, "same-hash", "email", domain.PurposeSignup, "", uuid.NewString())
		var appErr *apperrors.Error
		require.ErrorAs(t, boundErr, &appErr)
		require.Equal(t, apperrors.CodeNotFound, appErr.Code)
	})
}
