package payments

import (
	"context"
	"errors"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── stub payments repo (already in callback_pipeline_test.go) ────────────
// 使用上面已定义的 stubPaymentsRepo + stubReceiptsRepo + stubGateway

// stubRefundsRepo
type stubRefundsRepo struct {
	createErr         error
	updateErr         error
	transitionChanged *bool
	claimChanged      *bool
	current           *domain.Refund
	created           *domain.Refund
	updated           *domain.Refund
	byOutRefundNo     *domain.Refund
	fromStates        []string
	transitionCalls   int
}

func (s *stubRefundsRepo) Create(ctx context.Context, r *domain.Refund) error {
	s.created = r
	return s.createErr
}
func (s *stubRefundsRepo) GetByID(ctx context.Context, id string) (*domain.Refund, error) {
	return nil, errors.New("not found")
}
func (s *stubRefundsRepo) GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domain.Refund, error) {
	if s.current != nil {
		return s.current, nil
	}
	return nil, errors.New("not found")
}
func (s *stubRefundsRepo) GetByOutRefundNo(ctx context.Context, channel, outRefundNo string) (*domain.Refund, error) {
	return nil, errors.New("not found")
}
func (s *stubRefundsRepo) GetByOutRefundNoForOrganization(_ context.Context, _, _, _ string) (*domain.Refund, error) {
	if s.byOutRefundNo != nil {
		return s.byOutRefundNo, nil
	}
	return nil, apperrors.NewNotFound("not found")
}
func (s *stubRefundsRepo) ListByPayment(ctx context.Context, paymentID string) ([]*domain.Refund, error) {
	return nil, nil
}
func (s *stubRefundsRepo) ListByPaymentForOrganization(ctx context.Context, paymentID, organizationID string) ([]*domain.Refund, error) {
	return nil, nil
}
func (s *stubRefundsRepo) List(ctx context.Context, orgID string, limit, offset int) ([]*domain.Refund, int64, error) {
	return nil, 0, nil
}
func (s *stubRefundsRepo) Update(ctx context.Context, r *domain.Refund) error {
	s.updated = r
	return s.updateErr
}
func (s *stubRefundsRepo) TransitionStateFrom(ctx context.Context, r *domain.Refund, fromState string) (bool, error) {
	s.updated = r
	s.fromStates = append(s.fromStates, fromState)
	s.transitionCalls++
	if fromState == domain.RefundStateRequested && s.claimChanged != nil {
		return *s.claimChanged, s.updateErr
	}
	if fromState == domain.RefundStateProcessing && s.transitionChanged != nil {
		return *s.transitionChanged, s.updateErr
	}
	return true, s.updateErr
}

// ─── ChargeOrchestrator ────────────────────────────────────────────────────

// 测试 Charge 状态门禁（不依赖 stub.Charge 实现）
func TestChargeOrchestrator_StateGate(t *testing.T) {
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			State:          domain.StateSucceeded, // 已完成 → 不能再 charge
			Provider:       "stripe",
		},
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	o := NewChargeOrchestrator(clock.SystemClock{}, uuid.V7Generator{}, payments, reg, stubChannelConfigs{cfg: activeChannelConfig()}, newStubChargeRunner(payments))
	_, err := o.Execute(context.Background(), "pay-1", "org-1")
	if err == nil {
		t.Fatal("expected state gate error for non-created payment")
	}
}

func TestChargeOrchestrator_WrongOrg(t *testing.T) {
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-other",
			State:          domain.StateCreated,
			Provider:       "stripe",
		},
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	o := NewChargeOrchestrator(clock.SystemClock{}, uuid.V7Generator{}, payments, reg, stubChannelConfigs{cfg: activeChannelConfig()}, newStubChargeRunner(payments))
	_, err := o.Execute(context.Background(), "pay-1", "org-1")
	if err == nil {
		t.Fatal("expected Forbidden error for wrong org")
	}
}

func TestChargeOrchestrator_ChannelUnavailable(t *testing.T) {
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			State:          domain.StateCreated,
			Provider:       "unknown-channel",
		},
	}
	reg := NewGatewayRegistry() // empty

	o := NewChargeOrchestrator(clock.SystemClock{}, uuid.V7Generator{}, payments, reg, stubChannelConfigs{cfg: activeChannelConfig()}, newStubChargeRunner(payments))
	_, err := o.Execute(context.Background(), "pay-1", "org-1")
	if err != domain.ErrChannelUnavailable {
		t.Errorf("err = %v, want ErrChannelUnavailable", err)
	}
}

// ─── RefundOrchestrator ────────────────────────────────────────────────────

