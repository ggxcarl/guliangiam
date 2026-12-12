package users

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appmfa "github.com/guliangiam/guliangiam/internal/app/mfa"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	sessionsdomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	mysqlorganizations "github.com/guliangiam/guliangiam/internal/infra/mysql/organizations"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// failingSessionUoW injects a real service-layer repository error at the
// session-rotation node while every other repository and the transaction are
// the real MySQL implementations. It proves that the MFA aggregate, audit
// record and outbox event written before that node are rolled back together.
type failingSessionUoW struct {
	appuow.UnitOfWork
	previousSessionID string
}

func (f failingSessionUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return f.UnitOfWork.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		return fn(ctx, failingSessionTx{UnitOfWork: tx, previousSessionID: f.previousSessionID})
	})
}

type failingSessionTx struct {
	appuow.UnitOfWork
	previousSessionID string
}

func (f failingSessionTx) Sessions() sessionsdomain.Repository {
	return failingSessionRepo{Repository: f.UnitOfWork.Sessions(), previousSessionID: f.previousSessionID}
}

type failingSessionRepo struct {
	sessionsdomain.Repository
	previousSessionID string
}

func (r failingSessionRepo) GetByID(ctx context.Context, id string) (*sessionsdomain.Session, error) {
	if id == r.previousSessionID {
		return nil, apperrors.NewInternal("injected session lookup failure")
	}
	return r.Repository.GetByID(ctx, id)
}

func openMfaRollbackMySQL(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dsn := os.Getenv("MYSQL_DSN")
	if strings.TrimSpace(dsn) == "" {
		t.Skip("MYSQL_DSN is required for real MySQL MFA rollback evidence")
	}
	// The process-wide encryptor is initialized on first organization read.
	// Isolate it with the dedicated deterministic test key before any repo call.
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	cfg, err := mysqldriver.ParseDSN(normalized)
	require.NoError(t, err)
	if !strings.HasSuffix(cfg.DBName, "_verify") {
		t.Skipf("refusing to run MFA rollback test against %q; MYSQL_DSN database must end in _verify", cfg.DBName)
	}

	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var current string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&current))
	require.Equal(t, cfg.DBName, current)
	return db, current
}

