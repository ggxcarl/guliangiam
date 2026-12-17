package payments

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recoveryScanner struct {
	batches map[string][]*domain.Refund
	limits  []int
	after   []string
}

func (s *recoveryScanner) ListProcessingAfter(_ context.Context, afterID string, limit int) ([]*domain.Refund, error) {
	s.limits = append(s.limits, limit)
	s.after = append(s.after, afterID)
	return s.batches[afterID], nil
}

type recoveryPaymentRepo struct {
	payments map[string]*domain.Payment
}

func (r *recoveryPaymentRepo) GetByIDForOrganization(_ context.Context, id, organizationID string) (*domain.Payment, error) {
	p := r.payments[id]
	if p == nil || p.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("payment not found")
	}
	return p, nil
}

// Unused Repository methods are provided by embedding the interface; the
// worker must only call the tenant-scoped lookup above.
type recoveryPayments struct {
	domain.Repository
	repo *recoveryPaymentRepo
}

func (r recoveryPayments) GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domain.Payment, error) {
	return r.repo.GetByIDForOrganization(ctx, id, organizationID)
}

func recoveryRefund(id, org, paymentID string, amount float64) *domain.Refund {
	return &domain.Refund{
		ID: id, OrganizationID: org, PaymentID: paymentID, OutRefundNo: "out-" + id,
		Channel: "stripe", Amount: amount, Currency: "USD", State: domain.RefundStateProcessing,
	}
}

func recoveryWorker(scanner RefundRecoveryScanner, payments domain.Repository, gw domain.ChannelGateway, tx RefundTransactionRunner) *RefundRecoveryWorker {
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	return NewRefundRecoveryWorker(scanner, payments, reg, tx, clock.SystemClock{}, 50)
}

func TestRefundRecoveryWorker_QueriesAndFinalizesWithoutRefund(t *testing.T) {
	refund := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {refund}}}
	payment := &domain.Payment{ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1", ChannelOrderNo: "pi_1"}
	payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{"pay-1": payment}}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded, queryRefundNo: "re-1"}
	tx := &recordingRefundTransactions{}
	w := recoveryWorker(scanner, payments, gw, tx)

	err := w.tick(context.Background())
	require.NoError(t, err)
	assert.Zero(t, gw.refundCalls)
	assert.Equal(t, 1, gw.queryCalls)
	require.Len(t, tx.finalizeFromStates, 1)
	assert.Equal(t, domain.RefundStateProcessing, tx.finalizeFromStates[0])
	assert.Equal(t, domain.RefundStateSucceeded, refund.State)
	assert.Equal(t, "re-1", refund.ChannelRefundNo)
	assert.NotNil(t, refund.CompletedAt)
	assert.Equal(t, []string{""}, scanner.after)
}

func TestRefundRecoveryWorker_DoesNotFinalizePendingOrAmountMismatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result *domain.QueryRefundResult
	}{
		{name: "pending", result: &domain.QueryRefundResult{State: domain.AttemptStatePending, Amount: floatPtr(20)}},
		{name: "missing amount", result: &domain.QueryRefundResult{State: domain.AttemptStateSucceeded}},
		{name: "wrong amount", result: &domain.QueryRefundResult{State: domain.AttemptStateSucceeded, Amount: floatPtr(21)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refund := recoveryRefund("01-refund", "org-1", "pay-1", 20)
			scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {refund}}}
			payment := &domain.Payment{ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"}
			payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{"pay-1": payment}}}
			gw := &staticRefundQueryGateway{result: tc.result}
			tx := &recordingRefundTransactions{}
			w := recoveryWorker(scanner, payments, gw, tx)
			require.NoError(t, w.tick(context.Background()))
			assert.Zero(t, tx.finalizeCalls)
		})
	}
}

func TestRefundRecoveryWorker_TenantMismatchStopsItemButContinuesBatch(t *testing.T) {
	first := recoveryRefund("01-refund", "org-1", "pay-foreign", 20)
	second := recoveryRefund("02-refund", "org-1", "pay-2", 20)
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {first, second}}}
	payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{
		"pay-2": {ID: "pay-2", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-2"},
	}}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	tx := &recordingRefundTransactions{}
	w := recoveryWorker(scanner, payments, gw, tx)

	require.NoError(t, w.tick(context.Background()))
	assert.Equal(t, 1, gw.queryCalls, "foreign/missing payment must not reach provider query")
	assert.Equal(t, 1, tx.finalizeCalls)
}

func TestRefundRecoveryWorker_MissingGatewayLeavesProcessing(t *testing.T) {
	refund := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {refund}}}
	payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"},
	}}}
	tx := &recordingRefundTransactions{}
	w := NewRefundRecoveryWorker(scanner, payments, NewGatewayRegistry(), tx, clock.SystemClock{}, 50)
	require.NoError(t, w.tick(context.Background()))
	assert.Zero(t, tx.finalizeCalls)
	assert.Equal(t, domain.RefundStateProcessing, refund.State)
}

