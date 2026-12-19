package users

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
)

func TestCreateUserProfileOrganization_RealMySQL(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	orgID := uuid.NewString()
	userID := uuid.NewString()
	_, err := db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Email Repo', 'active')`, orgID, "repo-"+orgID[:8])
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	now := time.Now()
	repo := NewRepository(db)
	err = repo.Create(ctx, &domain.User{
		ID: userID, OrganizationID: orgID, Username: "repo-" + userID[:8], UserType: "human", Status: "active",
		CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: userID, Email: "Repo-" + userID[:8] + "@Example.test", Properties: map[string]any{}},
		Credentials: domain.UserCredentials{UserID: userID, PasswordHash: "test-hash", PasswordAlgo: "argon2id"},
	})
	require.NoError(t, err)
	var storedOrg, storedEmail string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT organization_id, email FROM user_profiles WHERE user_id = ?`, userID).Scan(&storedOrg, &storedEmail))
	require.Equal(t, orgID, storedOrg)
	require.Equal(t, "repo-"+userID[:8]+"@example.test", storedEmail)
}
