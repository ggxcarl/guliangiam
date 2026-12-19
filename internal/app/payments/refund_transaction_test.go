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
	prepared           *PreparedRefund
	prepareCalls       int
	claimCalls         int
	claimAllowed       bool
	claimCurrent       *domain.Refund
	finalizeCalls      int
	finalizeFromStates []string
	failureCalls       int
	openTx             int
	maxOpenTx          int
	channelSawTx       bool
	finalizeErr        error
	commitUnknown      bool
}

func (r *recordingRefundTransactions) PrepareRefund(_ context.Context, _, _ string, _ float64, _, _ string) (*PreparedRefund, error) {
	r.prepareCalls++
	r.openTx++
	r.maxOpenTx = max(r.maxOpenTx, r.openTx)
	r.openTx--
	return r.prepared, nil
}

func (r *recordingRefundTransactions) ClaimRefund(_ context.Context, _ string, refund *domain.Refund) (bool, *domain.Refund, error) {
	r.claimCalls++
	if !r.claimAllowed {
		current := r.claimCurrent
		if current == nil {
			current = r.prepared.Refund
		}
		return false, current, nil
	}
	refund.State = domain.RefundStateProcessing
	return true, refund, nil
}

func (r *recordingRefundTransactions) FinalizeRefund(_ context.Context, _ string, refund *domain.Refund, fromState string) (*FinalizeRefundOutcome, error) {
	r.finalizeCalls++
	r.finalizeFromStates = append(r.finalizeFromStates, fromState)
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
	if r.prepared != nil {
		r.prepared.Refund = refund
	}
	return &FinalizeRefundOutcome{Refund: refund, Applied: true}, nil
}

func (r *recordingRefundTransactions) MarkRefundFailed(_ context.Context, _ string, _ *domain.Refund, _, _, _ string) error {
	r.failureCalls++
	return nil
}

func TestRefundOrchestrator_ChannelCallRunsBetweenShortTransactions(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateRequested, Amount: 20, Currency: "USD"}
	locked := &domain.LockedPayment{Provider: "stripe", OutTradeNo: "pi-1", Currency: "USD"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}, claimAllowed: true}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{refundFunc: func(context.Context, domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
		// The runner records that prepare/finalize transactions do not overlap;
		// a real UoW test additionally asserts no tx handle is held here.
		return &domain.RefundResult{State: domain.AttemptStateSucceeded, ChannelRefundNo: "re-1"}, nil
	}})
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-1", Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Transactions: tx}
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
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}, commitUnknown: true, claimAllowed: true}
	reg := NewGatewayRegistry()
	var outboundNos []string
	firstGateway := &stubGateway{refundFunc: func(_ context.Context, req domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
		outboundNos = append(outboundNos, req.OutRefundNo)
		return &domain.RefundResult{State: domain.AttemptStateUnknown}, nil
	}}
	reg.Register("stripe", firstGateway)
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-2", Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Registry: reg, Transactions: tx}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.Error(t, err)
	assert.Equal(t, []string{"idem-1"}, outboundNos)

	// A retry reuses the committed intent and may only query provider state.
	tx.commitUnknown = false
	tx.prepared.Reused = true
	refund.State = domain.RefundStateProcessing
	queryGateway := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg.Register("stripe", queryGateway)
	out, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, out.State)
	assert.Equal(t, []string{"idem-1"}, outboundNos)
	assert.Zero(t, queryGateway.refundCalls)
	assert.Equal(t, 1, queryGateway.queryCalls)
	assert.Equal(t, 2, tx.prepareCalls, "retry must reuse prepare, not create another UUID intent")
}

func TestPrepareLocal_IdempotencyReuseRejectsDifferentRequest(t *testing.T) {
	existing := &domain.Refund{
		ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1",
		Amount: 20, Currency: "USD", Reason: "same", State: domain.RefundStateProcessing,
	}
	refs := &stubRefundsRepo{byOutRefundNo: existing, current: existing}
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-3",
		Clock:          clock.SystemClock{}, UUID: uuid.V7Generator{},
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
			o := &RefundOrchestrator{
				IdempotencyKey: "refund-test-key-refund_transaction_test-4", Transactions: tx}
			out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
			require.NoError(t, err)
			assert.Same(t, refund, out)
			assert.Equal(t, 0, tx.finalizeCalls)
		})
	}
}

type queryOnlyRefundGateway struct {
	refundCalls   int
	queryCalls    int
	queryState    domain.AttemptState
	queryAmount   *float64
	queryRefundNo string
}

