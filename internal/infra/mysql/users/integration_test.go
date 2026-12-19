// integration_test.go — users 仓储在真实 MySQL 8.4 + 生成 DDL 上的运行期用例。
// 仅当显式设置 MYSQL_DSN 时执行；默认 CI（无 MySQL）跳过。
package users

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func openIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN not set; skipping MySQL users integration test")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx), "MYSQL_DSN must point at a migrated MySQL 8.4+ database")
	return db
}

func insertIntegrationOrg(t *testing.T, db *sql.DB) string {
	t.Helper()
	orgID := uuid.NewString()
	_, err := db.Exec(
		"INSERT INTO `organizations` (id, slug, display_name, status) VALUES (?, ?, ?, ?)",
		orgID, "it-"+orgID[:8], "Integration Org", "active",
	)
	require.NoError(t, err)
	return orgID
}

func cleanupIntegrationOrg(t *testing.T, db *sql.DB, orgID string) {
	t.Helper()
	// user_* 子表由 FK ON DELETE CASCADE 清理；必须物理删除 users 行后 organizations 才能删。
	_, err := db.Exec("DELETE FROM `users` WHERE organization_id = ?", orgID)
	require.NoError(t, err)
	_, err = db.Exec("DELETE FROM `organizations` WHERE id = ?", orgID)
	require.NoError(t, err)
}

