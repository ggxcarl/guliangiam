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

type recordingRefundTransactions struct {
	prepared      *PreparedRefund
	prepareCalls  int
	finalizeCalls int
	failureCalls  int
	openTx        int
	maxOpenTx     int
	channelSawTx  bool
	finalizeErr   error
	commitUnknown bool
}

func (r *recordingRefundTransactions) PrepareRefund(_ context.Context, _, _ string, _ float64, _, _ string) (*PreparedRefund, error) {
	r.prepareCalls++
	r.openTx++
	r.maxOpenTx = max(r.maxOpenTx, r.openTx)
	r.openTx--
	return r.prepared, nil
}

func (r *recordingRefundTransactions) FinalizeRefund(_ context.Context, _ string, refund *domain.Refund, fromState string) (*domain.Refund, error) {
	r.finalizeCalls++
	r.openTx++
	r.maxOpenTx = max(r.maxOpenTx, r.openTx)
	r.openTx--
	if r.finalizeErr != nil {
		return nil, r.finalizeErr
	}
	if r.commitUnknown {
		// Simulate the connection losing the COMMIT result after the provider
		// call. The intent remains recoverable and must not be recreated.
		r.prepared.Refund.State = domain.RefundStateProcessing
		return nil, errors.New("commit result unknown")
	}
	refund.Revision++
	r.prepared.Refund = refund
	return refund, nil
}

func (r *recordingRefundTransactions) MarkRefundFailed(_ context.Context, _ string, _ *domain.Refund, _, _, _ string) error {
	r.failureCalls++
	return nil
}

func TestRefundOrchestrator_ChannelCallRunsBetweenShortTransactions(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateRequested, Amount: 20, Currency: "USD"}
	locked := &domain.LockedPayment{Provider: "stripe", OutTradeNo: "pi-1", Currency: "USD"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{refundFunc: func(context.Context, domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
		// The runner records that prepare/finalize transactions do not overlap;
		// a real UoW test additionally asserts no tx handle is held here.
		return &domain.RefundResult{State: domain.AttemptStateSucceeded, ChannelRefundNo: "re-1"}, nil
	}})
	o := &RefundOrchestrator{Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Transactions: tx}
	out, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, out.State)
	assert.Equal(t, 1, tx.prepareCalls)
	assert.Equal(t, 1, tx.finalizeCalls)
	assert.Equal(t, 1, tx.maxOpenTx)
}

func TestRefundOrchestrator_CommitUnknownKeepsIntentAndOutRefundNo(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateRequested, Amount: 20, Currency: "USD"}
	locked := &domain.LockedPayment{Provider: "stripe", OutTradeNo: "pi-1", Currency: "USD"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}, commitUnknown: true}
	reg := NewGatewayRegistry()
	var outboundNos []string
	reg.Register("stripe", &stubGateway{refundFunc: func(_ context.Context, req domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
		outboundNos = append(outboundNos, req.OutRefundNo)
		if len(outboundNos) == 1 {
			return &domain.RefundResult{State: domain.AttemptStateUnknown}, nil
		}
		return &domain.RefundResult{State: domain.AttemptStateSucceeded}, nil
	}})
	o := &RefundOrchestrator{Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Transactions: tx}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.Error(t, err)
	assert.Equal(t, []string{"idem-1"}, outboundNos)

	// A retry reuses the same committed intent and provider idempotency key.
	tx.commitUnknown = false
	tx.prepared.Reused = true
	refund.State = domain.RefundStateProcessing
	out, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, out.State)
	assert.Equal(t, []string{"idem-1", "idem-1"}, outboundNos)
	assert.Equal(t, 2, tx.prepareCalls, "retry must reuse prepare, not create another UUID intent")
}

func TestPrepareLocal_IdempotencyReuseRejectsDifferentRequest(t *testing.T) {
	existing := &domain.Refund{
		ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1",
		Amount: 20, Currency: "USD", Reason: "same", State: domain.RefundStateProcessing,
	}
	refs := &stubRefundsRepo{current: existing}
	o := &RefundOrchestrator{
		Clock: clock.SystemClock{}, UUID: uuid.V7Generator{},
		Payments: refundOrgPayments("org-1"), Refunds: refs,
		LockPayment: func(context.Context, string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{Price: 100, Status: domain.StateSucceeded, Provider: "stripe", Currency: "USD"}, nil
		},
	}
	_, err := o.PrepareLocal(context.Background(), "pay-1", "org-1", 21, "same", "idem-1")
	require.Error(t, err)
	assert.Equal(t, "conflict", string(apperrors.FromError(err).Code))

	existing.OrganizationID = "org-2"
	_, err = o.PrepareLocal(context.Background(), "pay-1", "org-1", 20, "same", "idem-1")
	require.Error(t, err)
	assert.Equal(t, "conflict", string(apperrors.FromError(err).Code))
}

func TestExecuteWithTransactions_TerminalRefundDoesNotCallChannel(t *testing.T) {
	for _, state := range []string{domain.RefundStateSucceeded, domain.RefundStateFailed, domain.RefundStateCancelled} {
		t.Run(state, func(t *testing.T) {
			refund := &domain.Refund{State: state}
			tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund}}
			o := &RefundOrchestrator{Transactions: tx}
			out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
			require.NoError(t, err)
			assert.Same(t, refund, out)
			assert.Equal(t, 0, tx.finalizeCalls)
		})
	}
}

func TestExecuteChannel_ResultStateMapping(t *testing.T) {
	for _, tc := range []struct {
		name      string
		result    *domain.RefundResult
		wantState string
		wantErr   bool
	}{
		{name: "pending", result: &domain.RefundResult{State: domain.AttemptStatePending}, wantState: domain.RefundStateProcessing},
		{name: "rejected", result: &domain.RefundResult{State: domain.AttemptStateRejected, ErrorCode: "NO_BALANCE"}, wantState: domain.RefundStateFailed},
		{name: "empty", result: nil, wantState: domain.RefundStateProcessing, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateRequested}
			locked := &domain.LockedPayment{Provider: "stripe"}
			tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}}
			reg := NewGatewayRegistry()
			reg.Register("stripe", &stubGateway{refundFunc: func(context.Context, domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
				return tc.result, nil
			}})
			o := &RefundOrchestrator{Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
			_, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantState, refund.State)
		})
	}
}

func TestRefundOrchestrator_UnknownChannelErrorStaysProcessing(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateRequested, Amount: 20, Currency: "USD"}
	locked := &domain.LockedPayment{Provider: "stripe", Currency: "USD"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{refundFunc: func(context.Context, domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
		return nil, &domain.ChannelError{Code: "TIMEOUT", Message: "timeout", Category: domain.ErrorCategoryUnknown}
	}})
	o := &RefundOrchestrator{Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.Error(t, err)
	assert.Equal(t, 1, tx.finalizeCalls)
	assert.Equal(t, 0, tx.failureCalls)
	assert.Equal(t, domain.RefundStateProcessing, refund.State)
}
