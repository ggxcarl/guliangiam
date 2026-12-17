package payments

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// RefundRecoveryScanner is the optional global scanning capability implemented
// by the PG/MySQL refund repositories. It must only return processing refunds
// ordered by id ascending and use the transaction's system scope on PostgreSQL.
type RefundRecoveryScanner interface {
	ListProcessingAfter(ctx context.Context, afterID string, limit int) ([]*domain.Refund, error)
}

// RefundRecoveryPaymentReader loads a payment inside the refund organization's
// strict tenant scope. Implementations must apply the organization predicate.
type RefundRecoveryPaymentReader interface {
	GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domain.Payment, error)
}

// RefundRecoveryUoW opens short transactions for the scanner, tenant-scoped
// payment reads and final CAS writes. It deliberately has no transaction held
// across provider network calls.
type RefundRecoveryUoW interface {
	ListProcessingRefunds(ctx context.Context, afterID string, limit int) ([]*domain.Refund, error)
	PaymentForRefundRecovery(ctx context.Context, paymentID, organizationID string) (*domain.Payment, error)
}

// RefundRecoveryWorker performs read-only provider reconciliation for refunds
// left in processing after a timeout, process crash or lost COMMIT result.
// It never calls ChannelGateway.Refund and never recreates a refund intent.
type RefundRecoveryWorker struct {
	scanner  RefundRecoveryScanner
	payments RefundRecoveryPaymentReader
	registry *GatewayRegistry
	tx       RefundTransactionRunner
	clock    clock.Clock
	uow      RefundRecoveryUoW

	Interval          time.Duration
	BatchSize         int
	MaxBatchesPerTick int
	Logger            *slog.Logger

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc

	cursorMu sync.Mutex
	cursor   string

	runFn func(context.Context) error
}

// NewRefundRecoveryWorker constructs a worker whose scanner and payment reader
// are the repositories bound to the current short UoW. Production composition
// wraps those callbacks with RefundRecoveryUoW. The direct scanner/payments
// arguments keep focused application tests independent from a database.
func NewRefundRecoveryWorker(
	scanner RefundRecoveryScanner,
	payments domain.Repository,
	registry *GatewayRegistry,
	tx RefundTransactionRunner,
	clk clock.Clock,
	batch int,
) *RefundRecoveryWorker {
	if batch <= 0 {
		batch = 50
	}
	return &RefundRecoveryWorker{
		scanner: scanner, payments: payments, registry: registry, tx: tx, clock: clk,
		Interval: time.Minute, BatchSize: batch, MaxBatchesPerTick: 20,
		Logger: slog.Default().With("component", "payments-refund-recovery"),
	}
}

// WithUoW installs short-transaction boundaries for production. The scanner
// and payment reader are then resolved from each transaction, while the
// direct fields remain useful for deterministic tests.
func (w *RefundRecoveryWorker) WithUoW(uow RefundRecoveryUoW) *RefundRecoveryWorker {
	w.uow = uow
	return w
}

func (w *RefundRecoveryWorker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	if w.Interval <= 0 {
		w.Interval = time.Minute
	}
	if w.Logger == nil {
		w.Logger = slog.Default().With("component", "payments-refund-recovery")
	}
	w.running = true
	parent := ctx
	if parent == nil {
		parent = context.Background()
	}
	runCtx, cancel := context.WithCancel(parent)
	w.cancel = cancel
	w.mu.Unlock()

	run := w.Run
	if w.runFn != nil {
		run = w.runFn
	}
	runWorkerLoop(runCtx, w.Logger, "payments-refund-recovery", run)
	w.Logger.Info("payments refund recovery worker started", "interval", w.Interval.String())
}

func (w *RefundRecoveryWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	if w.cancel != nil {
		w.cancel()
	}
	w.running = false
	if w.Logger != nil {
		w.Logger.Info("payments refund recovery worker stopped")
	}
}

func (w *RefundRecoveryWorker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := w.tick(ctx); err != nil && w.Logger != nil {
				w.Logger.Error("payments refund recovery tick failed", "error", err)
			}
		}
	}
}

