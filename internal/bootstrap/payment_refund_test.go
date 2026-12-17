package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domainidem "github.com/guliangiam/guliangiam/internal/domain/idempotency"
	httpmiddleware "github.com/guliangiam/guliangiam/internal/platform/middleware"

	apppayments "github.com/guliangiam/guliangiam/internal/app/payments"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainpayments "github.com/guliangiam/guliangiam/internal/domain/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRefundUow 只实现 WithinTransaction，把预置 tx 交给回调；
// 其余 UnitOfWork 能力经嵌入 nil 接口满足类型（不会被调用）。
type fakeRefundUow struct {
	audituow.AuditUOW
	tx      appuow.UnitOfWork
	open    int
	maxOpen int
}

func (f *fakeRefundUow) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	f.open++
	if f.open > f.maxOpen {
		f.maxOpen = f.open
	}
	err := fn(ctx, f.tx)
	f.open--
	return err
}

type txNoCapabilities struct{ appuow.UnitOfWork }

type txPaymentsOnly struct{ appuow.UnitOfWork }

func (txPaymentsOnly) Payments() domainpayments.Repository { return nil }

type refundsNoLock struct{ domainpayments.RefundsRepo }

type txRefundsNoLock struct{ appuow.UnitOfWork }

func (txRefundsNoLock) Payments() domainpayments.Repository { return nil }
func (txRefundsNoLock) Refunds() domainpayments.RefundsRepo { return refundsNoLock{} }

type refundsWithLock struct {
	domainpayments.RefundsRepo
	lockErr error
}

func (r refundsWithLock) LockPaymentForRefund(_ context.Context, _ string) (*domainpayments.LockedPayment, error) {
	return nil, r.lockErr
}

type txFull struct {
	audituow.AuditUOW
	lockErr error
}

func (txFull) Payments() domainpayments.Repository { return nil }
func (t txFull) Refunds() domainpayments.RefundsRepo {
	return refundsWithLock{lockErr: t.lockErr}
}

// BE-C-09：能力缺失必须 fail-closed（500），不允许退化为无锁/无归属校验退款。
func TestRefundExecutor_FailClosedOnMissingCapabilities(t *testing.T) {
	cases := []struct {
		name string
		tx   appuow.UnitOfWork
	}{
		{"no capabilities", txNoCapabilities{}},
		{"payments only", txPaymentsOnly{}},
		{"refunds without row lock", txRefundsNoLock{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executor := refundExecutor{uow: &fakeRefundUow{tx: tc.tx}, registry: apppayments.NewGatewayRegistry()}
			var err error
			withRefundIdempotencyContext(t, func(ctx context.Context) {
				_, err = executor.ExecuteRefund(ctx, "pay-1", "org-1", 5, "")
			})
			require.Error(t, err)
			var appErr *apperrors.Error
			require.True(t, errors.As(err, &appErr))
			assert.Equal(t, 500, appErr.HTTPStatus())
		})
	}
}

// 金额门禁在编排器内先行：amount<=0 → 422，证明编排器确在事务内被构造执行。
func TestRefundExecutor_OrchestratorRunsInsideTx(t *testing.T) {
	executor := refundExecutor{uow: &fakeRefundUow{tx: &txFull{}}, registry: apppayments.NewGatewayRegistry()}
	_, err := executor.ExecuteRefund(context.Background(), "pay-1", "org-1", 0, "")
	require.Error(t, err)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, 422, appErr.HTTPStatus())
}

// 锁错误原样上抛（NotFound → 404），事务回滚由 UoW 负责。
type refundTestGateway struct {
	refundFn func()
}

func (g *refundTestGateway) Metadata() domainpayments.ChannelMetadata {
	return domainpayments.ChannelMetadata{SupportsRefund: true}
}
func (g *refundTestGateway) Charge(context.Context, domainpayments.ChargeRequest) (*domainpayments.ChargeResult, *domainpayments.ChannelError) {
	return nil, nil
}
func (g *refundTestGateway) Query(context.Context, domainpayments.QueryRequest) (*domainpayments.QueryResult, *domainpayments.ChannelError) {
	return nil, nil
}
func (g *refundTestGateway) Refund(context.Context, domainpayments.RefundRequest) (*domainpayments.RefundResult, *domainpayments.ChannelError) {
	g.refundFn()
	return &domainpayments.RefundResult{State: domainpayments.AttemptStateSucceeded}, nil
}
func (g *refundTestGateway) QueryRefund(context.Context, domainpayments.QueryRefundRequest) (*domainpayments.QueryRefundResult, *domainpayments.ChannelError) {
	return nil, nil
}
func (g *refundTestGateway) Close(context.Context, domainpayments.CloseRequest) (*domainpayments.CloseResult, *domainpayments.ChannelError) {
	return nil, nil
}
func (g *refundTestGateway) ParseCallback(context.Context, domainpayments.CallbackRequest) (*domainpayments.CallbackEvent, error) {
	return nil, nil
}
func (g *refundTestGateway) VerifyConfig(context.Context, domainpayments.ChannelConfig) error {
	return nil
}
func (g *refundTestGateway) DownloadStatement(context.Context, domainpayments.StatementRequest) ([]domainpayments.StatementLine, *domainpayments.ChannelError) {
	return nil, nil
}

