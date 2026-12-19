//go:build integration

package users

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/testutil"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// TestUserContactVerification_RealRLS exercises the guarded single-channel
// UPDATE with a non-superuser role and the ordinary tenant GUC. It creates and
// removes only its own organization/user; the database must be an isolated
// integration/verify database because the package's legacy test setup replays
// V1 and truncates tables.
func TestUserContactVerification_RealRLS(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL contact verification evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.Contains(database, "verify")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_integration or *_verify database", database)
	}
	var superuser, bypassRLS bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&superuser, &bypassRLS))
	if superuser || bypassRLS {
		t.Fatal("contact RLS evidence requires a non-superuser, non-BYPASSRLS role")
	}

	orgID, userID := uuid.NewString(), uuid.NewString()
	email := "Contact-" + userID[:8] + "@Example.test"
	phone := "+86139" + userID[:8]
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	_, err = tx.Exec(ctx, "SELECT set_config('app.current_organization_id', $1, true)", orgID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1, $2, $3)`, orgID, "contact-"+userID[:8], "Contact Verify")
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1, $2, $3)`, userID, orgID, "contact-"+userID[:8])
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, email_verified, phone, phone_verified) VALUES ($1, $2, FALSE, $3, TRUE)`, userID, email, phone)
	require.NoError(t, err)

	repo := NewRepository(tx)
	require.NoError(t, repo.MarkContactVerifiedForOrganization(ctx, userID, orgID, "email", strings.ToLower(email)))
	var emailVerified, phoneVerified bool
	require.NoError(t, tx.QueryRow(ctx, `SELECT email_verified, phone_verified FROM guliangiam.user_profiles WHERE user_id = $1`, userID).Scan(&emailVerified, &phoneVerified))
	require.True(t, emailVerified)
	require.True(t, phoneVerified, "email verification must preserve the other channel")

	err = repo.MarkContactVerifiedForOrganization(ctx, userID, orgID, "email", "stale-"+email)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)

	otherOrg := uuid.NewString()
	err = repo.MarkContactVerifiedForOrganization(ctx, userID, otherOrg, "email", email)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestUserProfileLegacyValues_RealPGRoundTrip(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL legacy profile evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.Contains(database, "verify")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_integration or *_verify database", database)
	}

	orgID, userID := uuid.NewString(), uuid.NewString()
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	_, err = tx.Exec(ctx, "SELECT set_config('app.current_organization_id', $1, true)", orgID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1,$2,'Legacy Profile Verify')`, orgID, "legacy-"+userID[:8])
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username) VALUES ($1,$2,$3)`, userID, orgID, "legacy-"+userID[:8])
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO guliangiam.user_profiles
		(user_id, display_name, country_code, birthday, bio, properties)
		VALUES ($1,'Legacy User','+86','1988-02-29','before','{}'::jsonb)`, userID)
	require.NoError(t, err)

	repo := NewRepository(tx)
	before, err := repo.GetByIDForOrganization(ctx, userID, orgID)
	require.NoError(t, err)
	require.Equal(t, "+86", before.Profile.CountryCode)
	require.Equal(t, "1988-02-29", before.Profile.Birthday)

	var revisionBefore int64
	require.NoError(t, tx.QueryRow(ctx,
		`SELECT revision FROM guliangiam.user_profiles WHERE user_id = $1`, userID).Scan(&revisionBefore))

	before.Profile.Bio = "after unrelated edit"
	require.NoError(t, repo.UpdateProfile(ctx, &before.Profile))

	var revisionAfter int64
	require.NoError(t, tx.QueryRow(ctx,
		`SELECT revision FROM guliangiam.user_profiles WHERE user_id = $1`, userID).Scan(&revisionAfter))
	require.Equal(t, revisionBefore+1, revisionAfter, "DATA-014: profile upsert must advance revision")

	after, err := repo.GetByIDForOrganization(ctx, userID, orgID)
	require.NoError(t, err)
	require.Equal(t, "+86", after.Profile.CountryCode, "unchanged legacy country must survive a full profile upsert")
	require.Equal(t, "1988-02-29", after.Profile.Birthday, "valid historical DATE must round-trip exactly")
	require.Equal(t, "after unrelated edit", after.Profile.Bio)
}