func TestCreateUserPersistsIdentitiesAtomically_RealMySQL(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_verify or *_integration database", database)
	}

	orgID := uuid.NewString()
	_, err := db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Identity Atomicity Verify', 'active')`, orgID, "identity-"+orgID[:8])
	require.NoError(t, err)
	t.Cleanup(func() { cleanupIntegrationOrg(t, db, orgID) })

	providerID := uuid.NewString()
	subject := "external-" + uuid.NewString()[:12]
	firstUserID := uuid.NewString()
	now := time.Now().UTC()
	repo := NewRepository(db)
	first := &domain.User{
		ID: firstUserID, OrganizationID: orgID, Username: "identity-" + firstUserID[:8],
		UserType: "normal", Status: "active", CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: firstUserID, Email: "first-" + firstUserID[:8] + "@example.test", Properties: map[string]any{}},
		Identities: []domain.UserIdentity{{
			ProviderID: providerID, IdentityType: "social", Subject: subject,
			ProfileSnapshot: map[string]any{},
		}},
	}
	require.NoError(t, repo.Create(ctx, first))
	require.Equal(t, firstUserID, first.Identities[0].UserID)
	require.NotEmpty(t, first.Identities[0].ID)
	require.False(t, first.Identities[0].LinkedAt.IsZero())
	var identityCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_identities WHERE user_id = ?`, firstUserID).Scan(&identityCount))
	require.Equal(t, 1, identityCount)

	secondUserID := uuid.NewString()
	second := &domain.User{
		ID: secondUserID, OrganizationID: orgID, Username: "identity-" + secondUserID[:8],
		UserType: "normal", Status: "active", CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: secondUserID, Email: "second-" + secondUserID[:8] + "@example.test", Properties: map[string]any{}},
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
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ?`, secondUserID).Scan(&identityCount))
	require.Zero(t, identityCount, "user row must roll back when its identity insert fails")
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_profiles WHERE user_id = ?`, secondUserID).Scan(&identityCount))
	require.Zero(t, identityCount, "profile row must roll back with the failed identity")

	duplicateUsernameID := uuid.NewString()
	err = repo.Create(ctx, &domain.User{
		ID: duplicateUsernameID, OrganizationID: orgID, Username: first.Username,
		UserType: "normal", Status: "active", CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: duplicateUsernameID, Email: "third-" + duplicateUsernameID[:8] + "@example.test", Properties: map[string]any{}},
	})
	require.Error(t, err)
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeConflict, appErr.Code)
	require.Equal(t, "username_conflict", appErr.Meta["reason"])
	require.NotContains(t, appErr.Message, "uq_users_org_username_active")
}

func TestCreateSoftDeletedUserPersistsDeletedAt_RealMySQL(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	require.Contains(t, database, "verify", "refusing non-isolated database %q", database)
	orgID := insertIntegrationOrg(t, db)
	t.Cleanup(func() { cleanupIntegrationOrg(t, db, orgID) })

	userID := uuid.NewString()
	now := time.Now().UTC()
	repo := NewRepository(db)
	require.NoError(t, repo.Create(ctx, &domain.User{
		ID: userID, OrganizationID: orgID, Username: "deleted-" + userID[:8],
		UserType: "normal", Status: "active", IsDeleted: true, IsForbidden: true,
		DeletedAt: &now, CreatedAt: now, UpdatedAt: now, Revision: 1,
		Profile: domain.UserProfile{UserID: userID, Properties: map[string]any{}},
	}))
	var deletedAt *time.Time
	var isDeleted bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT deleted_at, is_deleted FROM users WHERE id = ?`, userID).Scan(&deletedAt, &isDeleted))
	require.NotNil(t, deletedAt)
	require.True(t, isDeleted)
	_, err := repo.GetByIDForOrganization(ctx, userID, orgID)
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestIntegration_LegacyProfileValuesRoundTrip(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_verify or *_integration database", database)
	}

	orgID := insertIntegrationOrg(t, db)
	t.Cleanup(func() { cleanupIntegrationOrg(t, db, orgID) })
	userID := uuid.NewString()
	_, err := db.ExecContext(ctx,
		"INSERT INTO `users` (id, organization_id, username) VALUES (?, ?, ?)",
		userID, orgID, "legacy-"+userID[:8])
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO user_profiles
		(user_id, display_name, country_code, birthday, bio, properties)
		VALUES (?, 'Legacy User', '+86', '1988-02-29', 'before', JSON_OBJECT())`, userID)
	require.NoError(t, err)

	repo := NewRepository(db)
	before, err := repo.GetByIDForOrganization(ctx, userID, orgID)
	require.NoError(t, err)
	require.Equal(t, "+86", before.Profile.CountryCode)
	require.Equal(t, "1988-02-29", before.Profile.Birthday)

	before.Profile.Bio = "after unrelated edit"
	require.NoError(t, repo.UpdateProfile(ctx, &before.Profile))
	after, err := repo.GetByIDForOrganization(ctx, userID, orgID)
	require.NoError(t, err)
	require.Equal(t, "+86", after.Profile.CountryCode, "unchanged legacy country must survive a full profile update")
	require.Equal(t, "1988-02-29", after.Profile.Birthday, "valid historical DATE must round-trip exactly")
	require.Equal(t, "after unrelated edit", after.Profile.Bio)
}

func TestIntegration_ContactVerificationGuardsCurrentRecipient(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_verify or *_integration database", database)
	}

	orgID, userID := uuid.NewString(), uuid.NewString()
	email := "Contact-" + userID[:8] + "@Example.test"
	phone := "+86139" + userID[:8]
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, "INSERT INTO `organizations` (id, slug, display_name, status) VALUES (?, ?, ?, 'active')", orgID, "contact-"+userID[:8], "Contact Verify")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, "INSERT INTO `users` (id, organization_id, username) VALUES (?, ?, ?)", userID, orgID, "contact-"+userID[:8])
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, "INSERT INTO `user_profiles` (user_id, email, email_verified, phone, phone_verified) VALUES (?, ?, FALSE, ?, TRUE)", userID, email, phone)
	require.NoError(t, err)

	repo := NewRepository(tx)
	require.NoError(t, repo.MarkContactVerifiedForOrganization(ctx, userID, orgID, "email", strings.ToLower(email)))
	var emailVerified, phoneVerified bool
	require.NoError(t, tx.QueryRowContext(ctx, "SELECT email_verified, phone_verified FROM `user_profiles` WHERE user_id = ?", userID).Scan(&emailVerified, &phoneVerified))
	require.True(t, emailVerified)
	require.True(t, phoneVerified)

	// Repeating the same already-verified update affects zero rows in MySQL;
	// the guarded lookup must still treat it as success.
	require.NoError(t, repo.MarkContactVerifiedForOrganization(ctx, userID, orgID, "email", strings.ToLower(email)))

	err = repo.MarkContactVerifiedForOrganization(ctx, userID, orgID, "email", "stale-"+email)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
	err = repo.MarkContactVerifiedForOrganization(ctx, userID, uuid.NewString(), "email", email)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestIntegration_ListOrganizationFilterIsExact(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_verify or *_integration database", database)
	}

	orgA := insertIntegrationOrg(t, db)
	t.Cleanup(func() { cleanupIntegrationOrg(t, db, orgA) })
	orgB := insertIntegrationOrg(t, db)
	t.Cleanup(func() { cleanupIntegrationOrg(t, db, orgB) })
	for i, orgID := range []string{orgA, orgA, orgB} {
		userID := uuid.NewString()
		_, err := db.ExecContext(ctx,
			"INSERT INTO `users` (id, organization_id, username) VALUES (?, ?, ?)",
			userID, orgID, "scope-"+userID[:8]+"-"+string(rune('a'+i)))
		require.NoError(t, err)
	}

	repo := NewRepository(db)
	listA, totalA, err := repo.List(ctx, domain.ListQuery{OrganizationID: orgA, Page: 1, PageSize: 50})
	require.NoError(t, err)
	require.Equal(t, int64(2), totalA)
	require.Len(t, listA, 2)
	for _, user := range listA {
		require.Equal(t, orgA, user.OrganizationID)
	}
	listB, totalB, err := repo.List(ctx, domain.ListQuery{OrganizationID: orgB, Page: 1, PageSize: 50})
	require.NoError(t, err)
	require.Equal(t, int64(1), totalB)
	require.Len(t, listB, 1)
	require.Equal(t, orgB, listB[0].OrganizationID)
}

func TestIntegration_UsersAggregateRoundTrip(t *testing.T) {
	db := openIntegrationDB(t)
	ctx := context.Background()

	orgID := insertIntegrationOrg(t, db)
	t.Cleanup(func() { cleanupIntegrationOrg(t, db, orgID) })

	now := time.Now().UTC().Truncate(time.Second)
	userID := uuid.NewString()
	lastWrong := now.Add(-time.Hour)
	lastSignin := now.Add(-time.Minute)
	remember := now.Add(24 * time.Hour)

	u := &domain.User{
		ID:                  userID,
		OrganizationID:      orgID,
		Username:            "it-" + userID[:8],
		UserType:            "user",
		Status:              "active",
		IsVerified:          true,
		CreatedIp:           "127.0.0.1",
		RegisterType:        "password",
		RegisterSource:      "self_signup",
		Tag:                 "integration",
		Score:               7,
		CreatedAt:           now,
		UpdatedAt:           now,
		Revision:            1,
		SigninWrongTimes:    2,
		LastSigninWrongTime: &lastWrong,
		LastSigninAt:        &lastSignin,
		LastSigninIP:        "10.0.0.1",
		PreferredMfaType:    "totp",
		RecoveryCodeHashes:  []string{"code-1", "code-2"},
		TotpSecret:          "JBSWY3DPEHPK3PXP", // #nosec G101 -- deterministic test fixture, not a real credential
		MfaRadiusUsername:   "radius-user",
		MfaRadiusProvider:   "radius-provider",
		MfaPushEnabled:      true,
		MfaPushReceiver:     "push-receiver",
		MfaPushProvider:     "push-provider",
		MfaRememberDeadline: &remember,
		Balance:             12.5,
		BalanceCredit:       3.25,
		BalanceCurrency:     "USD",
		Custom1:             "c1",
		Custom2:             "c2",
		IpWhitelist:         "127.0.0.0/8",
		Profile: domain.UserProfile{
			UserID:        userID,
			DisplayName:   "Integration User",
			Email:         "it@example.com",
			EmailVerified: true,
			Properties:    map[string]any{"affiliation": "engineering"},
		},
		Credentials: domain.UserCredentials{
			UserID:       userID,
			PasswordHash: "$argon2id$integration", // #nosec G101 -- deterministic test fixture, not a real credential
			PasswordAlgo: "argon2id",
		},
	}

	repo := NewRepository(db)
	require.NoError(t, repo.Create(ctx, u))

	// 登录标识查询在真实 MySQL 上执行：曾因重复 JOIN user_profiles p 报
	// Error 1066，导致所有密码/LDAP 登录在预处理阶段失败。
	byLogin, err := repo.GetByLoginIdentifier(ctx, orgID, u.Username)
	require.NoError(t, err)
	require.Equal(t, userID, byLogin.ID)
	byEmail, err := repo.GetByLoginIdentifier(ctx, orgID, "it@example.com")
	require.NoError(t, err)
	require.Equal(t, userID, byEmail.ID)

	got, err := repo.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, userID, got.ID)
	require.Equal(t, "integration", got.Tag)
	require.Equal(t, 2, got.SigninWrongTimes)
	require.NotNil(t, got.LastSigninWrongTime)
	require.Equal(t, "10.0.0.1", got.LastSigninIP)
	require.Equal(t, "totp", got.PreferredMfaType)
	require.Equal(t, 2, len(got.RecoveryCodeHashes))
	require.Equal(t, "JBSWY3DPEHPK3PXP", got.TotpSecret)
	require.Equal(t, "radius-user", got.MfaRadiusUsername)
	require.Equal(t, "radius-provider", got.MfaRadiusProvider)
	require.True(t, got.MfaPushEnabled)
	require.NotNil(t, got.MfaRememberDeadline)
	require.Equal(t, 12.5, got.Balance)
	require.Equal(t, 3.25, got.BalanceCredit)
	require.Equal(t, "USD", got.BalanceCurrency)
	require.Equal(t, "c1", got.Custom1)
	require.Equal(t, "Integration User", got.Profile.DisplayName)
	require.Equal(t, "engineering", got.Profile.Affiliation)
	require.Equal(t, "$argon2id$integration", got.Credentials.PasswordHash)

	list, total, err := repo.List(ctx, domain.ListQuery{OrganizationID: orgID, Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	require.Equal(t, userID, list[0].ID)
	require.Equal(t, 2, list[0].SigninWrongTimes)

	// 领域层语义：调用 Update 前 Revision++（旧 revision 用于 WHERE 守卫）。
	got.Balance = 20
	got.Custom2 = "c2-updated"
	got.Revision++
	require.NoError(t, repo.Update(ctx, got))

	after, err := repo.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(2), after.Revision)
	require.Equal(t, 20.0, after.Balance)
	require.Equal(t, "c2-updated", after.Custom2)

	// 过期 revision 必须返回 412 + 当前 revision，且子表不得被改写。
	stale := *after
	stale.Balance = 99
	stale.Revision = 1
	err = repo.Update(ctx, &stale)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr), "expected app error, got %v", err)
	require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	require.Equal(t, int64(2), appErr.Meta["revision"])
	still, err := repo.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, 20.0, still.Balance)

	require.NoError(t, Preflight(ctx, db))
	require.NoError(t, PreflightWrite(ctx, db, userID))

	live, err := repo.GetLivenessByIDForOrganization(ctx, userID, orgID)
	require.NoError(t, err)
	require.True(t, live.CanLogin())
	_, err = db.Exec("UPDATE `users` SET status = 'locked' WHERE id = ?", userID)
	require.NoError(t, err)
	live, err = repo.GetLivenessByIDForOrganization(ctx, userID, orgID)
	require.NoError(t, err)
	require.Equal(t, "locked", live.Status)
	require.False(t, live.CanLogin())
	_, err = repo.GetLivenessByIDForOrganization(ctx, userID, uuid.NewString())
	require.Error(t, err)

	require.NoError(t, repo.Delete(ctx, userID, orgID))
	_, err = repo.GetByID(ctx, userID)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperrors.CodeNotFound, appErr.Code)
}