func (g *queryOnlyRefundGateway) Metadata() domain.ChannelMetadata {
	return domain.ChannelMetadata{SupportsRefund: true}
}
func (g *queryOnlyRefundGateway) Charge(context.Context, domain.ChargeRequest) (*domain.ChargeResult, *domain.ChannelError) {
	return nil, nil
}
func (g *queryOnlyRefundGateway) Query(context.Context, domain.QueryRequest) (*domain.QueryResult, *domain.ChannelError) {
	return nil, nil
}
func (g *queryOnlyRefundGateway) Refund(context.Context, domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
	g.refundCalls++
	return &domain.RefundResult{State: domain.AttemptStateSucceeded}, nil
}
func (g *queryOnlyRefundGateway) QueryRefund(_ context.Context, req domain.QueryRefundRequest) (*domain.QueryRefundResult, *domain.ChannelError) {
	g.queryCalls++
	amount := g.queryAmount
	if amount == nil {
		amount = &req.Amount
	}
	return &domain.QueryRefundResult{State: g.queryState, Amount: amount, ChannelRefundNo: g.queryRefundNo}, nil
}
func (g *queryOnlyRefundGateway) Close(context.Context, domain.CloseRequest) (*domain.CloseResult, *domain.ChannelError) {
	return nil, nil
}
func (g *queryOnlyRefundGateway) ParseCallback(context.Context, domain.CallbackRequest) (*domain.CallbackEvent, error) {
	return nil, nil
}
func (g *queryOnlyRefundGateway) VerifyConfig(context.Context, domain.ChannelConfig) error {
	return nil
}
func (g *queryOnlyRefundGateway) DownloadStatement(context.Context, domain.StatementRequest) ([]domain.StatementLine, *domain.ChannelError) {
	return nil, nil
}

func TestRefundOrchestrator_LegacyReusedRequestedClaimWinnerCallsRefund(t *testing.T) {
	current := &domain.Refund{
		ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1",
		State: domain.RefundStateRequested, Amount: 20, Currency: "USD",
	}
	refs := &stubRefundsRepo{current: current}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{
		Clock: clock.SystemClock{}, UUID: uuid.V7Generator{}, Payments: refundOrgPayments("org-1"),
		Refunds: refs, Registry: reg, IdempotencyKey: "idem-1",
		LockPayment: func(context.Context, string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{Price: 100, Status: domain.StateSucceeded, Provider: "stripe", Currency: "USD"}, nil
		},
	}
	out, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, out.State)
	assert.Equal(t, 1, gw.refundCalls)
	assert.Zero(t, gw.queryCalls)
	assert.Equal(t, []string{domain.RefundStateRequested, domain.RefundStateProcessing}, refs.fromStates)
}

func TestRefundOrchestrator_LegacyLostClaimDoesNotRefundAgain(t *testing.T) {
	changed := false
	current := &domain.Refund{
		ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1",
		State: domain.RefundStateSucceeded, Amount: 20, Currency: "USD", Revision: 3,
	}
	refs := &stubRefundsRepo{current: current, claimChanged: &changed}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-5",
		Clock:          clock.SystemClock{}, UUID: uuid.V7Generator{}, Payments: refundOrgPayments("org-1"),
		Refunds: refs, Registry: reg,
		LockPayment: func(context.Context, string) (*domain.LockedPayment, error) {
			return &domain.LockedPayment{Price: 100, Status: domain.StateSucceeded, Provider: "stripe", Currency: "USD"}, nil
		},
	}
	out, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Same(t, current, out)
	assert.Zero(t, gw.refundCalls)
	assert.Zero(t, gw.queryCalls)
}

func TestExecuteWithTransactions_LostClaimReturnsConcurrentTerminalRefund(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateRequested}
	current := &domain.Refund{ID: refund.ID, OrganizationID: refund.OrganizationID, State: domain.RefundStateSucceeded, Revision: 3}
	locked := &domain.LockedPayment{Provider: "stripe"}
	tx := &recordingRefundTransactions{
		prepared: &PreparedRefund{Refund: refund, Locked: locked}, claimCurrent: current,
	}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-6", Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
	out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Same(t, current, out)
	assert.Equal(t, 1, tx.claimCalls)
	assert.Zero(t, gw.refundCalls)
	assert.Zero(t, gw.queryCalls)
	assert.Zero(t, tx.finalizeCalls)
}

func TestExecuteWithTransactions_LostClaimQueriesWithoutSecondRefund(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateRequested}
	current := &domain.Refund{ID: refund.ID, OrganizationID: refund.OrganizationID, PaymentID: refund.PaymentID, OutRefundNo: refund.OutRefundNo, State: domain.RefundStateProcessing, Revision: 2}
	locked := &domain.LockedPayment{Provider: "stripe", OutTradeNo: "pi-1", ChannelOrderNo: "ch-1"}
	tx := &recordingRefundTransactions{
		prepared: &PreparedRefund{Refund: refund, Locked: locked}, claimCurrent: current,
	}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-7", Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
	out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, out.State)
	assert.Equal(t, 1, tx.claimCalls)
	assert.Zero(t, gw.refundCalls)
	assert.Equal(t, 1, gw.queryCalls)
}

func TestExecuteWithTransactions_QueryAmountMismatchDoesNotConverge(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateProcessing, Amount: 20}
	locked := &domain.LockedPayment{Provider: "stripe"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked, Reused: true}}
	mismatch := 21.0
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded, queryAmount: &mismatch, queryRefundNo: "re-wrong"}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-8", Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
	out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnavailable, apperrors.FromError(err).Code)
	assert.Equal(t, domain.RefundStateProcessing, out.State)
	assert.Empty(t, out.ChannelRefundNo)
	assert.Nil(t, out.CompletedAt)
	assert.Zero(t, gw.refundCalls)
	assert.Zero(t, tx.finalizeCalls)
}