func TestRefundRecoveryWorker_QueryErrorLeavesProcessing(t *testing.T) {
	refund := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {refund}}}
	payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"},
	}}}
	gw := &staticRefundQueryGateway{chErr: &domain.ChannelError{Code: "timeout", Category: domain.ErrorCategoryTransient}}
	tx := &recordingRefundTransactions{}
	w := recoveryWorker(scanner, payments, gw, tx)
	require.NoError(t, w.tick(context.Background()))
	assert.Zero(t, tx.finalizeCalls)
	assert.Equal(t, domain.RefundStateProcessing, refund.State)
}

func TestRefundRecoveryWorker_RejectsMismatchedPaymentBeforeQuery(t *testing.T) {
	for _, tc := range []struct {
		name           string
		mutate         func(*domain.Payment)
		refundCurrency string
	}{
		{name: "channel", mutate: func(p *domain.Payment) { p.Provider = "alipay" }, refundCurrency: "USD"},
		{name: "currency", mutate: func(p *domain.Payment) { p.Currency = "CNY" }, refundCurrency: "USD"},
		{name: "empty payment currency", mutate: func(p *domain.Payment) { p.Currency = "" }, refundCurrency: "USD"},
		{name: "empty refund currency", mutate: func(_ *domain.Payment) {}, refundCurrency: ""},
		{name: "order references", mutate: func(p *domain.Payment) { p.OutOrderId = "" }, refundCurrency: "USD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refund := recoveryRefund("01-refund", "org-1", "pay-1", 20)
			refund.Currency = tc.refundCurrency
			scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {refund}}}
			payment := &domain.Payment{ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"}
			tc.mutate(payment)
			payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{"pay-1": payment}}}
			gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
			tx := &recordingRefundTransactions{}
			w := recoveryWorker(scanner, payments, gw, tx)
			require.NoError(t, w.tick(context.Background()))
			assert.Zero(t, gw.queryCalls)
			assert.Zero(t, tx.finalizeCalls)
		})
	}
}

func TestRefundRecoveryWorker_PaginatesByIDAndStopsOnListError(t *testing.T) {
	first := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	second := recoveryRefund("02-refund", "org-1", "pay-2", 20)
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{
		"":          {first, second},
		"02-refund": {},
	}}
	paymentRepo := &recoveryPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"},
		"pay-2": {ID: "pay-2", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-2"},
	}}
	payments := recoveryPayments{repo: paymentRepo}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	tx := &recordingRefundTransactions{}
	w := recoveryWorker(scanner, payments, gw, tx)
	w.BatchSize = 2
	require.NoError(t, w.tick(context.Background()))
	assert.Equal(t, []string{"", "02-refund"}, scanner.after)
	assert.Equal(t, []int{2, 2}, scanner.limits)
	assert.Equal(t, 2, tx.finalizeCalls)

	listErr := apperrors.NewUnavailable("scan unavailable")
	failing := &failingRecoveryScanner{err: listErr}
	w = recoveryWorker(failing, payments, gw, tx)
	err := w.tick(context.Background())
	require.Error(t, err)
}

type failingRecoveryScanner struct{ err error }

func (s *failingRecoveryScanner) ListProcessingAfter(context.Context, string, int) ([]*domain.Refund, error) {
	return nil, s.err
}

func TestRefundRecoveryWorker_CASLossIsSkippedWithoutOverwrite(t *testing.T) {
	refund := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {refund}}}
	payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"},
	}}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	current := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	current.State = domain.RefundStateSucceeded
	current.Revision = 9
	tx := &recordingRefundTransactions{claimCurrent: current}
	w := recoveryWorker(scanner, payments, gw, tx)
	w.tx = &casLossRefundTransactions{recordingRefundTransactions: tx, current: current}
	require.NoError(t, w.tick(context.Background()))
	assert.Equal(t, 1, gw.queryCalls)
	assert.Equal(t, 1, tx.finalizeCalls)
	assert.Equal(t, domain.RefundStateSucceeded, current.State)
}

type casLossRefundTransactions struct {
	*recordingRefundTransactions
	current *domain.Refund
}

func (r *casLossRefundTransactions) FinalizeRefund(_ context.Context, _ string, refund *domain.Refund, fromState string) (*FinalizeRefundOutcome, error) {
	r.finalizeCalls++
	r.finalizeFromStates = append(r.finalizeFromStates, fromState)
	return &FinalizeRefundOutcome{Refund: r.current, Applied: false}, nil
}

func TestRefundRecoveryWorker_ClampsBatchSizeLikeRepositories(t *testing.T) {
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{"": {}}}
	payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{}}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	w := recoveryWorker(scanner, payments, gw, &recordingRefundTransactions{})
	w.BatchSize = 1000
	require.NoError(t, w.tick(context.Background()))
	assert.Equal(t, []int{500}, scanner.limits)
	assert.Empty(t, w.cursor)
}

