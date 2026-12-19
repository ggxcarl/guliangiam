package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/app/providers"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	mysqluow "github.com/guliangiam/guliangiam/internal/infra/mysql/uow"
	pguow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

func TestProviderPrivateProbeAuditRealDB_PG(t *testing.T) {
	db, _ := openRoleVerifyPG(t)
	runProviderPrivateProbeAuditRealDB(t, db)
}

func TestProviderPrivateProbeAuditRealDB_MySQL(t *testing.T) {
	db, _ := openRoleVerifyMySQL(t)
	runProviderPrivateProbeAuditRealDB(t, db)
}

func TestProviderProxyNetworkPolicyAuditRealDB_PG(t *testing.T) {
	db, _ := openRoleVerifyPG(t)
	runProviderProxyNetworkPolicyAuditRealDB(t, db)
}

func TestProviderProxyNetworkPolicyAuditRealDB_MySQL(t *testing.T) {
	db, _ := openRoleVerifyMySQL(t)
	runProviderProxyNetworkPolicyAuditRealDB(t, db)
}

func runProviderProxyNetworkPolicyAuditRealDB(t *testing.T, db roleVerifyDB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	orgID := uuid.NewString()
	providerID := uuid.NewString()
	actorID := uuid.NewString()
	require.NoError(t, db.Exec(ctx,
		`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Proxy Policy Audit Verify', 'active')`,
		orgID, "proxy-audit-"+suffix))
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		_ = db.Exec(cleanupCtx, `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	require.NoError(t, db.Exec(ctx,
		`INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`,
		actorID, orgID, "proxy-actor-"+suffix))
	require.NoError(t, db.Exec(ctx, `INSERT INTO providers
		(id, organization_id, name, display_name, category, provider_type, family, kind,
		 enabled, provider_url, client_secret, client_secret2, password, app_secret)
		VALUES (?, ?, 'proxy-audit', 'Proxy Audit', 'oauth', 'custom', 'identity', 'custom',
		 false, ?, '', '', '', '')`, providerID, orgID,
		"https://idp.internal.example/callback?token=must-not-persist"))
	// The registry metadata anchors the unified loader. Proxy settings are
	// intentionally stored outside the immutable provider table.
	registryConfig := `{"family":"identity","kind":"custom","variant":"","status":"draft","detailId":"` + providerID + `","secrets":{}}`
	jsonParam := "?"
	if db.driver == "pg" {
		jsonParam = "?::jsonb"
	}
	require.NoError(t, db.Exec(ctx,
		`INSERT INTO provider_configs (provider_id, config_type, config) VALUES (?, '_provider_registry_v1', `+jsonParam+`)`,
		providerID, registryConfig))

	var unit appuow.UnitOfWork
	switch db.driver {
	case "pg":
		unit = pguow.New(db.pgPool)
	case "mysql":
		unit = mysqluow.New(db.sqlDB)
	default:
		t.Fatalf("unsupported driver %q", db.driver)
	}
	svc := providers.NewUnifiedService(clock.SystemClock{}, platformuuid.V7Generator{}, unit)
	enabled := true
	scopedCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterSystem)
	_, err := svc.Patch(scopedCtx, providers.PatchProviderCommand{
		ID: providerID, Family: "identity", OrganizationID: orgID, ActorID: actorID,
		EnableProxy: &enabled,
	})
	require.NoError(t, err)

	count, err := db.scanInt(ctx, db.normalize(`SELECT COUNT(*) FROM records
		WHERE organization_id = ? AND action = 'provider.network_policy.changed'
		  AND resource_id = ? AND actor_id = ?`), orgID, providerID, actorID)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	outboxCount, err := db.scanInt(ctx, db.normalize(`SELECT COUNT(*) FROM outbox
		WHERE organization_id = ? AND event_type = 'provider.network_policy.changed' AND aggregate_id = ?`),
		orgID, providerID)
	require.NoError(t, err)
	require.Equal(t, 1, outboxCount)
	metadata, err := db.scanText(ctx, db.normalize(`SELECT metadata FROM records
		WHERE organization_id = ? AND action = 'provider.network_policy.changed'
		  AND resource_id = ? AND actor_id = ?`), orgID, providerID, actorID)
	require.NoError(t, err)
	require.Contains(t, metadata, "idp.internal.example")
	require.NotContains(t, metadata, "must-not-persist")

	// A later disable must fail closed when only its security audit cannot be
	// persisted. The ordinary update/audit/outbox written just before it must
	// roll back together with the settings change.
	svc.UOW = &failingNetworkPolicyAuditUOW{UnitOfWork: unit}
	disabled := false
	_, err = svc.Patch(scopedCtx, providers.PatchProviderCommand{
		ID: providerID, Family: "identity", OrganizationID: orgID, ActorID: actorID,
		EnableProxy: &disabled,
	})
	require.Error(t, err)
	svc.UOW = unit
	loadedProxyAfterFailure := false
	require.NoError(t, unit.WithinTransaction(scopedCtx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		row, getErr := tx.Providers().GetByIDForOrganization(ctx, providerID, orgID)
		if getErr == nil {
			settings, settingsErr := tx.Providers().GetConfig(ctx, providerID)
			if settingsErr == nil && settings != nil {
				var decoded struct {
					EnableProxy bool `json:"enableProxy"`
				}
				encoded, marshalErr := json.Marshal(settings.Config)
				if marshalErr != nil {
					return marshalErr
				}
				if unmarshalErr := json.Unmarshal(encoded, &decoded); unmarshalErr != nil {
					return unmarshalErr
				}
				row.EnableProxy = decoded.EnableProxy
			}
		}
		loadedProxyAfterFailure = row != nil && row.EnableProxy
		return getErr
	}))
	require.True(t, loadedProxyAfterFailure, "failed disable must roll back to the committed enabled state")
	for _, query := range []struct {
		sql  string
		want int
	}{
		{`SELECT COUNT(*) FROM records WHERE organization_id = ? AND action = 'provider.network_policy.changed' AND resource_id = ?`, 1},
		{`SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND event_type = 'provider.network_policy.changed' AND aggregate_id = ?`, 1},
		// The successful enable wrote one ordinary update. The failed disable
		// must not add a second ordinary record/outbox before the failing policy
		// event; both therefore remain at one, not zero.
		{`SELECT COUNT(*) FROM records WHERE organization_id = ? AND action = 'provider.identity.updated' AND resource_id = ?`, 1},
		{`SELECT COUNT(*) FROM outbox WHERE organization_id = ? AND event_type = 'provider.identity.updated' AND aggregate_id = ?`, 1},
	} {
		count, countErr := db.scanInt(ctx, db.normalize(query.sql), orgID, providerID)
		require.NoError(t, countErr)
		require.Equal(t, query.want, count, query.sql)
	}
}

type failingNetworkPolicyAuditUOW struct {
	appuow.UnitOfWork
}

func (u *failingNetworkPolicyAuditUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return u.UnitOfWork.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		return fn(txCtx, &failingNetworkPolicyAuditTx{UnitOfWork: tx})
	})
}

type failingNetworkPolicyAuditTx struct {
	appuow.UnitOfWork
}

func (tx *failingNetworkPolicyAuditTx) Records() recordsdomain.Repository {
	return &failingNetworkPolicyRecords{Repository: tx.UnitOfWork.Records()}
}

type failingNetworkPolicyRecords struct {
	recordsdomain.Repository
}

func (r *failingNetworkPolicyRecords) Create(ctx context.Context, record *recordsdomain.Record) error {
	if record.Action == "provider.network_policy.changed" {
		return errors.New("injected network policy audit failure")
	}
	return r.Repository.Create(ctx, record)
}

func runProviderPrivateProbeAuditRealDB(t *testing.T, db roleVerifyDB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	orgID := uuid.NewString()
	providerID := uuid.NewString()
	actorID := uuid.NewString()
	require.NoError(t, db.Exec(ctx,
		`INSERT INTO organizations (id, slug, display_name, status) VALUES (?, ?, 'Private Probe Audit Verify', 'active')`,
		orgID, "probe-audit-"+suffix))
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		_ = db.Exec(cleanupCtx, `DELETE FROM organizations WHERE id = ?`, orgID)
	})
	require.NoError(t, db.Exec(ctx,
		`INSERT INTO users (id, organization_id, username, user_type, status) VALUES (?, ?, ?, 'human', 'active')`,
		actorID, orgID, "probe-actor-"+suffix))
	require.NoError(t, db.Exec(ctx, `INSERT INTO providers
		(id, organization_id, name, display_name, category, provider_type, family, kind,
		 enabled, provider_url, client_secret, client_secret2, password, app_secret)
		VALUES (?, ?, 'probe-audit', 'Probe Audit', 'oauth', 'custom', 'identity', 'custom',
		 false, ?, '', '', '', '')`, providerID, orgID, server.URL+"/callback?token=must-not-persist"))

	var unit appuow.TxRunner
	switch db.driver {
	case "pg":
		unit = pguow.New(db.pgPool)
	case "mysql":
		unit = mysqluow.New(db.sqlDB)
	default:
		t.Fatalf("unsupported driver %q", db.driver)
	}
	svc := providers.NewUnifiedService(clock.SystemClock{}, platformuuid.V7Generator{}, unit)
	svc.NetworkPolicy = providers.ProviderNetworkPolicy{AllowPrivateTargets: true}
	scopedCtx := tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterSystem)
	result, err := svc.TestConnection(scopedCtx, providerID, "", orgID, actorID)
	require.NoError(t, err)
	require.True(t, result.Connected)

	count, err := db.scanInt(ctx, db.normalize(`SELECT COUNT(*) FROM records
		WHERE organization_id = ? AND action = 'provider.private_probe'
		  AND resource_id = ? AND actor_id = ?`), orgID, providerID, actorID)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	outboxCount, err := db.scanInt(ctx, db.normalize(`SELECT COUNT(*) FROM outbox
		WHERE organization_id = ? AND event_type = 'provider.private_probe' AND aggregate_id = ?`),
		orgID, providerID)
	require.NoError(t, err)
	require.Equal(t, 1, outboxCount)
}
