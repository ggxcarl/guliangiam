package scim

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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// TestSCIMDuplicateEmailMySQL proves the SCIM service uses the same MySQL
// aggregate write and conflict mapping as the other provisioning channels.
// Set GIAM_TEST_MYSQL_DSN to an isolated, already-migrated verify database.
func TestSCIMDuplicateEmailMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GIAM_TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("GIAM_TEST_MYSQL_DSN is not set; skipping real MySQL SCIM duplicate-email test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(4)
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q", database)
	}

	orgID := uuid.NewString()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	_, err = db.ExecContext(ctx,
		`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'SCIM MySQL Verify', 'active')`,
		orgID, "scim-mysql-"+suffix)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM user_profiles WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM users WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	unit := mysqluow.New(db)
	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, unit)
	scopedCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterStrict)
	ownerEmail := "SCIM-MySQL-Rollback-" + suffix + "@Example.COM"
	_, err = svc.CreateUser(scopedCtx, orgID, ScimUser{
		UserName:    "scim-mysql-owner-" + suffix,
		DisplayName: "SCIM MySQL Owner",
		Active:      true,
		Emails:      []ScimEmail{{Value: ownerEmail}},
	})
	require.NoError(t, err)

	duplicateUserName := "scim-mysql-dup-" + suffix
	_, err = svc.CreateUser(scopedCtx, orgID, ScimUser{
		UserName:    duplicateUserName,
		DisplayName: "SCIM MySQL Duplicate",
		Active:      true,
		Emails:      []ScimEmail{{Value: strings.ToLower(ownerEmail)}},
	})
	requireAppErrorCode(t, err, apperrors.CodeConflict)
	assert.Equal(t, "email_conflict", apperrors.FromError(err).Meta["reason"])
	assert.Equal(t, "email", apperrors.FromError(err).Meta["field"])

	var lookupErr error
	require.NoError(t, unit.WithinTransaction(scopedCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		_, lookupErr = tx.Users().GetByUsername(ctx, orgID, duplicateUserName)
		return nil
	}))
	requireAppErrorCode(t, lookupErr, apperrors.CodeNotFound)
	var users, profiles int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE organization_id = ?`, orgID).Scan(&users))
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM user_profiles WHERE organization_id = ?`, orgID).Scan(&profiles))
	assert.Equal(t, 1, users, "failed SCIM create must roll back the duplicate user")
	assert.Equal(t, 1, profiles, "failed SCIM create must roll back the duplicate profile")

	// Two different SCIM user names racing for the same case-variant address
	// must produce one created aggregate and one actionable 409, not a 500 or
	// two accounts. The organization contact lock serializes both MySQL writes.
	raceEmail := "SCIM-MySQL-Race-" + suffix + "@Example.COM"
	start := make(chan struct{})
	type raceResult struct {
		username string
		err      error
	}
	results := make(chan raceResult, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		username := "scim-mysql-race-" + string(rune('a'+i)) + "-" + suffix
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, createErr := svc.CreateUser(scopedCtx, orgID, ScimUser{
				UserName: username, DisplayName: "SCIM MySQL Race", Active: true,
				Emails: []ScimEmail{{Value: raceEmail}},
			})
			results <- raceResult{username: username, err: createErr}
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
		requireAppErrorCode(t, result.err, apperrors.CodeConflict)
		assert.Equal(t, "email_conflict", apperrors.FromError(result.err).Meta["reason"])
		conflicts++
	}
	assert.Equal(t, 1, successes)
	assert.Equal(t, 1, conflicts)
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE organization_id = ?`, orgID).Scan(&users))
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM user_profiles WHERE organization_id = ?`, orgID).Scan(&profiles))
	assert.Equal(t, 2, users, "owner plus one concurrent winner")
	assert.Equal(t, 2, profiles)
}
