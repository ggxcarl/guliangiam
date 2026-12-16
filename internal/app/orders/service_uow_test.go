package orders

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	commerceuow "github.com/guliangiam/guliangiam/internal/app/uow/commerce"
	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	"github.com/guliangiam/guliangiam/internal/domain/orders"
	ordersmock "github.com/guliangiam/guliangiam/internal/domain/orders/mock"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	pgorders "github.com/guliangiam/guliangiam/internal/infra/postgres/orders"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestNewService_orders(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uowMock := audituow.NewAuditUnitOfWork(ctrl)
	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, uowMock)
	assert.NotNil(t, svc)
	assert.NotNil(t, svc.UOW)
}

func TestListOrders_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uowMock := audituow.NewCommerceAuditUnitOfWork(ctrl)
	repo := ordersmock.NewMockRepository(ctrl)
	svc := Service{Clock: clock.SystemClock{}, UUID: platformuuid.V7Generator{}, UOW: uowMock}

	uowMock.EXPECT().Orders().Return(repo)
	repo.EXPECT().List(gomock.Any(), gomock.Any()).Return([]*orders.Order{}, int64(0), nil)

	items, total, err := svc.ListOrders(context.Background(), ListOrdersQuery{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Equal(t, int64(0), total)
}

func TestListOrders_Error(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uowMock := audituow.NewCommerceAuditUnitOfWork(ctrl)
	repo := ordersmock.NewMockRepository(ctrl)
	svc := Service{Clock: clock.SystemClock{}, UUID: platformuuid.V7Generator{}, UOW: uowMock}

	uowMock.EXPECT().Orders().Return(repo)
	repo.EXPECT().List(gomock.Any(), gomock.Any()).Return(nil, int64(0), assert.AnError)

	_, _, err := svc.ListOrders(context.Background(), ListOrdersQuery{Page: 1, PageSize: 10})
	assert.Error(t, err)
}

type enqueueFailureUOW struct {
	appuow.UnitOfWork
}

func (u enqueueFailureUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return u.UnitOfWork.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		return fn(ctx, enqueueFailureUOW{UnitOfWork: tx})
	})
}

func (u enqueueFailureUOW) Orders() orders.Repository {
	return u.UnitOfWork.(interface{ Orders() orders.Repository }).Orders()
}

func (u enqueueFailureUOW) Outbox() domainoutbox.Repository {
	return failingEnqueueRepository{Repository: u.UnitOfWork.Outbox()}
}

type failingEnqueueRepository struct {
	domainoutbox.Repository
}

func (failingEnqueueRepository) Enqueue(context.Context, *domainoutbox.OutboxEvent) error {
	return errors.New("injected outbox failure")
}