func TestCreateUserPersistsIdentitiesAtomically_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL user-identity atomicity evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.Contains(database, "verify")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_integration or *_verify database", database)
	}

	orgID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1, $2, 'Identity Atomicity Verify')`, orgID, "identity-"+orgID[:8])
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})

	providerID := uuid.NewString()
	subject := "external-" + uuid.NewString()[:12]
	firstUserID := uuid.NewString()
	now := time.Now().UTC()
	repo := NewRepository(pool)
	first := &domain.User{
		ID: firstUserID, OrganizationID: orgID, Username: "identity-" + firstUserID[:8],
		UserType: "normal", Status: "active", CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: firstUserID, Email: "first-" + firstUserID[:8] + "@example.test"},
		Identities: []domain.UserIdentity{{
			ProviderID: providerID, IdentityType: "social", Subject: subject,
			ProfileSnapshot: map[string]any{},
		}},
	}
	require.NoError(t, repo.Create(ctx, first))
	require.Equal(t, firstUserID, first.Identities[0].UserID, "Create must backfill the aggregate owner")
	require.NotEmpty(t, first.Identities[0].ID)
	require.False(t, first.Identities[0].LinkedAt.IsZero())
	var identityCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE user_id = $1`, firstUserID).Scan(&identityCount))
	require.Equal(t, 1, identityCount)

	secondUserID := uuid.NewString()
	second := &domain.User{
		ID: secondUserID, OrganizationID: orgID, Username: "identity-" + secondUserID[:8],
		UserType: "normal", Status: "active", CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: secondUserID, Email: "second-" + secondUserID[:8] + "@example.test"},
		Identities: []domain.UserIdentity{{
			ProviderID: providerID, IdentityType: "social", Subject: subject,
			ProfileSnapshot: map[string]any{},
		}},
	}
	err = repo.Create(ctx, second)
	require.Error(t, err, "duplicate provider subject must reject the whole aggregate")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeConflict, appErr.Code)
	require.Equal(t, "identity_conflict", appErr.Meta["reason"])
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.users WHERE id = $1`, secondUserID).Scan(&identityCount))
	require.Zero(t, identityCount, "user row must roll back when its identity insert fails")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_profiles WHERE user_id = $1`, secondUserID).Scan(&identityCount))
	require.Zero(t, identityCount, "profile row must roll back with the failed identity")

	duplicateUsernameID := uuid.NewString()
	err = repo.Create(ctx, &domain.User{
		ID: duplicateUsernameID, OrganizationID: orgID, Username: first.Username,
		UserType: "normal", Status: "active", CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: duplicateUsernameID, Email: "third-" + duplicateUsernameID[:8] + "@example.test"},
	})
	require.Error(t, err)
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeConflict, appErr.Code)
	require.Equal(t, "username_conflict", appErr.Meta["reason"])
	require.NotContains(t, appErr.Message, "uq_users_org_username_active")
}

