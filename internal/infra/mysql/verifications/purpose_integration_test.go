package verifications

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/stretchr/testify/require"
)

func TestCreateAndReadPurposeUser_RealDB(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is required")
	}
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify")

	orgID, userID := uuid.NewString(), uuid.NewString()
	_, err = db.ExecContext(ctx, "INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')", orgID, "purpose-"+orgID[:8], "Purpose Verify")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO users (id, organization_id, username) VALUES (?, ?, ?)", userID, orgID, "purpose-"+userID[:8])
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM verifications WHERE organization_id = ?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM users WHERE organization_id = ?", orgID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id = ?", orgID)
	})

	now := time.Now().UTC().Truncate(time.Microsecond)
	repo := NewRepository(db)
	for _, tc := range []struct {
		name    string
		purpose string
		userID  string
	}{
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