// TestOrderTransitionAuditOutboxPostgres is opt-in L6 evidence for the order
// state transition boundary. It uses a real PG transaction and audit hash-chain
// writer; the failing UOW wraps the transaction handle, not just the outer
// factory, so the order UPDATE and audit INSERT have to roll back.
func TestOrderTransitionAuditOutboxPostgres(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GIAM_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is required for real PostgreSQL order audit/outbox evidence")
	}
	parsed, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	if !strings.Contains(parsed.ConnConfig.Database, "_verify") {
		t.Fatalf("GIAM_TEST_PG_DSN must target a *_verify database, got %q", parsed.ConnConfig.Database)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, parsed)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))

	var role string
	var superuser, bypassRLS bool
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT current_user, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&role, &superuser, &bypassRLS))
	if !superuser && !bypassRLS {
		t.Fatalf("GIAM_TEST_PG_DSN role %q must bypass RLS for this raw-pool fixture", role)
	}

	orgID := uuid.NewString()
	slug := "order-audit-" + strings.ReplaceAll(orgID, "-", "")
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $3)`,
		orgID, slug, "order audit disposable")
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		for _, query := range []string{
			`DELETE FROM guliangiam.records WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.outbox WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.orders WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.organizations WHERE id = $1::uuid`,
		} {
			if _, cleanupErr := pool.Exec(cleanupCtx, query, orgID); cleanupErr != nil {
				t.Errorf("cleanup %s failed: %v", query, cleanupErr)
			}
		}
	})

	baseUOW := postgresuow.New(pool, pool)
	svc := Service{
		Clock:       fakeClock{fixedTime: time.Now().UTC()},
		UOW:         commerceuow.NewUnitOfWork(baseUOW),
		PaymentPort: testPaymentPort{},
	}
	createPendingOrder := func(t *testing.T, orderID string) *orders.Order {
		t.Helper()
		now := time.Now().UTC().Truncate(time.Microsecond)
		order := &orders.Order{
			ID: orderID, OrganizationID: orgID,
			Name: "audit-order-" + orderID, DisplayName: "audit order",
			State: orders.StatePaymentPending, TradeNo: "trade-" + orderID,
			Price: 10, Currency: "USD", Revision: 1, CreatedAt: now, UpdatedAt: now,
		}
		require.NoError(t, pgorders.NewRepository(pool).Create(ctx, order))
		return order
	}

	t.Run("commit and duplicate callback", func(t *testing.T) {
		orderID := uuid.NewString()
		order := createPendingOrder(t, orderID)

		require.NoError(t, svc.NotifyOrderPayment(ctx, order.TradeNo, "alipay", "TRADE_SUCCESS", 10, "USD"))
		require.NoError(t, svc.NotifyOrderPayment(ctx, order.TradeNo, "alipay", "TRADE_SUCCESS", 10, "USD"))

		var state string
		var revision int64
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT status, revision FROM guliangiam.orders WHERE id = $1::uuid`, orderID,
		).Scan(&state, &revision))
		assert.Equal(t, orders.StatePaid, state)
		assert.Equal(t, int64(2), revision)

		var auditCount, outboxCount int
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT count(*) FROM guliangiam.records
			 WHERE resource_id = $1 AND action = 'order.updated'
			   AND metadata->>'fromState' = 'payment_pending'
			   AND metadata->>'toState' = 'paid'
			   AND metadata->>'channel' = 'alipay'`, orderID,
		).Scan(&auditCount))
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT count(*) FROM guliangiam.outbox
			 WHERE aggregate_id = $1 AND event_type = 'order.updated'
			   AND payload->>'fromState' = 'payment_pending'
			   AND payload->>'toState' = 'paid'`, orderID,
		).Scan(&outboxCount))
		assert.Equal(t, 1, auditCount)
		assert.Equal(t, 1, outboxCount)
	})

	t.Run("outbox failure rolls back order and audit", func(t *testing.T) {
		orderID := uuid.NewString()
		order := createPendingOrder(t, orderID)
		failingSvc := svc
		failingSvc.UOW = commerceuow.NewUnitOfWork(enqueueFailureUOW{UnitOfWork: baseUOW})

		err := failingSvc.NotifyOrderPayment(ctx, order.TradeNo, "alipay", "TRADE_SUCCESS", 10, "USD")
		require.Error(t, err)

		var state string
		var revision int64
		var paidAt *time.Time
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT status, revision, paid_at FROM guliangiam.orders WHERE id = $1::uuid`, orderID,
		).Scan(&state, &revision, &paidAt))
		assert.Equal(t, orders.StatePaymentPending, state)
		assert.Equal(t, int64(1), revision)
		assert.Nil(t, paidAt)

		var auditCount, outboxCount int
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT count(*) FROM guliangiam.records WHERE resource_id = $1`, orderID,
		).Scan(&auditCount))
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT count(*) FROM guliangiam.outbox WHERE aggregate_id = $1`, orderID,
		).Scan(&outboxCount))
		assert.Zero(t, auditCount)
		assert.Zero(t, outboxCount)
	})
}

func TestAnonymousNotifyOrderPaymentPostgresRLS(t *testing.T) {
	ownerDSN := strings.TrimSpace(os.Getenv("GIAM_TEST_PG_DSN"))
	appDSN := strings.TrimSpace(os.Getenv("GIAM_TEST_PG_APP_DSN"))
	if ownerDSN == "" || appDSN == "" {
		t.Skip("GIAM_TEST_PG_DSN and GIAM_TEST_PG_APP_DSN are required for anonymous callback RLS evidence")
	}
	ownerConfig, err := pgxpool.ParseConfig(ownerDSN)
	require.NoError(t, err)
	appConfig, err := pgxpool.ParseConfig(appDSN)
	require.NoError(t, err)
	for name, cfg := range map[string]*pgxpool.Config{"owner": ownerConfig, "app": appConfig} {
		if !strings.Contains(cfg.ConnConfig.Database, "_verify") {
			t.Fatalf("%s DSN must target a *_verify database, got %q", name, cfg.ConnConfig.Database)
		}
	}
	require.Equal(t, ownerConfig.ConnConfig.Database, appConfig.ConnConfig.Database,
		"owner and app DSNs must point at the same isolated database")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	owner, err := pgxpool.NewWithConfig(ctx, ownerConfig)
	require.NoError(t, err)
	t.Cleanup(owner.Close)
	appPool, err := pgxpool.NewWithConfig(ctx, appConfig)
	require.NoError(t, err)
	t.Cleanup(appPool.Close)
	require.NoError(t, owner.Ping(ctx))
	require.NoError(t, appPool.Ping(ctx))

	var appSuper, appBypass bool
	require.NoError(t, appPool.QueryRow(ctx,
		`SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&appSuper, &appBypass))
	require.False(t, appSuper || appBypass, "app DSN must use a NOBYPASSRLS role for this evidence")

	orgID := uuid.NewString()
	slug := "order-anon-" + strings.ReplaceAll(orgID, "-", "")
	_, err = owner.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $3)`,
		orgID, slug, "anonymous callback disposable")
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		for _, query := range []string{
			`DELETE FROM guliangiam.records WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.outbox WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.orders WHERE organization_id = $1::uuid`,
			`DELETE FROM guliangiam.organizations WHERE id = $1::uuid`,
		} {
			if _, cleanupErr := owner.Exec(cleanupCtx, query, orgID); cleanupErr != nil {
				t.Errorf("cleanup %s failed: %v", query, cleanupErr)
			}
		}
	})

	now := time.Now().UTC().Truncate(time.Microsecond)
	orderID := uuid.NewString()
	tradeNo := "trade-anon-" + orderID
	order := &orders.Order{
		ID: orderID, OrganizationID: orgID, Name: "anon-callback-order", DisplayName: "anon callback",
		State: orders.StatePaymentPending, TradeNo: tradeNo,
		Price: 10, Currency: "USD", Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, pgorders.NewRepository(owner).Create(ctx, order))

	svc := Service{
		Clock:       fakeClock{fixedTime: now},
		UOW:         commerceuow.NewUnitOfWork(postgresuow.New(appPool, appPool)),
		PaymentPort: testPaymentPort{},
	}
	// Deliberately bare context: this is the anonymous gateway path, with no
	// session tenant or trusted organization attached by middleware.
	require.NoError(t, svc.NotifyOrderPayment(context.Background(), tradeNo, "alipay", "TRADE_SUCCESS", 10, "USD"))

	var state string
	var revision int64
	require.NoError(t, owner.QueryRow(ctx,
		`SELECT status, revision FROM guliangiam.orders WHERE id = $1::uuid`, orderID,
	).Scan(&state, &revision))
	assert.Equal(t, orders.StatePaid, state)
	assert.Equal(t, int64(2), revision)
	var auditCount, outboxCount int
	require.NoError(t, owner.QueryRow(ctx,
		`SELECT count(*) FROM guliangiam.records WHERE resource_id = $1 AND action = 'order.updated'`, orderID,
	).Scan(&auditCount))
	require.NoError(t, owner.QueryRow(ctx,
		`SELECT count(*) FROM guliangiam.outbox WHERE aggregate_id = $1 AND event_type = 'order.updated'`, orderID,
	).Scan(&outboxCount))
	assert.Equal(t, 1, auditCount)
	assert.Equal(t, 1, outboxCount)

	t.Run("foreign tenant cannot resolve the callback trade", func(t *testing.T) {
		foreignOrgID := uuid.NewString()
		foreignSlug := "order-foreign-" + strings.ReplaceAll(foreignOrgID, "-", "")
		_, err := owner.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $3)`,
			foreignOrgID, foreignSlug, "anonymous callback foreign tenant")
		require.NoError(t, err)
		t.Cleanup(func() {
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
			defer cleanupCancel()
			_, _ = owner.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id = $1::uuid`, foreignOrgID)
		})

		foreignOrderID := uuid.NewString()
		foreignTradeNo := "trade-foreign-" + foreignOrderID
		foreignOrder := &orders.Order{
			ID: foreignOrderID, OrganizationID: orgID, Name: "foreign-callback-target", DisplayName: "foreign target",
			State: orders.StatePaymentPending, TradeNo: foreignTradeNo,
			Price: 10, Currency: "USD", Revision: 1, CreatedAt: now, UpdatedAt: now,
		}
		require.NoError(t, pgorders.NewRepository(owner).Create(ctx, foreignOrder))
		foreignCtx := tenantctx.WithTenantScope(context.Background(), foreignOrgID, "", tenantctx.TenantFilterStrict)
		err = svc.NotifyOrderPayment(foreignCtx, foreignTradeNo, "alipay", "TRADE_SUCCESS", 10, "USD")
		require.Error(t, err)

		var state string
		var revision int64
		require.NoError(t, owner.QueryRow(ctx,
			`SELECT status, revision FROM guliangiam.orders WHERE id = $1::uuid`, foreignOrderID,
		).Scan(&state, &revision))
		assert.Equal(t, orders.StatePaymentPending, state)
		assert.Equal(t, int64(1), revision)
		var auditCount, outboxCount int
		require.NoError(t, owner.QueryRow(ctx,
			`SELECT count(*) FROM guliangiam.records WHERE resource_id = $1`, foreignOrderID,
		).Scan(&auditCount))
		require.NoError(t, owner.QueryRow(ctx,
			`SELECT count(*) FROM guliangiam.outbox WHERE aggregate_id = $1`, foreignOrderID,
		).Scan(&outboxCount))
		assert.Zero(t, auditCount)
		assert.Zero(t, outboxCount)
	})
}
