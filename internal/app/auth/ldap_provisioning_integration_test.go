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
	ldapdomain "github.com/guliangiam/guliangiam/internal/domain/ldaps"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	tenantctx "github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// TestLDAPAutoRegisterEmailConflictRollsBack_RealPG exercises the real login
// provisioning aggregate and UoW without requiring an LDAP directory network.
// It creates and cleans only a random organization in an isolated verify DB.
func TestLDAPAutoRegisterEmailConflictRollsBack_RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real LDAP provisioning evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)

	orgID := uuid.NewString()
	suffix := orgID[:8]
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status) VALUES ($1, $2, 'LDAP Provisioning Verify', 'active')`, orgID, "ldap-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.users WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM guliangiam.organizations WHERE id = $1`, orgID)
	})

	existingID := uuid.NewString()
	email := "ldap-duplicate-" + suffix + "@example.test"
	now := time.Now().UTC()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.users (id, organization_id, username, user_type, status) VALUES ($1, $2, $3, 'human', 'active')`, existingID, orgID, "existing-"+suffix)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.user_profiles (user_id, email, properties) VALUES ($1, $2, '{}'::jsonb)`, existingID, email)
	require.NoError(t, err)

	uow := postgresuow.New(pool)
	svc := &Service{UUIDGenerator: platformuuid.V7Generator{}}
	org := &orgdomain.Organization{ID: orgID}
	config := &ldapdomain.Ldap{ID: uuid.NewString(), OrganizationID: orgID}
	info := &LdapUserInfo{UID: "new-" + suffix, CommonName: "New LDAP User", Email: strings.ToUpper(email)}
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)

	err = uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		_, createErr := svc.autoRegisterLdapUser(txCtx, tx, org, config, info, now)
		return createErr
	})
	require.Error(t, err)
	var users, identities, profiles int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.users WHERE organization_id = $1 AND username = $2`, orgID, info.UID).Scan(&users))
	require.Zero(t, users, "failed LDAP registration must roll back its user row")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE provider_id = $1 AND subject = $2`, config.ID, info.UID).Scan(&identities))
	require.Zero(t, identities)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_profiles p JOIN guliangiam.users u ON u.id = p.user_id WHERE u.organization_id = $1 AND u.username = $2`, orgID, info.UID).Scan(&profiles))
	require.Zero(t, profiles)

	raceEmail := "ldap-race-" + suffix + "@example.test"
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		raceInfo := &LdapUserInfo{
			UID:        "ldap-race-" + string(rune('a'+i)) + "-" + suffix,
			CommonName: "LDAP Race", Email: strings.ToUpper(raceEmail),
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			createErr := uow.WithinTransaction(tenantCtx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
				_, err := svc.autoRegisterLdapUser(txCtx, tx, org, config, raceInfo, time.Now().UTC())
				return err
			})
			errs <- createErr
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	successes, conflicts := 0, 0
	for createErr := range errs {
		if createErr == nil {
			successes++
			continue
		}
		var appErr *apperrors.Error
		require.ErrorAs(t, createErr, &appErr)
		require.Equal(t, "email_conflict", appErr.Meta["reason"], "unexpected LDAP race error: code=%s meta=%v err=%+v", appErr.Code, appErr.Meta, createErr)
		conflicts++
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.users WHERE organization_id = $1`, orgID).Scan(&users))
	require.Equal(t, 2, users, "existing account plus one LDAP race winner")
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM guliangiam.user_identities WHERE provider_id = $1`, config.ID).Scan(&identities))
	require.Equal(t, 1, identities)
}