func TestRefundOrchestrator_InvalidAmount(t *testing.T) {
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-1"}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 0, "")
	if err == nil {
		t.Fatal("expected error for zero amount")
	}

	_, err = o.Execute(context.Background(), "pay-1", "org-1", -1.0, "")
	if err == nil {
		t.Fatal("expected error for negative amount")
	}
}

func TestRefundOrchestrator_MissingIdempotencyKeyFailsClosed(t *testing.T) {
	lockCalled := false
	refs := &stubRefundsRepo{}
	o := &RefundOrchestrator{
		Payments: refundOrgPayments("org-1"), Refunds: refs,
		LockPayment: func(context.Context, string) (*domain.LockedPayment, error) {
			lockCalled = true
			return nil, nil
		},
	}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 10, "")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodePreconditionRequired, apperrors.FromError(err).Code)
	assert.False(t, lockCalled)
	assert.Nil(t, refs.created)

	prepared, err := o.PrepareLocal(context.Background(), "pay-1", "org-1", 10, "", "")
	require.Error(t, err)
	assert.Nil(t, prepared)
	assert.Equal(t, apperrors.CodePreconditionRequired, apperrors.FromError(err).Code)
	assert.False(t, lockCalled)
}

func TestRefundOrchestrator_LockPaymentError(t *testing.T) {
	lockCalled := false
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-2",
		LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
			lockCalled = true
			return nil, errors.New("lock failed")
		},
	}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 10.0, "")
	if err == nil {
		t.Fatal("expected lock error")
	}
	if !lockCalled {
		t.Error("LockPayment should be called")
	}
}

func TestRefundOrchestrator_NonSettledPayment(t *testing.T) {
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-3",
		Payments:       refundOrgPayments("org-1"),
		LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{Price: 100, Status: domain.StateProcessing}, nil
		},
	}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 10.0, "")
	if err == nil {
		t.Fatal("expected error for non-settled payment")
	}
}

func TestRefundOrchestrator_ExceedsAvailable(t *testing.T) {
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-4",
		Payments:       refundOrgPayments("org-1"),
		Refunds:        &stubRefundsRepo{},
		LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{RefundedAmount: 30, RefundingAmount: 5, Price: 100, Status: domain.StateSucceeded}, nil // 可用额度 65
		},
	}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 70.0, "")
	if err == nil {
		t.Fatal("expected error for exceeding available")
	}
}

func TestRefundOrchestrator_Success(t *testing.T) {
	refs := &stubRefundsRepo{}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-5",
		UUID:           uuid.V7Generator{},
		Clock:          clock.SystemClock{},
		Payments:       refundOrgPayments("org-1"),
		Refunds:        refs,
		Registry:       reg,
		LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{
				RefundedAmount: 30, RefundingAmount: 5, Price: 100,
				Status: domain.StateSucceeded, Provider: "stripe",
				OutTradeNo: "order-1", ChannelOrderNo: "ch-1", Currency: "USD",
			}, nil // 可用额度 65
		},
	}
	refund, err := o.Execute(context.Background(), "pay-1", "org-1", 50.0, "test refund")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if refund == nil {
		t.Fatal("expected refund")
	}
	if refund.Amount != 50.0 {
		t.Errorf("amount = %v, want 50", refund.Amount)
	}
	if refund.Channel != "stripe" {
		t.Errorf("channel = %s, want stripe", refund.Channel)
	}
	if refund.State != domain.RefundStateSucceeded {
		t.Errorf("state = %s, want succeeded", refund.State)
	}
	if refund.OutRefundNo == "" {
		t.Error("OutRefundNo should be set")
	}
	if refs.updated == nil || refs.updated.State != domain.RefundStateSucceeded {
		t.Errorf("persisted refund not advanced to succeeded: %+v", refs.updated)
	}
}

func TestRefundOrchestrator_StaleResultReturnsConflictAndCurrentRefund(t *testing.T) {
	changed := false
	current := &domain.Refund{ID: "current-refund", OrganizationID: "org-1", State: domain.RefundStateProcessing, Revision: 4}
	refs := &stubRefundsRepo{transitionChanged: &changed, current: current}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-6",
		UUID:           uuid.V7Generator{}, Clock: clock.SystemClock{},
		Payments: refundOrgPayments("org-1"), Refunds: refs, Registry: reg,
		LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{Price: 100, Status: domain.StateSucceeded, Provider: "stripe"}, nil
		},
	}
	refund, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodePreconditionFailed, apperrors.FromError(err).Code)
	assert.Same(t, current, refund, "lost transition must not return the stale channel result as success")
	assert.Equal(t, int64(4), apperrors.FromError(err).Meta["revision"])
}

