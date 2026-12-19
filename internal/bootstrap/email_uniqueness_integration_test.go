package bootstrap

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	mysqlusers "github.com/guliangiam/guliangiam/internal/infra/mysql/users"
	pguow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	pgusers "github.com/guliangiam/guliangiam/internal/infra/postgres/users"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

func TestEmailOrganizationUniquenessRealDB_PG(t *testing.T) {
	db, _ := openRoleVerifyPG(t)
	runEmailOrganizationUniquenessRealDB(t, db)
}

func TestEmailOrganizationUniquenessRealDB_MySQL(t *testing.T) {
	db, _ := openRoleVerifyMySQL(t)
	runEmailOrganizationUniquenessRealDB(t, db)
}

func runEmailOrganizationUniquenessRealDB(t *testing.T, db roleVerifyDB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	orgA := uuid.NewString()
	orgB := uuid.NewString()
	userA1 := uuid.NewString()
	userA2 := uuid.NewString()
	userB1 := uuid.NewString()
	userA3 := uuid.NewString()
	for _, org := range []struct {
		id   string
		slug string
	}{{orgA, "email-a-" + suffix}, {orgB, "email-b-" + suffix}} {
		require.NoError(t, db.Exec(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Email Unique Verify', 'active')`, org.id, org.slug))
	}
	for _, user := range []struct{ id, org, name string }{
		{userA1, orgA, "a1-" + suffix}, {userA2, orgA, "a2-" + suffix}, {userB1, orgB, "b1-" + suffix}, {userA3, orgA, "a3-" + suffix},
	} {
		require.NoError(t, db.Exec(ctx, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, user.id, user.org, user.name))
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		_ = db.Exec(cleanupCtx, `DELETE FROM organizations WHERE id IN (?, ?)`, orgA, orgB)
	})

	email := "Shared-" + suffix + "@Example.test"
	// Omit organization_id exactly like immutable legacy seed statements.
	require.NoError(t, db.Exec(ctx, `INSERT INTO user_profiles (user_id, email) VALUES (?, ?)`, userA1, email))
	resolvedOrg, err := db.scanText(ctx, db.normalize(`SELECT organization_id FROM user_profiles WHERE user_id = ?`), userA1)
	require.NoError(t, err)
	require.Equal(t, orgA, resolvedOrg, "database trigger must derive the tenant anchor")

	// Same organization + case-folded duplicate must violate the unique index.
	err = db.Exec(ctx, `INSERT INTO user_profiles (user_id, organization_id, email) VALUES (?, ?, ?)`, userA2, orgA, strings.ToLower(email))
	require.Error(t, err, "same-org case-insensitive duplicate must violate the unique index")

	// Explicitly supplying another tenant for a different email is corrected
	// to the authoritative users.organization_id, not persisted as drift.
	otherEmail := "Drift-" + suffix + "@example.test"
	require.NoError(t, db.Exec(ctx, `INSERT INTO user_profiles (user_id, organization_id, email) VALUES (?, ?, ?)`, userA3, orgB, otherEmail))
	resolvedOrg, err = db.scanText(ctx, db.normalize(`SELECT organization_id FROM user_profiles WHERE user_id = ?`), userA3)
	require.NoError(t, err)
	require.Equal(t, orgA, resolvedOrg)

	// The same email in another organization remains allowed.
	require.NoError(t, db.Exec(ctx, `INSERT INTO user_profiles (user_id, organization_id, email) VALUES (?, ?, ?)`, userB1, orgB, email))
	count, err := db.scanInt(ctx, db.normalize(`SELECT COUNT(*) FROM user_profiles WHERE user_id IN (?, ?)`), userA1, userB1)
	require.NoError(t, err)
	require.Equal(t, 2, count)

	// Login/recovery identifier resolution must stay inside the trusted org.
	// The same email in another organization is not a second local match.
	var resolvedA, resolvedB string
	switch db.driver {
	case "pg":
		repo := pgusers.NewRepository(db.pgPool)
		userA, lookupErr := repo.GetByLoginIdentifier(ctx, orgA, strings.ToUpper(email))
		require.NoError(t, lookupErr)
		resolvedA = userA.ID
		userB, lookupErr := repo.GetByLoginIdentifier(ctx, orgB, strings.ToLower(email))
		require.NoError(t, lookupErr)
		resolvedB = userB.ID
		_, lookupErr = repo.GetByLoginIdentifier(ctx, orgA, "b1-"+suffix)
		require.Error(t, lookupErr, "another organization's username must not resolve in org A")
	case "mysql":
		repo := mysqlusers.NewRepository(db.sqlDB)
		userA, lookupErr := repo.GetByLoginIdentifier(ctx, orgA, strings.ToUpper(email))
		require.NoError(t, lookupErr)
		resolvedA = userA.ID
		userB, lookupErr := repo.GetByLoginIdentifier(ctx, orgB, strings.ToLower(email))
		require.NoError(t, lookupErr)
		resolvedB = userB.ID
		_, lookupErr = repo.GetByLoginIdentifier(ctx, orgA, "b1-"+suffix)
		require.Error(t, lookupErr, "another organization's username must not resolve in org A")
	default:
		t.Fatalf("unsupported driver %q", db.driver)
	}
	require.Equal(t, userA1, resolvedA)
	require.Equal(t, userB1, resolvedB)

	// Social account linking uses the same exact, tenant-scoped contact
	// search after its ambiguity count.
	matches, total, err := userRepoForVerifyDB(db).List(ctx, userdomain.ListQuery{
		OrganizationID: orgA, Page: 1, PageSize: 100,
		SearchField: "email", SearchValue: strings.ToUpper(email),
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, matches, 1)
	require.Equal(t, userA1, matches[0].ID)

	t.Run("aggregate update before duplicate profile write rolls back", func(t *testing.T) {
		rollbackEmail := "rollback-" + suffix + "@example.test"
		require.NoError(t, db.Exec(ctx,
			`INSERT INTO user_profiles (user_id, organization_id, email, display_name) VALUES (?, ?, ?, ?)`,
			userA2, orgA, rollbackEmail, "original-"+suffix))
		original, err := userRepoForVerifyDB(db).GetByID(ctx, userA2)
		require.NoError(t, err)
		originalRevision := original.Revision
		originalDisplay := "original-" + suffix

		duplicateEmail := strings.ToUpper(email)
		var unit appuow.UnitOfWork
		switch db.driver {
		case "pg":
			unit = pguow.New(db.pgPool)
		case "mysql":
			unit = mysqluow.New(db.sqlDB)
		}
		txCtx := tenantctx.WithTenantScope(ctx, orgA, "", tenantctx.TenantFilterSystem)
		err = unit.WithinTransaction(txCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
			user, getErr := tx.Users().GetByID(ctx, userA2)
			require.NoError(t, getErr)
			user.Revision++
			user.Profile.DisplayName = "must-rollback"
			if updateErr := tx.Users().Update(ctx, user); updateErr != nil {
				return updateErr
			}
			user.Profile.Email = duplicateEmail
			return tx.Users().UpdateProfile(ctx, &user.Profile)
		})
		require.Error(t, err)

		storedDisplay, err := db.scanText(ctx, db.normalize(`SELECT display_name FROM user_profiles WHERE user_id = ?`), userA2)
		require.NoError(t, err)
		storedEmail, err := db.scanText(ctx, db.normalize(`SELECT email FROM user_profiles WHERE user_id = ?`), userA2)
		require.NoError(t, err)
		storedRevision, err := db.scanInt(ctx, db.normalize(`SELECT revision FROM users WHERE id = ?`), userA2)
		require.NoError(t, err)
		require.Equal(t, originalDisplay, storedDisplay)
		require.Equal(t, strings.ToLower(rollbackEmail), storedEmail)
		require.Equal(t, int(originalRevision), storedRevision)
	})
}

// verifyUserRepo is a small driver adapter that keeps the transaction test
// independent from the concrete repository constructors.
type verifyUserRepo interface {
	GetByID(context.Context, string) (*userdomain.User, error)
	UpdateProfile(context.Context, *userdomain.UserProfile) error
	List(context.Context, userdomain.ListQuery) ([]*userdomain.User, int64, error)
}

func userRepoForVerifyDB(db roleVerifyDB) verifyUserRepo {
	switch db.driver {
	case "pg":
		return pgusers.NewRepository(db.pgPool)
	default:
		return mysqlusers.NewRepository(db.sqlDB)
	}
}
