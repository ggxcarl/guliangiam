package auth

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestSocialAutoRegisterIdentityAndConflict_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real social provisioning evidence")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID, suffix := uuid.NewString(), uuid.NewString()[:8]
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Social Provisioning Verify', 'active')`, orgID, "social-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	uow := mysqluow.New(db)
	svc := &Service{UUIDGenerator: platformuuid.V7Generator{}}
	org := &orgdomain.Organization{ID: orgID}
	providerID := uuid.NewString()
	firstInfo := &SocialUserInfo{ID: "social-success-" + suffix, Username: "social-" + suffix, Email: "social-" + suffix + "@example.test"}
	var firstUserID string
	require.NoError(t, uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		user, createErr := svc.autoRegisterSocialUser(txCtx, tx, org, providerID, "github", firstInfo, time.Now().UTC(), nil)
		if user != nil {
			firstUserID = user.ID
		}
		return createErr
	}))
	require.NotEmpty(t, firstUserID)
	var storedUserID string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT user_id FROM user_identities WHERE provider_id = ? AND subject = ?`, providerID, firstInfo.ID).Scan(&storedUserID))
	require.Equal(t, firstUserID, storedUserID)

	existingID := uuid.NewString()
	duplicateEmail := "social-duplicate-" + suffix + "@example.test"
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, existingID, orgID, "existing-"+suffix)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO user_profiles (user_id, email, properties) VALUES (?, ?, JSON_OBJECT())`, existingID, duplicateEmail)
	require.NoError(t, err)
	usersBefore, profilesBefore := 0, 0
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE organization_id = ?`, orgID).Scan(&usersBefore))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_profiles p JOIN users u ON u.id = p.user_id WHERE u.organization_id = ?`, orgID).Scan(&profilesBefore))
	secondInfo := &SocialUserInfo{ID: "social-conflict-" + suffix, Username: "conflict-" + suffix, Email: strings.ToUpper(duplicateEmail)}
	err = uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		_, createErr := svc.autoRegisterSocialUser(txCtx, tx, org, providerID, "github", secondInfo, time.Now().UTC(), nil)
		return createErr
	})
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "email_conflict", appErr.Meta["reason"])
	usersAfter, profilesAfter, identities := 0, 0, 0
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE organization_id = ?`, orgID).Scan(&usersAfter))
	require.Equal(t, usersBefore, usersAfter)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_profiles p JOIN users u ON u.id = p.user_id WHERE u.organization_id = ?`, orgID).Scan(&profilesAfter))
	require.Equal(t, profilesBefore, profilesAfter)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE provider_id = ? AND subject = ?`, providerID, secondInfo.ID).Scan(&identities))
	require.Zero(t, identities)

	raceEmail := "social-race-" + suffix + "@example.test"
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
	start := make(chan struct{})
	type raceResult struct {
		info *SocialUserInfo
		err  error
	}
	results := make(chan raceResult, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		info := &SocialUserInfo{
			ID:       "social-race-" + string(rune('a'+i)) + "-" + suffix,
			Username: "social-race-" + string(rune('a'+i)) + "-" + suffix,
			Email:    strings.ToUpper(raceEmail),
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			createErr := uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
				_, err := svc.autoRegisterSocialUser(txCtx, tx, org, providerID, "github", info, time.Now().UTC(), nil)
				return err
			})
			results <- raceResult{info: info, err: createErr}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for result := range results {
		if result.err == nil {
			successes++
			continue
		}
		var raceAppErr *apperrors.Error
		require.ErrorAs(t, result.err, &raceAppErr)
		require.Equal(t, "email_conflict", raceAppErr.Meta["reason"])
		conflicts++
		var count int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE provider_id = ? AND subject = ?`, providerID, result.info.ID).Scan(&count))
		require.Zero(t, count, "failed social registration must roll back its identity")
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE organization_id = ?`, orgID).Scan(&usersAfter))
	require.Equal(t, usersBefore+1, usersAfter, "only one concurrent winner may be added")
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_profiles p JOIN users u ON u.id = p.user_id WHERE u.organization_id = ?`, orgID).Scan(&profilesAfter))
	require.Equal(t, profilesBefore+1, profilesAfter)

	t.Run("explicitly unverified email cannot auto-link or create shared contact", func(t *testing.T) {
		unverified := false
		info := &SocialUserInfo{
			ID: "social-unverified-" + suffix, Username: "unverified-" + suffix,
			Email: duplicateEmail, EmailVerified: &unverified,
		}
		var matched *userdomain.User
		require.NoError(t, uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
			var matchErr error
			matched, matchErr = svc.matchExistingSocialUser(txCtx, tx, orgID, info, nil)
			return matchErr
		}))
		require.Nil(t, matched)

		var created *userdomain.User
		require.NoError(t, uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
			var createErr error
			created, createErr = svc.autoRegisterSocialUser(txCtx, tx, org, providerID, "oidc", info, time.Now().UTC(), nil)
			return createErr
		}))
		require.NotNil(t, created)
		require.Empty(t, created.Profile.Email)
		var storedEmail string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COALESCE(email, '') FROM user_profiles WHERE user_id = ?`, created.ID).Scan(&storedEmail))
		require.Empty(t, storedEmail)
	})

	t.Run("concurrent subject links commit exactly one identity", func(t *testing.T) {
		subject := "social-link-race-" + suffix
		linkStart := make(chan struct{})
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() {
				<-linkStart
				errs <- uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
					identity := &userdomain.UserIdentity{
						ID: uuid.NewString(), UserID: existingID, ProviderID: providerID,
						IdentityType: "social", Subject: subject, LinkedAt: time.Now().UTC(),
					}
					return tx.Users().CreateIdentity(txCtx, identity)
				})
			}()
		}
		close(linkStart)
		linkSuccess, linkConflicts := 0, 0
		for i := 0; i < 2; i++ {
			linkErr := <-errs
			if linkErr == nil {
				linkSuccess++
				continue
			}
			var linkAppErr *apperrors.Error
			require.ErrorAs(t, linkErr, &linkAppErr)
			require.Equal(t, "identity_conflict", linkAppErr.Meta["reason"])
			linkConflicts++
		}
		require.Equal(t, 1, linkSuccess)
		require.Equal(t, 1, linkConflicts)
		var links int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE provider_id = ? AND subject = ?`, providerID, subject).Scan(&links))
		require.Equal(t, 1, links)
	})

	t.Run("stale social profile updates preserve other provider identities", func(t *testing.T) {
		identityA := &userdomain.UserIdentity{ID: uuid.NewString(), UserID: existingID, ProviderID: providerID, IdentityType: "social", Subject: "stale-a-" + suffix, LinkedAt: time.Now().UTC()}
		identityB := &userdomain.UserIdentity{ID: uuid.NewString(), UserID: existingID, ProviderID: providerID, IdentityType: "social", Subject: "stale-b-" + suffix, LinkedAt: time.Now().UTC()}
		for _, identity := range []*userdomain.UserIdentity{identityA, identityB} {
			require.NoError(t, uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
				return tx.Users().CreateIdentity(txCtx, identity)
			}))
		}
		start := make(chan struct{})
		errs := make(chan error, 2)
		for _, identity := range []*userdomain.UserIdentity{identityA, identityB} {
			identity := identity
			go func() {
				<-start
				errs <- uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
					staleUser := &userdomain.User{ID: existingID, Identities: []userdomain.UserIdentity{*identity}}
					info := &SocialUserInfo{ID: identity.Subject, Username: "updated-" + identity.ID[:8]}
					return svc.updateSocialIdentity(txCtx, tx, staleUser, providerID, info, time.Now().UTC())
				})
			}()
		}
		close(start)
		for i := 0; i < 2; i++ {
			require.NoError(t, <-errs)
		}
		var links int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE id IN (?, ?)`, identityA.ID, identityB.ID).Scan(&links))
		require.Equal(t, 2, links, "updating one social profile must not delete the other binding")

		// MySQL reports 0 affected rows when values are unchanged. A repeated
		// idempotent profile refresh must distinguish that from a missing row.
		require.NoError(t, uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
			return tx.Users().UpdateIdentity(txCtx, identityA)
		}))
	})
}