func TestRefundRecoveryWorker_CursorContinuesAcrossTicksUntilEnd(t *testing.T) {
	first := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	second := recoveryRefund("02-refund", "org-1", "pay-2", 20)
	scanner := &recoveryScanner{batches: map[string][]*domain.Refund{
		"":          {first},
		"01-refund": {second},
		"02-refund": {},
	}}
	payments := recoveryPayments{repo: &recoveryPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"},
		"pay-2": {ID: "pay-2", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-2"},
	}}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	tx := &recordingRefundTransactions{}
	w := recoveryWorker(scanner, payments, gw, tx)
	w.BatchSize = 1
	w.MaxBatchesPerTick = 1
	require.NoError(t, w.tick(context.Background()))
	assert.Equal(t, "01-refund", w.cursor)
	require.NoError(t, w.tick(context.Background()))
	assert.Equal(t, "02-refund", w.cursor)
	require.NoError(t, w.tick(context.Background()))
	assert.Empty(t, w.cursor)
	assert.Equal(t, []string{"", "01-refund", "02-refund"}, scanner.after)
}

type recoveryUoWStub struct {
	scopes        []tenantctx.TenantScope
	finalizeScope tenantctx.TenantScope
	items         []*domain.Refund
}

func (u *recoveryUoWStub) ListProcessingRefunds(ctx context.Context, _ string, _ int) ([]*domain.Refund, error) {
	u.scopes = append(u.scopes, tenantctx.TenantScopeFromContext(ctx))
	return u.items, nil
}

func (u *recoveryUoWStub) PaymentForRefundRecovery(ctx context.Context, _, _ string) (*domain.Payment, error) {
	u.scopes = append(u.scopes, tenantctx.TenantScopeFromContext(ctx))
	return &domain.Payment{ID: "pay-1", OrganizationID: "org-1", Provider: "stripe", Currency: "USD", OutOrderId: "order-1"}, nil
}

type scopeRecordingRefundTx struct {
	*recordingRefundTransactions
	uow *recoveryUoWStub
}

func (r *scopeRecordingRefundTx) FinalizeRefund(ctx context.Context, organizationID string, refund *domain.Refund, fromState string) (*FinalizeRefundOutcome, error) {
	r.uow.finalizeScope = tenantctx.TenantScopeFromContext(ctx)
	return r.recordingRefundTransactions.FinalizeRefund(ctx, organizationID, refund, fromState)
}

func TestRefundRecoveryWorker_UoWPathUsesSystemForScanAndStrictForReadsAndWrites(t *testing.T) {
	refund := recoveryRefund("01-refund", "org-1", "pay-1", 20)
	uow := &recoveryUoWStub{items: []*domain.Refund{refund}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	recording := &recordingRefundTransactions{}
	tx := &scopeRecordingRefundTx{recordingRefundTransactions: recording, uow: uow}
	w := NewRefundRecoveryWorker(nil, nil, newRecoveryRegistry(gw), tx, clock.SystemClock{}, 50).WithUoW(uow)
	require.NoError(t, w.tick(context.Background()))
	require.Len(t, uow.scopes, 2)
	assert.Equal(t, tenantctx.TenantFilterSystem, uow.scopes[0].Mode)
	assert.Equal(t, tenantctx.TenantFilterStrict, uow.scopes[1].Mode)
	assert.Equal(t, "org-1", uow.scopes[1].OrganizationID)
	assert.Equal(t, tenantctx.TenantFilterStrict, uow.finalizeScope.Mode)
	assert.Equal(t, "org-1", uow.finalizeScope.OrganizationID)
}

func newRecoveryRegistry(gw domain.ChannelGateway) *GatewayRegistry {
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	return reg
}

func TestRefundRecoveryWorker_StartStopAndRunError(t *testing.T) {
	var buf lockedBuffer
	w := NewRefundRecoveryWorker(nil, nil, NewGatewayRegistry(), &recordingRefundTransactions{}, clock.SystemClock{}, 1)
	w.Logger = newWorkerExitLogger(&buf)
	w.Interval = time.Hour
	w.runFn = func(context.Context) error { return errors.New("recovery loop exploded") }
	w.Start(context.Background())
	w.Start(context.Background())
	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), "stopped with error") &&
			strings.Contains(buf.String(), "recovery loop exploded")
	}, 2*time.Second, 10*time.Millisecond)
	w.Stop()
	w.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.runFn = nil
	w.Interval = time.Millisecond
	require.ErrorIs(t, w.Run(ctx), context.Canceled)
}

func TestRefundRecoveryWorker_NotFullyWired(t *testing.T) {
	w := &RefundRecoveryWorker{}
	err := w.tick(context.Background())
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnavailable, apperrors.FromError(err).Code)
}

func floatPtr(v float64) *float64 { return &v }

type staticRefundQueryGateway struct {
	queryOnlyRefundGateway
	result *domain.QueryRefundResult
	chErr  *domain.ChannelError
}

func (g *staticRefundQueryGateway) QueryRefund(context.Context, domain.QueryRefundRequest) (*domain.QueryRefundResult, *domain.ChannelError) {
	g.queryCalls++
	return g.result, g.chErr
}
