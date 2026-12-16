package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/app/providers"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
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