type lifecyclePayments struct{ domainpayments.Repository }

func (lifecyclePayments) GetByID(context.Context, string) (*domainpayments.Payment, error) {
	return &domainpayments.Payment{ID: "pay-1", OrganizationID: "org-1"}, nil
}

type lifecycleRefunds struct {
	domainpayments.RefundsRepo
	transitions   int
	transitionOK  bool
	current       *domainpayments.Refund
	getErr        error
	transitionErr error
}

func (r *lifecycleRefunds) LockPaymentForRefund(context.Context, string) (*domainpayments.LockedPayment, error) {
	return &domainpayments.LockedPayment{Price: 100, Status: domainpayments.StateSucceeded, Provider: "stripe", Currency: "USD"}, nil
}
func (r *lifecycleRefunds) GetByOutRefundNoForOrganization(context.Context, string, string, string) (*domainpayments.Refund, error) {
	return nil, apperrors.NewNotFound("not found")
}
func (r *lifecycleRefunds) Create(_ context.Context, refund *domainpayments.Refund) error {
	refund.Revision = 1
	return nil
}
func (r *lifecycleRefunds) TransitionStateFrom(_ context.Context, refund *domainpayments.Refund, _ string) (bool, error) {
	r.transitions++
	if r.transitionErr != nil {
		return false, r.transitionErr
	}
	if r.transitionOK {
		return false, nil
	}
	refund.Revision++
	return true, nil
}
func (r *lifecycleRefunds) GetByIDForOrganization(context.Context, string, string) (*domainpayments.Refund, error) {
	return r.current, r.getErr
}

type lifecycleTx struct {
	appuow.UnitOfWork
	refunds *lifecycleRefunds
}

func (l lifecycleTx) Payments() domainpayments.Repository { return lifecyclePayments{} }
func (l lifecycleTx) Refunds() domainpayments.RefundsRepo { return l.refunds }

type refundContextRepo struct{ recordingIdempotencyRepo }

func (r *refundContextRepo) Complete(context.Context, string, domainidem.Status, int, string, string) error {
	return nil
}