func TestEnableUserMfaSetupMySQLRollsBackWhenSessionRotationReadFails(t *testing.T) {
	db, databaseName := openMfaRollbackMySQL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	orgID := uuid.NewString()
	userID := uuid.NewString()
	previousSessionID := uuid.NewString()
	_, err := db.ExecContext(ctx,
		`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, ?, 'active')`,
		orgID, "mfa-rollback-"+orgID, "MFA rollback verify")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx,
		`INSERT INTO users (id, organization_id, username) VALUES (?, ?, ?)`,
		userID, orgID, "mfa-rollback-"+userID)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM records WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM outbox WHERE organization_id = ?`, orgID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM users WHERE id = ?`, userID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM organizations WHERE id = ?`, orgID)
	})

	newService := func(uow appuow.IdentityUoW) *Service {
		svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, uow, nil)
		svc.PolicyInheritance = mysqlorganizations.NewRepository(db)
		return &svc
	}
	command := func() EnableUserMfaSetupCommand {
		secret := "JBSWY3DPEHPK3PXP" // #nosec G101 -- deterministic TOTP test seed, not a production credential
		code, codeErr := totp.GenerateCode(secret, time.Now().UTC())
		require.NoError(t, codeErr)
		return EnableUserMfaSetupCommand{
			OrganizationID:    orgID,
			UserID:            userID,
			MfaType:           "totp",
			Secret:            secret,
			Passcode:          code,
			RecoveryCodes:     []string{"synthetic-recovery-code"},
			PreviousSessionID: previousSessionID,
		}
	}

	t.Run("injected read error rolls back aggregate audit and outbox", func(t *testing.T) {
		uow := failingSessionUoW{UnitOfWork: mysqluow.New(db), previousSessionID: previousSessionID}
		credential, enableErr := newService(uow).EnableUserMfaSetup(ctx, command())
		require.Error(t, enableErr)
		assert.Empty(t, credential)

		var methods int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM user_mfa_methods WHERE user_id = ?`, userID).Scan(&methods))
		assert.Zero(t, methods, "factor inserted before the rotation node must roll back")

		var storedSecret string
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT COALESCE((SELECT totp_secret FROM user_mfa_config WHERE user_id = ?), '')`, userID).
			Scan(&storedSecret))
		assert.Empty(t, storedSecret, "TOTP secret/profile write must roll back")

		var revision int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT revision FROM users WHERE id = ?`, userID).Scan(&revision))
		assert.Equal(t, 1, revision, "user revision increment must roll back")

		var auditRecords int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM records WHERE organization_id = ? AND resource_id = ? AND action = 'user.mfa.updated'`,
			orgID, userID).Scan(&auditRecords))
		assert.Zero(t, auditRecords, "audit row and business mutation share the transaction")

		var outboxEvents int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND aggregate_id = ? AND event_type = 'user.mfa.updated'`,
			orgID, userID).Scan(&outboxEvents))
		assert.Zero(t, outboxEvents, "outbox row and business mutation share the transaction")
	})

	t.Run("successful enable commits factor audit and outbox", func(t *testing.T) {
		// No PreviousSessionID: this control isolates the real MySQL commit and
		// policy read from session application FKs; rotation itself is covered
		// by L2 subject/level tests and the failure phase above.
		successCommand := command()
		successCommand.PreviousSessionID = ""
		credential, enableErr := newService(mysqluow.New(db)).EnableUserMfaSetup(ctx, successCommand)
		require.NoError(t, enableErr)
		assert.Empty(t, credential, "service-to-service/no-session calls must not mint a session")

		var enabled, verified int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT enabled, verified FROM user_mfa_methods WHERE user_id = ? AND method_type = 'totp'`,
			userID).Scan(&enabled, &verified))
		assert.Equal(t, 1, enabled)
		assert.Equal(t, 1, verified)

		var auditRecords int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM records WHERE organization_id = ? AND resource_id = ? AND action = 'user.mfa.updated'`,
			orgID, userID).Scan(&auditRecords))
		assert.Equal(t, 1, auditRecords)

		var outboxEvents int
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND aggregate_id = ? AND event_type = 'user.mfa.updated'`,
			orgID, userID).Scan(&outboxEvents))
		assert.Equal(t, 1, outboxEvents)

		t.Logf("real MySQL MFA rollback/commit evidence passed: db=%s", databaseName)
	})
}

func TestDisabledMethodsMySQLResolvesOrganizationTree(t *testing.T) {
	db, _ := openMfaRollbackMySQL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	ids := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	for index, id := range ids {
		parent := any(nil)
		if index > 0 {
			parent = ids[index-1]
		}
		_, err := db.ExecContext(ctx,
			`INSERT INTO organizations (id, parent_id, slug, display_name, status) VALUES (?, ?, ?, ?, 'active')`,
			id, parent, "mfa-policy-"+id, "MFA policy verify")
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM organization_policy_inheritance WHERE organization_id IN (?, ?, ?)`, ids[0], ids[1], ids[2])
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM organizations WHERE id IN (?, ?, ?)`, ids[2], ids[1], ids[0])
	})

	setPolicy := func(orgID, mfaItemsJSON string) {
		_, err := db.ExecContext(ctx, `
			INSERT INTO organization_settings (organization_id, mfa_items)
			VALUES (?, CAST(? AS JSON))
			ON DUPLICATE KEY UPDATE mfa_items = VALUES(mfa_items)`, orgID, mfaItemsJSON)
		require.NoError(t, err)
	}
	setRule := func(orgID, mode string) {
		_, err := db.ExecContext(ctx, `
			INSERT INTO organization_policy_inheritance (id, organization_id, policy_key, mode)
			VALUES (?, ?, 'mfaItems', ?)
			ON DUPLICATE KEY UPDATE mode = VALUES(mode)`, uuid.NewString(), orgID, mode)
		require.NoError(t, err)
	}

	organizations := mysqlorganizations.NewRepository(db)
	assertDisabled := func(orgID, method string, want bool) {
		t.Helper()
		disabled, err := appmfa.DisabledMethods(ctx, organizations, organizations, orgID)
		require.NoError(t, err)
		_, got := disabled[method]
		assert.Equal(t, want, got)
	}

	// Root Disabled TOTP inherits to child and grandchild.
	setPolicy(ids[0], `[{"name":"TOTP","rule":"Disabled"}]`)
	assertDisabled(ids[2], "totp", true)

	// Child override replaces the inherited list with Push Disabled only.
	setPolicy(ids[1], `[{"name":"Push","rule":"Disabled"}]`)
	setRule(ids[1], "override")
	assertDisabled(ids[1], "totp", false)
	assertDisabled(ids[1], "push", true)
	assertDisabled(ids[2], "totp", false)
	assertDisabled(ids[2], "push", true)

	// Root lock pins the root value; the child's override cannot replace it.
	setRule(ids[0], "lock")
	assertDisabled(ids[1], "totp", true)
	assertDisabled(ids[1], "push", false)
	assertDisabled(ids[2], "totp", true)
	assertDisabled(ids[2], "push", false)
}