func TestRefundOrchestrator_TransitionTypedErrorPreservesStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code apperrors.Code
	}{
		{name: "revision conflict", err: apperrors.NewRevisionMismatch("refund", 4), code: apperrors.CodePreconditionFailed},
		{name: "cross tenant or missing", err: apperrors.NewNotFound("refund not found"), code: apperrors.CodeNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refs := &stubRefundsRepo{updateErr: tc.err}
			reg := NewGatewayRegistry()
			reg.Register("stripe", &stubGateway{})
			o := &RefundOrchestrator{
				IdempotencyKey: "refund-test-key-refund_test-7",
				UUID:           uuid.V7Generator{}, Clock: clock.SystemClock{},
				Payments: refundOrgPayments("org-1"), Refunds: refs, Registry: reg,
				LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
					return &domain.LockedPayment{Price: 100, Status: domain.StateSucceeded, Provider: "stripe"}, nil
				},
			}
			_, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
			assert.Equal(t, tc.code, apperrors.FromError(err).Code)
		})
	}
}

func TestRefundOrchestrator_ChannelFailureMarksRefundFailed(t *testing.T) {
	refs := &stubRefundsRepo{}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{
		refundFunc: func(ctx context.Context, req domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
			return nil, &domain.ChannelError{Code: "INSUFFICIENT_FUNDS", Message: "balance too low", Category: domain.ErrorCategoryPermanent}
		},
	})
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-8",
		UUID:           uuid.V7Generator{},
		Clock:          clock.SystemClock{},
		Payments:       refundOrgPayments("org-1"),
		Refunds:        refs,
		Registry:       reg,
		LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{Price: 100, Status: domain.StateSucceeded, Provider: "stripe"}, nil
		},
	}
	if _, err := o.Execute(context.Background(), "pay-1", "org-1", 20.0, ""); err == nil {
		t.Fatal("expected channel failure error")
	}
	if refs.updated == nil {
		t.Fatal("failed refund was not persisted")
	}
	if refs.updated.State != domain.RefundStateFailed {
		t.Errorf("state = %s, want failed", refs.updated.State)
	}
	if refs.updated.ErrorCode == nil || *refs.updated.ErrorCode != "INSUFFICIENT_FUNDS" {
		t.Errorf("error code = %v, want INSUFFICIENT_FUNDS", refs.updated.ErrorCode)
	}
	if refs.updated.CompletedAt == nil {
		t.Error("CompletedAt should be set for a terminal state")
	}
}

func TestRefundOrchestrator_ChannelUnavailable(t *testing.T) {
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_test-9",
		Payments:       refundOrgPayments("org-1"),
		Refunds:        &stubRefundsRepo{},
		Registry:       NewGatewayRegistry(),
		LockPayment: func(ctx context.Context, paymentID string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{Price: 100, Status: domain.StateSucceeded, Provider: "unknown"}, nil
		},
	}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 10.0, "")
	if err != domain.ErrChannelUnavailable {
		t.Fatalf("err = %v, want ErrChannelUnavailable", err)
	}
}

type stubChargeTx struct {
	repo   domain.Repository
	audits []ChargeAuditEvent
}

func (t *stubChargeTx) PaymentRepo() domain.Repository { return t.repo }

func (t *stubChargeTx) EmbedAudit(ctx context.Context, event ChargeAuditEvent) error {
	t.audits = append(t.audits, event)
	return nil
}

type stubChargeRunner struct{ tx *stubChargeTx }

func (r stubChargeRunner) WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx ChargeTx) error) error {
	return fn(ctx, r.tx)
}

func newStubChargeRunner(repo domain.Repository) stubChargeRunner {
	return stubChargeRunner{tx: &stubChargeTx{repo: repo}}
}

type stubChannelConfigs struct {
	cfg *domain.PayChannelConfig
	err error
}

func (s stubChannelConfigs) ResolveActive(ctx context.Context, organizationID, channel string) (*domain.PayChannelConfig, error) {
	return s.cfg, s.err
}

func activeChannelConfig() *domain.PayChannelConfig {
	return &domain.PayChannelConfig{Status: domain.ChannelConfigStatusActive}
}

func TestChargeOrchestrator_ChannelNotActivated(t *testing.T) {
	payments := &stubPaymentsRepo{
		payment: &domain.Payment{
			ID:             "pay-1",
			OrganizationID: "org-1",
			State:          domain.StateCreated,
			Provider:       "stripe",
		},
	}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{})

	o := NewChargeOrchestrator(clock.SystemClock{}, uuid.V7Generator{}, payments, reg, stubChannelConfigs{cfg: &domain.PayChannelConfig{Status: domain.ChannelConfigStatusDraft}}, newStubChargeRunner(payments))
	_, err := o.Execute(context.Background(), "pay-1", "org-1")
	if err == nil {
		t.Fatal("expected not-activated error for draft channel config")
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodePaymentChannelNotActivated {
		t.Fatalf("code = %s, want %s", code, apperrors.CodePaymentChannelNotActivated)
	}
}