func TestCreateSoftDeletedUserPersistsDeletedAt_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL soft-delete evidence")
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
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1, $2, 'Soft Delete Verify')`, orgID, "deleted-"+orgID[:8])
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})
	userID := uuid.NewString()
	now := time.Now().UTC()
	repo := NewRepository(pool)
	require.NoError(t, repo.Create(ctx, &domain.User{
		ID: userID, OrganizationID: orgID, Username: "deleted-" + userID[:8],
		UserType: "normal", Status: "active", IsDeleted: true, IsForbidden: true,
		DeletedAt: &now, CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: userID},
	}))
	var deletedAt *time.Time
	var isDeleted bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT deleted_at, is_deleted FROM guliangiam.users WHERE id = $1`, userID).Scan(&deletedAt, &isDeleted))
	require.NotNil(t, deletedAt)
	require.True(t, isDeleted)
	_, err = repo.GetByIDForOrganization(ctx, userID, orgID)
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestUserRepository_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx := context.Background()
	tc := testutil.SetupPostgres(ctx, t)
	defer tc.Cleanup(ctx)

	pool := tc.ConnectPool(ctx, t)
	repo := NewRepository(pool)

	now := time.Now()
	orgID := "01900000-0000-7000-8000-000000000200"

	t.Run("CreateAndGetByID", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:              "01900000-0000-7000-8000-000000000001",
			OrganizationID:  orgID,
			Username:        "testuser",
			UserType:        "normal",
			Status:          "active",
			IsAdmin:         false,
			IsForbidden:     false,
			IsOnline:        false,
			Balance:         0,
			BalanceCurrency: "USD",
			CreatedAt:       now,
			UpdatedAt:       now,
			Revision:        1,
		}

		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		got, err := repo.GetByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if got.ID != user.ID {
			t.Errorf("got.ID = %q, want %q", got.ID, user.ID)
		}
		if got.Username != user.Username {
			t.Errorf("got.Username = %q, want %q", got.Username, user.Username)
		}
		if got.OrganizationID != user.OrganizationID {
			t.Errorf("got.OrganizationID = %q, want %q", got.OrganizationID, user.OrganizationID)
		}
		if got.Status != user.Status {
			t.Errorf("got.Status = %q, want %q", got.Status, user.Status)
		}
	})

	t.Run("GetByUsername", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000002",
			OrganizationID: orgID,
			Username:       "uniqueuser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		got, err := repo.GetByUsername(ctx, orgID, "uniqueuser")
		if err != nil {
			t.Fatalf("GetByUsername() error = %v", err)
		}
		if got.ID != user.ID {
			t.Errorf("got.ID = %q, want %q", got.ID, user.ID)
		}
	})

	t.Run("GetByID_NotFound", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		_, err := repo.GetByID(ctx, "01900000-0000-7000-8000-999999999999")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		appErr, ok := err.(*apperrors.Error)
		if !ok || appErr.Code != apperrors.CodeNotFound {
			t.Errorf("error = %v, want not_found", err)
		}
	})

	t.Run("List", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		for i, username := range []string{"user-a", "user-b", "user-c"} {
			user := &domain.User{
				ID:             "01900000-0000-7000-8000-00000000001" + string(rune('0'+i)),
				OrganizationID: orgID,
				Username:       username,
				UserType:       "normal",
				Status:         "active",
				CreatedAt:      now,
				UpdatedAt:      now,
				Revision:       1,
			}
			if err := repo.Create(ctx, user); err != nil {
				t.Fatalf("Create(%d) error = %v", i, err)
			}
		}

		items, total, err := repo.List(ctx, domain.ListQuery{
			Page:           1,
			PageSize:       10,
			OrganizationID: orgID,
		})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if total != 3 {
			t.Errorf("total = %d, want 3", total)
		}
		if len(items) != 3 {
			t.Errorf("len(items) = %d, want 3", len(items))
		}
	})

	t.Run("Update", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000003",
			OrganizationID: orgID,
			Username:       "updateuser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		user.Status = "disabled"
		user.IsAdmin = true
		user.UpdatedAt = now.Add(time.Minute)
		user.Revision++
		if err := repo.Update(ctx, user); err != nil {
			t.Fatalf("Update() error = %v", err)
		}

		got, err := repo.GetByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if got.Status != "disabled" {
			t.Errorf("got.Status = %q, want %q", got.Status, "disabled")
		}
		if !got.IsAdmin {
			t.Error("got.IsAdmin = false, want true")
		}
		if got.Revision != 2 {
			t.Errorf("got.Revision = %d, want 2", got.Revision)
		}
	})

	t.Run("Update_RevisionConflict", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000003",
			OrganizationID: orgID,
			Username:       "conflictuser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		// The app increments Revision before calling Update; the SQL guard is
		// therefore the revision loaded from the row (Revision-1).
		user.Revision++
		user.Status = "disabled"
		if err := repo.Update(ctx, user); err != nil {
			t.Fatalf("first Update() error = %v", err)
		}

		// Reuse the now-stale pre-update expected revision. The row is visible,
		// so this must be 412 with the database's current revision.
		user.Revision = 2
		user.Status = "banned"
		err := repo.Update(ctx, user)
		var appErr *apperrors.Error
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodePreconditionFailed {
			t.Fatalf("error = %v, want precondition failed", err)
		}
		if appErr.Meta["revision"] != int64(2) {
			t.Errorf("Meta.revision = %v, want 2", appErr.Meta["revision"])
		}
	})

	t.Run("UpdateProfile", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000004",
			OrganizationID: orgID,
			Username:       "profileuser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		profile := &domain.UserProfile{
			UserID:      user.ID,
			DisplayName: "Test User",
			Email:       "test@example.com",
			Phone:       "+8613800138000",
		}
		if err := repo.UpdateProfile(ctx, profile); err != nil {
			t.Fatalf("UpdateProfile() error = %v", err)
		}

		got, err := repo.GetByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if got.Profile.DisplayName != "Test User" {
			t.Errorf("got.Profile.DisplayName = %q, want %q", got.Profile.DisplayName, "Test User")
		}
		if got.Profile.Email != "test@example.com" {
			t.Errorf("got.Profile.Email = %q, want %q", got.Profile.Email, "test@example.com")
		}
	})

	t.Run("UpdateCredentials", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000005",
			OrganizationID: orgID,
			Username:       "creduser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		cred := &domain.UserCredentials{
			UserID:            user.ID,
			HasPassword:       true,
			PasswordHash:      "$argon2id$v=19$m=65536,t=3,p=4$hash",
			PasswordAlgo:      "argon2id",
			PasswordUpdatedAt: &now,
		}
		if err := repo.UpdateCredentials(ctx, cred); err != nil {
			t.Fatalf("UpdateCredentials() error = %v", err)
		}

		got, err := repo.GetByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if !got.Credentials.HasPassword {
			t.Error("got.Credentials.HasPassword = false, want true")
		}
		if got.Credentials.PasswordAlgo != "argon2id" {
			t.Errorf("got.Credentials.PasswordAlgo = %q, want %q", got.Credentials.PasswordAlgo, "argon2id")
		}
		// The batched aggregate read must consume the previous-secret
		// columns too; a column/scan mismatch fails the whole GetByID.
		if got.Credentials.AccessSecretHashPrev != "" || got.Credentials.AccessSecretPrevExpiresAt != nil {
			t.Errorf("empty previous access secret must round-trip as empty, got %+v", got.Credentials)
		}
	})

	t.Run("Delete_SoftDelete", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000006",
			OrganizationID: orgID,
			Username:       "deleteuser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		if err := repo.Delete(ctx, user.ID, orgID); err != nil {
			t.Fatalf("Delete() error = %v", err)
		}

		// Soft-deleted user should not be found by GetByID
		_, err := repo.GetByID(ctx, user.ID)
		if err == nil {
			t.Fatal("expected error after soft delete, got nil")
		}
		appErr, ok := err.(*apperrors.Error)
		if !ok || appErr.Code != apperrors.CodeNotFound {
			t.Errorf("error = %v, want not_found", err)
		}
	})

	t.Run("LivenessProjectionTracksAdmissionState", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}
		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000009",
			OrganizationID: orgID,
			Username:       "livenessuser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		live, err := repo.GetLivenessByIDForOrganization(ctx, user.ID, orgID)
		if err != nil {
			t.Fatalf("GetLivenessByIDForOrganization() error = %v", err)
		}
		if !live.CanLogin() {
			t.Fatal("active liveness projection must allow login")
		}
		if _, err := repo.GetLivenessByIDForOrganization(ctx, user.ID, "01900000-0000-7000-8000-000000000299"); err == nil {
			t.Fatal("cross-organization liveness read must not succeed")
		}

		if _, err := pool.Exec(ctx, `UPDATE guliangiam.users SET status='disabled' WHERE id=$1::uuid`, user.ID); err != nil {
			t.Fatalf("disable user: %v", err)
		}
		live, err = repo.GetLivenessByIDForOrganization(ctx, user.ID, orgID)
		if err != nil {
			t.Fatalf("read disabled liveness: %v", err)
		}
		if live.Status != "disabled" || live.CanLogin() {
			t.Fatalf("disabled projection must reject login: %+v", live)
		}

		if _, err := pool.Exec(ctx, `UPDATE guliangiam.users SET status='active', is_forbidden=true WHERE id=$1::uuid`, user.ID); err != nil {
			t.Fatalf("forbid user: %v", err)
		}
		live, err = repo.GetLivenessByIDForOrganization(ctx, user.ID, orgID)
		if err != nil {
			t.Fatalf("read forbidden liveness: %v", err)
		}
		if !live.IsForbidden || live.CanLogin() {
			t.Fatalf("forbidden projection must reject login: %+v", live)
		}

		if _, err := pool.Exec(ctx, `UPDATE guliangiam.users SET is_forbidden=false, deleted_at=NOW() WHERE id=$1::uuid`, user.ID); err != nil {
			t.Fatalf("soft-delete user: %v", err)
		}
		live, err = repo.GetLivenessByIDForOrganization(ctx, user.ID, orgID)
		if err == nil {
			t.Fatalf("soft-deleted user must be absent from liveness read, got %+v", live)
		}
		deletedErr, deletedIsApp := err.(*apperrors.Error)
		if !deletedIsApp || deletedErr.Code != apperrors.CodeNotFound {
			t.Fatalf("deleted liveness error = %v, want not_found", err)
		}
	})

	t.Run("ReplaceIdentities", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000007",
			OrganizationID: orgID,
			Username:       "identityuser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		identities := []domain.UserIdentity{
			{
				ID:              "01900000-0000-7000-8000-000000000070",
				UserID:          user.ID,
				ProviderID:      "01900000-0000-7000-8000-000000000071",
				IdentityType:    "oauth",
				Subject:         "github-12345",
				ProviderAccount: "testuser",
				LinkedAt:        now,
			},
		}
		if err := repo.ReplaceIdentities(ctx, user.ID, identities); err != nil {
			t.Fatalf("ReplaceIdentities() error = %v", err)
		}

		got, err := repo.GetByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if len(got.Identities) != 1 {
			t.Fatalf("len(got.Identities) = %d, want 1", len(got.Identities))
		}
		if got.Identities[0].Subject != "github-12345" {
			t.Errorf("got.Identities[0].Subject = %q, want %q", got.Identities[0].Subject, "github-12345")
		}
	})

	t.Run("ReplaceMfaMethods", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		user := &domain.User{
			ID:             "01900000-0000-7000-8000-000000000008",
			OrganizationID: orgID,
			Username:       "mfauser",
			UserType:       "normal",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		methods := []domain.UserMfaMethod{
			{
				ID:          "01900000-0000-7000-8000-000000000080",
				UserID:      user.ID,
				MethodType:  "totp",
				Enabled:     true,
				Verified:    true,
				DisplayName: "Authenticator App",
			},
		}
		if err := repo.ReplaceMfaMethods(ctx, user.ID, methods); err != nil {
			t.Fatalf("ReplaceMfaMethods() error = %v", err)
		}

		got, err := repo.GetByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if len(got.MfaMethods) != 1 {
			t.Fatalf("len(got.MfaMethods) = %d, want 1", len(got.MfaMethods))
		}
		if got.MfaMethods[0].MethodType != "totp" {
			t.Errorf("got.MfaMethods[0].MethodType = %q, want %q", got.MfaMethods[0].MethodType, "totp")
		}
	})

	t.Run("Count", func(t *testing.T) {
		if err := testutil.TruncateAllAndSeedOrganization(ctx, pool); err != nil {
			t.Fatalf("truncate: %v", err)
		}

		for i := 0; i < 5; i++ {
			user := &domain.User{
				ID:             "01900000-0000-7000-8000-00000000009" + string(rune('0'+i)),
				OrganizationID: orgID,
				Username:       "countuser" + string(rune('0'+i)),
				UserType:       "normal",
				Status:         "active",
				CreatedAt:      now,
				UpdatedAt:      now,
				Revision:       1,
			}
			if err := repo.Create(ctx, user); err != nil {
				t.Fatalf("Create(%d) error = %v", i, err)
			}
		}

		count, err := repo.Count(ctx, orgID)
		if err != nil {
			t.Fatalf("Count() error = %v", err)
		}
		if count != 5 {
			t.Errorf("count = %d, want 5", count)
		}
	})
}
