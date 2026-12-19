//go:build integration

package auth

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	tenantctx "github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestSocialAutoRegisterIdentityAndConflict_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real social provisioning evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID, suffix := uuid.NewString(), uuid.NewString()[:8]
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, 'Social Provisioning Verify', 'active')`, orgID, "social-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})

	uow := postgresuow.New(pool)
	svc := &Service{UUIDGenerator: platformuuid.V7Generator{}}
	org := &orgdomain.Organization{ID: orgID}
	providerID := uuid.NewString()
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
	firstInfo := &SocialUserInfo{ID: "social-success-" + suffix, Username: "social-" + suffix, Email: "social-" + suffix + "@example.test"}
	var firstUserID string
	require.NoError(t, uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		user, createErr := svc.autoRegisterSocialUser(txCtx, tx, org, providerID, "github", firstInfo, time.Now().UTC(), nil)
		if user != nil {
			firstUserID = user.ID
		}
		return createErr
	}))
	require.NotEmpty(t, firstUserID)
	var storedUserID string
	require.NoError(t, pool.QueryRow(ctx, `SELECT user_id::text FROM guliangiam.user_identities WHERE provider_id = $1 AND subject = $2`, providerID, firstInfo.ID).Scan(&storedUserID))
	require.Equal(t, firstUserID, storedUserID)

	existingID := uuid.NewString()
	duplicateEmail := "social-duplicate-" + suffix + "@example.test"
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, user_type, status) VALUES ($1, $2, $3, 'human', 'active')`, existingID, orgID, "existing-"+suffix)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, properties) VALUES ($1, $2, '{}'::jsonb)`, existingID, duplicateEmail)
	require.NoError(t, err)
	usersBefore, profilesBefore := 0, 0
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.users WHERE organization_id = $1`, orgID).Scan(&usersBefore))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_profiles p JOIN guliangiam.users u ON u.id = p.user_id WHERE u.organization_id = $1`, orgID).Scan(&profilesBefore))
	secondInfo := &SocialUserInfo{ID: "social-conflict-" + suffix, Username: "conflict-" + suffix, Email: strings.ToUpper(duplicateEmail)}
	err = uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		_, createErr := svc.autoRegisterSocialUser(txCtx, tx, org, providerID, "github", secondInfo, time.Now().UTC(), nil)
		return createErr
	})
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "email_conflict", appErr.Meta["reason"])
	usersAfter, profilesAfter, identities := 0, 0, 0
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.users WHERE organization_id = $1`, orgID).Scan(&usersAfter))
	require.Equal(t, usersBefore, usersAfter)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_profiles p JOIN guliangiam.users u ON u.id = p.user_id WHERE u.organization_id = $1`, orgID).Scan(&profilesAfter))
	require.Equal(t, profilesBefore, profilesAfter)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE provider_id = $1 AND subject = $2`, providerID, secondInfo.ID).Scan(&identities))
	require.Zero(t, identities)

	// Two distinct social identities racing for one new case-insensitive email
	// must serialize on the same organization contact lock. Exactly one user,
	// profile and identity may commit; the loser rolls back its whole aggregate.
	raceEmail := "social-race-" + suffix + "@example.test"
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
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE provider_id = $1 AND subject = $2`, providerID, result.info.ID).Scan(&count))
		require.Zero(t, count, "failed social registration must roll back its identity")
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.users WHERE organization_id = $1`, orgID).Scan(&usersAfter))
	require.Equal(t, usersBefore+1, usersAfter, "only one concurrent winner may be added")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_profiles p JOIN guliangiam.users u ON u.id = p.user_id WHERE u.organization_id = $1`, orgID).Scan(&profilesAfter))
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
		require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(email, '') FROM guliangiam.user_profiles WHERE user_id = $1`, created.ID).Scan(&storedEmail))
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
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE provider_id = $1 AND subject = $2`, providerID, subject).Scan(&links))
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
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE id = ANY($1::uuid[])`, []string{identityA.ID, identityB.ID}).Scan(&links))
		require.Equal(t, 2, links, "updating one social profile must not delete the other binding")
	})
}