func withRefundIdempotencyContext(t *testing.T, run func(context.Context)) {
	t.Helper()
	repo := &refundContextRepo{}
	handler := httpmiddleware.IdempotencyMiddleware(repo, func(context.Context) (string, string) {
		return "org-1", "user-1"
	})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		run(r.Context())
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/pay-1/refund", strings.NewReader(`{"amount":5}`))
	req.Header.Set(httpmiddleware.IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("idempotency middleware status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestRefundExecutor_ChannelRunsAfterPrepareTransactionCloses(t *testing.T) {
	refunds := &lifecycleRefunds{}
	uow := &fakeRefundUow{tx: lifecycleTx{refunds: refunds}}
	called := false
	gateway := &refundTestGateway{refundFn: func() {
		called = true
		assert.Equal(t, 0, uow.open, "provider refund must run outside the UoW")
	}}
	registry := apppayments.NewGatewayRegistry()
	registry.Register("stripe", gateway)
	executor := refundExecutor{uow: uow, registry: registry}
	var out *domainpayments.Refund
	var err error
	withRefundIdempotencyContext(t, func(ctx context.Context) {
		out, err = executor.ExecuteRefund(ctx, "pay-1", "org-1", 5, "")
	})
	require.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, domainpayments.RefundStateSucceeded, out.State)
	assert.Equal(t, 2, refunds.transitions, "claim and finalize are separate CAS transitions")
	assert.Equal(t, 1, uow.maxOpen, "prepare and finalize must not overlap")
}

func TestRefundExecutor_FinalizeBranchesAndMarkFailed(t *testing.T) {
	refund := &domainpayments.Refund{ID: "refund-1", OrganizationID: "org-1", State: domainpayments.RefundStateProcessing}
	t.Run("missing refunds capability", func(t *testing.T) {
		executor := refundExecutor{uow: &fakeRefundUow{tx: txNoCapabilities{}}}
		_, err := executor.FinalizeRefund(context.Background(), "org-1", refund, "requested")
		require.Error(t, err)
	})
	t.Run("transition error", func(t *testing.T) {
		refunds := &lifecycleRefunds{transitionErr: errors.New("db down")}
		executor := refundExecutor{uow: &fakeRefundUow{tx: lifecycleTx{refunds: refunds}}}
		_, err := executor.FinalizeRefund(context.Background(), "org-1", refund, "requested")
		require.Error(t, err)
	})
	t.Run("lost transition returns current", func(t *testing.T) {
		current := &domainpayments.Refund{ID: "refund-1", OrganizationID: "org-1", State: domainpayments.RefundStateSucceeded}
		refunds := &lifecycleRefunds{transitionOK: true, current: current}
		executor := refundExecutor{uow: &fakeRefundUow{tx: lifecycleTx{refunds: refunds}}}
		out, err := executor.FinalizeRefund(context.Background(), "org-1", refund, "requested")
		require.NoError(t, err)
		assert.False(t, out.Applied)
		assert.Same(t, current, out.Refund)
	})
	t.Run("lost transition reload error", func(t *testing.T) {
		refunds := &lifecycleRefunds{transitionOK: true, getErr: errors.New("read down")}
		executor := refundExecutor{uow: &fakeRefundUow{tx: lifecycleTx{refunds: refunds}}}
		_, err := executor.FinalizeRefund(context.Background(), "org-1", refund, "requested")
		require.Error(t, err)
	})
	t.Run("mark failed uses supplied source state", func(t *testing.T) {
		refunds := &lifecycleRefunds{}
		executor := refundExecutor{uow: &fakeRefundUow{tx: lifecycleTx{refunds: refunds}}}
		err := executor.MarkRefundFailed(context.Background(), "org-1", refund, "processing", "TIMEOUT", "unknown")
		require.NoError(t, err)
		assert.Equal(t, domainpayments.RefundStateFailed, refund.State)
		require.NotNil(t, refund.ErrorCode)
		assert.Equal(t, "TIMEOUT", *refund.ErrorCode)
		assert.Equal(t, 1, refunds.transitions)
	})
}

type recoveryScopeRefunds struct {
	domainpayments.RefundsRepo
	scannedScope tenantctx.TenantScope
}

func (r *recoveryScopeRefunds) ListProcessingAfter(ctx context.Context, _ string, _ int) ([]*domainpayments.Refund, error) {
	r.scannedScope = tenantctx.TenantScopeFromContext(ctx)
	return []*domainpayments.Refund{}, nil
}

type recoveryScopePayments struct {
	domainpayments.Repository
	readScope tenantctx.TenantScope
}

func (r *recoveryScopePayments) GetByIDForOrganization(ctx context.Context, _, _ string) (*domainpayments.Payment, error) {
	r.readScope = tenantctx.TenantScopeFromContext(ctx)
	return &domainpayments.Payment{}, nil
}

type recoveryScopeTx struct {
	appuow.UnitOfWork
	refunds  *recoveryScopeRefunds
	payments *recoveryScopePayments
}

func (tx recoveryScopeTx) Refunds() domainpayments.RefundsRepo { return tx.refunds }
func (tx recoveryScopeTx) Payments() domainpayments.Repository { return tx.payments }

func TestRefundRecoveryUoW_UsesSystemScanAndStrictPaymentRead(t *testing.T) {
	refunds := &recoveryScopeRefunds{}
	payments := &recoveryScopePayments{}
	uow := &fakeRefundUow{tx: recoveryScopeTx{refunds: refunds, payments: payments}}
	adapter := refundRecoveryUoW{uow: uow}

	_, err := adapter.ListProcessingRefunds(context.Background(), "cursor", 50)
	require.NoError(t, err)
	assert.Equal(t, tenantctx.TenantFilterSystem, refunds.scannedScope.Mode)
	assert.Empty(t, refunds.scannedScope.OrganizationID)

	_, err = adapter.PaymentForRefundRecovery(context.Background(), "pay-1", "org-1")
	require.NoError(t, err)
	assert.Equal(t, tenantctx.TenantFilterStrict, payments.readScope.Mode)
	assert.Equal(t, "org-1", payments.readScope.OrganizationID)
	assert.Equal(t, 1, uow.maxOpen)
}

func TestRefundRecoveryUoW_FailsClosedWithoutScanner(t *testing.T) {
	adapter := refundRecoveryUoW{uow: &fakeRefundUow{tx: lifecycleTx{refunds: &lifecycleRefunds{}}}}
	_, err := adapter.ListProcessingRefunds(context.Background(), "", 50)
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnimplemented, apperrors.FromError(err).Code)
}

func TestRefundExecutor_PropagatesLockError(t *testing.T) {
	executor := refundExecutor{
		uow:      &fakeRefundUow{tx: &txFull{lockErr: apperrors.NewNotFound("payment not found")}},
		registry: apppayments.NewGatewayRegistry(),
	}
	var err error
	withRefundIdempotencyContext(t, func(ctx context.Context) {
		_, err = executor.ExecuteRefund(ctx, "pay-1", "org-1", 5, "")
	})
	require.Error(t, err)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, 404, appErr.HTTPStatus())
}