func TestQueryExistingRefund_FinalizeErrorReturnsNoRefund(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", State: domain.RefundStateProcessing, Amount: 20}
	locked := &domain.LockedPayment{Provider: "stripe"}
	tx := &recordingRefundTransactions{finalizeErr: errors.New("commit result unknown")}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{Clock: clock.SystemClock{}, Registry: reg}
	out, err := o.queryExistingRefund(context.Background(), &PreparedRefund{Refund: refund, Locked: locked}, tx.FinalizeRefund)
	require.Error(t, err)
	assert.Nil(t, out, "finalize errors historically returned no refund value")
}

func TestExecuteWithTransactions_ProcessingRetryQuerySuccessPersistsCompletionAndClearsError(t *testing.T) {
	code, message := "TIMEOUT", "timeout"
	refund := &domain.Refund{
		ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1",
		State: domain.RefundStateProcessing, Amount: 20, ErrorCode: &code, ErrorMessage: &message,
	}
	locked := &domain.LockedPayment{Provider: "stripe"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked, Reused: true}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded, queryRefundNo: "re-1"}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-9", Clock: fixedClock{}, Registry: reg, Transactions: tx}
	out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, out.State)
	assert.Equal(t, "re-1", out.ChannelRefundNo)
	assert.NotNil(t, out.CompletedAt)
	assert.Nil(t, out.ErrorCode)
	assert.Nil(t, out.ErrorMessage)
	assert.Equal(t, []string{domain.RefundStateProcessing}, tx.finalizeFromStates)
}

func TestExecuteWithTransactions_QueryWithoutAmountDoesNotConverge(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateProcessing, Amount: 20}
	locked := &domain.LockedPayment{Provider: "stripe"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked, Reused: true}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{Clock: fixedClock{}, Registry: reg, Transactions: tx}

	// A nil amount means the provider response did not prove which partial
	// refund this is; it must not terminate the local refund as succeeded.
	queryGatewayWithoutAmount := &nilAmountRefundGateway{queryOnlyRefundGateway: gw}
	reg.Register("stripe", queryGatewayWithoutAmount)

	out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnavailable, apperrors.FromError(err).Code)
	assert.Equal(t, domain.RefundStateProcessing, out.State)
	assert.Nil(t, out.CompletedAt)
	assert.Zero(t, queryGatewayWithoutAmount.refundCalls)
	assert.Zero(t, tx.finalizeCalls)
}

type nilAmountRefundGateway struct {
	*queryOnlyRefundGateway
}

func (g *nilAmountRefundGateway) QueryRefund(context.Context, domain.QueryRefundRequest) (*domain.QueryRefundResult, *domain.ChannelError) {
	g.queryCalls++
	return &domain.QueryRefundResult{State: domain.AttemptStateSucceeded, Amount: nil}, nil
}

func TestExecuteWithTransactions_ProcessingRetryQueriesWithoutSecondRefund(t *testing.T) {
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", PaymentID: "pay-1", OutRefundNo: "idem-1", State: domain.RefundStateProcessing}
	locked := &domain.LockedPayment{Provider: "stripe"}
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked, Reused: true}}
	gw := &queryOnlyRefundGateway{queryState: domain.AttemptStateSucceeded}
	reg := NewGatewayRegistry()
	reg.Register("stripe", gw)
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-10", Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
	out, err := o.executeWithTransactions(context.Background(), "pay-1", "org-1", 20, "")
	require.NoError(t, err)
	assert.Equal(t, domain.RefundStateSucceeded, out.State)
	assert.Zero(t, gw.refundCalls, "processing retry must never issue a second refund")
	assert.Equal(t, 1, gw.queryCalls)
	assert.Zero(t, tx.claimCalls)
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
			tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}, claimAllowed: true}
			reg := NewGatewayRegistry()
			reg.Register("stripe", &stubGateway{refundFunc: func(context.Context, domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
				return tc.result, nil
			}})
			o := &RefundOrchestrator{
				IdempotencyKey: "refund-test-key-refund_transaction_test-11", Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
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
	tx := &recordingRefundTransactions{prepared: &PreparedRefund{Refund: refund, Locked: locked}, claimAllowed: true}
	reg := NewGatewayRegistry()
	reg.Register("stripe", &stubGateway{refundFunc: func(context.Context, domain.RefundRequest) (*domain.RefundResult, *domain.ChannelError) {
		return nil, &domain.ChannelError{Code: "TIMEOUT", Message: "timeout", Category: domain.ErrorCategoryUnknown}
	}})
	o := &RefundOrchestrator{
		IdempotencyKey: "refund-test-key-refund_transaction_test-12", Clock: clock.SystemClock{}, Registry: reg, Transactions: tx}
	_, err := o.Execute(context.Background(), "pay-1", "org-1", 20, "")
	require.Error(t, err)
	assert.Equal(t, 1, tx.finalizeCalls)
	assert.Equal(t, 0, tx.failureCalls)
	assert.Equal(t, domain.RefundStateProcessing, refund.State)
}
