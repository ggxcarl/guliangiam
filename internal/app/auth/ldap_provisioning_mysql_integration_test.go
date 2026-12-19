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
	ldapdomain "github.com/guliangiam/guliangiam/internal/domain/ldaps"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestLDAPAutoRegisterEmailConflictRollsBack_RealMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real LDAP provisioning evidence")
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

	orgID := uuid.NewString()
	suffix := orgID[:8]
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'LDAP Provisioning Verify', 'active')`, orgID, "ldap-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	existingID := uuid.NewString()
	email := "ldap-duplicate-" + suffix + "@example.test"
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`, existingID, orgID, "existing-"+suffix)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO user_profiles (user_id, email, properties) VALUES (?, ?, JSON_OBJECT())`, existingID, email)
	require.NoError(t, err)
	uow := mysqluow.New(db)
	svc := &Service{UUIDGenerator: platformuuid.V7Generator{}}
	org := &orgdomain.Organization{ID: orgID}
	config := &ldapdomain.Ldap{ID: uuid.NewString(), OrganizationID: orgID}
	info := &LdapUserInfo{UID: "new-" + suffix, CommonName: "New LDAP User", Email: strings.ToUpper(email)}

	err = uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		_, createErr := svc.autoRegisterLdapUser(txCtx, tx, org, config, info, time.Now().UTC())
		return createErr
	})
	require.Error(t, err)
	var users, identities, profiles int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, orgID, info.UID).Scan(&users))
	require.Zero(t, users)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE provider_id = ? AND subject = ?`, config.ID, info.UID).Scan(&identities))
	require.Zero(t, identities)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_profiles p JOIN users u ON u.id = p.user_id WHERE u.organization_id = ? AND u.username = ?`, orgID, info.UID).Scan(&profiles))
	require.Zero(t, profiles)

	raceEmail := "ldap-race-" + suffix + "@example.test"
	tenantCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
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
		require.Equal(t, "email_conflict", appErr.Meta["reason"])
		conflicts++
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE organization_id = ?`, orgID).Scan(&users))
	require.Equal(t, 2, users, "existing account plus one LDAP race winner")
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE provider_id = ?`, config.ID).Scan(&identities))
	require.Equal(t, 1, identities)
}
