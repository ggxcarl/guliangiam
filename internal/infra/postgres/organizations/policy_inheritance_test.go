package organizations

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

type fakeMFAPolicyPool struct {
	t        *testing.T
	conn     *fakeMFAPolicyConn
	acquired int
}

func (p *fakeMFAPolicyPool) Acquire(ctx context.Context) (mfaPolicyConn, error) {
	p.acquired++
	assert.Equal(p.t, tenantctx.TenantFilterSystem, tenantctx.TenantScopeFromContext(ctx).Mode)
	return p.conn, nil
}

type fakeMFAPolicyConn struct {
	*shared.MockDBTX
	released int
}

func (c *fakeMFAPolicyConn) Release() { c.released++ }

func TestGetMFAPolicyOrganizationUsesSystemScopedRootConnection(t *testing.T) {
	conn := &fakeMFAPolicyConn{MockDBTX: &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, _ string, _ ...any) pgx.Row {
			assert.Equal(t, tenantctx.TenantFilterSystem, tenantctx.TenantScopeFromContext(ctx).Mode)
			return shared.NewMockRow([]any{"root-org", "", []byte(`[{"name":"TOTP","rule":"Disabled"}]`)}, nil)
		},
	}}
	pool := &fakeMFAPolicyPool{t: t, conn: conn}
	repo := Repository{policyPool: pool}

	snapshot, err := repo.GetMFAPolicyOrganization(context.Background(), "root-org")
	require.NoError(t, err)
	require.NotNil(t, snapshot)
	assert.Equal(t, "root-org", snapshot.ID)
	require.Len(t, snapshot.MfaItems, 1)
	assert.Equal(t, "Disabled", snapshot.MfaItems[0].Rule)
	assert.Equal(t, 1, pool.acquired)
	assert.Equal(t, 1, conn.released)
}

func TestGetMFAPolicyOrganizationWithoutPoolKeepsCallerScope(t *testing.T) {
	var observed tenantctx.TenantFilterMode
	db := &shared.MockDBTX{QueryRowFn: func(ctx context.Context, _ string, _ ...any) pgx.Row {
		observed = tenantctx.TenantScopeFromContext(ctx).Mode
		return shared.NewMockRow([]any{"child-org", "root-org", []byte(`[]`)}, nil)
	}}
	repo := Repository{db: db}
	memberCtx := tenantctx.WithTenantScope(context.Background(), "child-org", "", tenantctx.TenantFilterStrict)

	snapshot, err := repo.GetMFAPolicyOrganization(memberCtx, "child-org")
	require.NoError(t, err)
	assert.Equal(t, "root-org", snapshot.ParentID)
	assert.Equal(t, tenantctx.TenantFilterStrict, observed)
}