func (w *RefundRecoveryWorker) tick(ctx context.Context) error {
	if w == nil || w.registry == nil || w.tx == nil || w.clock == nil {
		return apperrors.NewUnavailable("refund recovery worker is not fully wired")
	}
	batch := w.BatchSize
	if batch <= 0 {
		batch = 50
	}
	// Keep the worker's short-page decision identical to both repositories,
	// which clamp oversized limits to 500.
	if batch > 500 {
		batch = 500
	}
	maxBatches := w.MaxBatchesPerTick
	if maxBatches <= 0 {
		maxBatches = 20
	}
	w.cursorMu.Lock()
	afterID := w.cursor
	w.cursorMu.Unlock()
	reachedEnd := false
	for page := 0; page < maxBatches; page++ {
		items, err := w.listProcessing(ctx, afterID, batch)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			afterID = ""
			reachedEnd = true
			break
		}
		for _, refund := range items {
			if refund == nil {
				continue
			}
			if err := w.recoverOne(ctx, refund); err != nil && w.Logger != nil {
				// A malformed/foreign/unsupported record must not stop the
				// cursor or starve the remaining processing refunds.
				w.Logger.Warn("refund recovery item skipped",
					"refund_id", refund.ID, "payment_id", refund.PaymentID,
					"organization_id", refund.OrganizationID, "error", err)
			}
			if refund.ID > afterID {
				afterID = refund.ID
			}
		}
		if len(items) < batch {
			afterID = ""
			reachedEnd = true
			break
		}
		if afterID == "" {
			return apperrors.NewInternal("refund recovery scanner returned an empty id")
		}
	}
	w.cursorMu.Lock()
	if reachedEnd {
		w.cursor = ""
	} else {
		w.cursor = afterID
	}
	w.cursorMu.Unlock()
	return nil
}

func (w *RefundRecoveryWorker) listProcessing(ctx context.Context, afterID string, limit int) ([]*domain.Refund, error) {
	if w.uow != nil {
		return w.uow.ListProcessingRefunds(tenantctx.System(ctx), afterID, limit)
	}
	if w.scanner == nil {
		return nil, apperrors.NewUnavailable("refund recovery scanner is not wired")
	}
	return w.scanner.ListProcessingAfter(tenantctx.System(ctx), afterID, limit)
}

func (w *RefundRecoveryWorker) recoverOne(ctx context.Context, refund *domain.Refund) error {
	if refund.State != domain.RefundStateProcessing {
		return apperrors.NewConflict("refund recovery scanned a non-processing refund")
	}
	if strings.TrimSpace(refund.ID) == "" || strings.TrimSpace(refund.OrganizationID) == "" ||
		strings.TrimSpace(refund.PaymentID) == "" || strings.TrimSpace(refund.OutRefundNo) == "" {
		return apperrors.NewInvalidArgument("refund recovery record is missing id/organization/payment/out_refund_no")
	}

	orgCtx := tenantctx.WithTenantScope(ctx, refund.OrganizationID, "", tenantctx.TenantFilterStrict)
	payment, err := w.loadPayment(orgCtx, refund.PaymentID, refund.OrganizationID)
	if err != nil {
		return err
	}
	if payment == nil || payment.OrganizationID != refund.OrganizationID || payment.ID != refund.PaymentID {
		return apperrors.NewNotFound("refund recovery payment organization mismatch")
	}
	if payment.Provider != refund.Channel {
		return apperrors.NewConflict("refund channel does not match payment provider")
	}
	if strings.TrimSpace(payment.Currency) == "" || strings.TrimSpace(refund.Currency) == "" ||
		!strings.EqualFold(strings.TrimSpace(payment.Currency), strings.TrimSpace(refund.Currency)) {
		return apperrors.NewConflict("refund and payment currencies must both be present and match")
	}
	if strings.TrimSpace(payment.OutOrderId) == "" && strings.TrimSpace(payment.ChannelOrderNo) == "" {
		return apperrors.NewUnavailable("payment lacks both merchant and channel order references")
	}

	orch := &RefundOrchestrator{Clock: w.clock, Registry: w.registry}
	prepared := &PreparedRefund{
		Refund: refund,
		Locked: &domain.LockedPayment{
			Provider: payment.Provider, OutTradeNo: payment.OutOrderId,
			ChannelOrderNo: payment.ChannelOrderNo, Currency: payment.Currency,
		},
	}
	// Keep the final CAS in the same strict tenant scope as the payment read.
	// The scan context is system, and reusing it here would make the PG UoW
	// run the refund UPDATE without the target organization's RLS GUC.
	outcome, _, err := orch.queryExistingRefundOutcome(orgCtx, prepared, w.tx.FinalizeRefund)
	if err != nil {
		return err
	}
	if outcome != nil && !outcome.Applied && w.Logger != nil {
		w.Logger.Debug("refund recovery CAS skipped because state changed concurrently",
			"refund_id", refund.ID, "organization_id", refund.OrganizationID)
	}
	return nil
}

func (w *RefundRecoveryWorker) loadPayment(ctx context.Context, paymentID, organizationID string) (*domain.Payment, error) {
	if w.uow != nil {
		return w.uow.PaymentForRefundRecovery(ctx, paymentID, organizationID)
	}
	if w.payments == nil {
		return nil, apperrors.NewUnavailable("refund recovery payment reader is not wired")
	}
	return w.payments.GetByIDForOrganization(ctx, paymentID, organizationID)
}
