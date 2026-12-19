package bootstrap

import (
	"context"

	apppayments "github.com/guliangiam/guliangiam/internal/app/payments"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainpayments "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/middleware"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// refundExecutor is the composition-root adapter for the refund use case.
// Prepare and finalize use separate UoW transactions; the provider network
// call happens between them while no database transaction/row lock is held.
type refundExecutor struct {
	uow      appuow.UnitOfWork
	registry *apppayments.GatewayRegistry
}

var _ apppayments.RefundExecutor = refundExecutor{}
var _ apppayments.RefundTransactionRunner = refundExecutor{}

func (e refundExecutor) orchestrator(tx appuow.UnitOfWork) (*apppayments.RefundOrchestrator, error) {
	paymentsProvider, ok := tx.(interface {
		Payments() domainpayments.Repository
	})
	if !ok {
		return nil, apperrors.NewInternal("refund unavailable: transaction lacks payments repository")
	}
	refundsProvider, ok := tx.(interface {
		Refunds() domainpayments.RefundsRepo
	})
	if !ok {
		return nil, apperrors.NewInternal("refund unavailable: transaction lacks refunds repository")
	}
	refunds := refundsProvider.Refunds()
	locker, ok := refunds.(interface {
		LockPaymentForRefund(ctx context.Context, paymentID string) (*domainpayments.LockedPayment, error)
	})
	if !ok {
		return nil, apperrors.NewInternal("refund unavailable: refunds repository lacks row lock")
	}
	return &apppayments.RefundOrchestrator{
		Clock: clock.SystemClock{}, UUID: platformuuid.V7Generator{},
		Payments: paymentsProvider.Payments(), Refunds: refunds, Registry: e.registry,
		LockPayment: locker.LockPaymentForRefund,
	}, nil
}

func (e refundExecutor) ExecuteRefund(ctx context.Context, paymentID, organizationID string, amount float64, reason string) (*domainpayments.Refund, error) {
	// Validate amount before opening a transaction, matching the app use case.
	// Repository/lock capabilities are checked inside PrepareRefund's UoW.
	orch := &apppayments.RefundOrchestrator{
		Clock: clock.SystemClock{}, UUID: platformuuid.V7Generator{}, Registry: e.registry,
		Transactions: e, IdempotencyKey: middleware.IdempotencyKeyFromContext(ctx),
	}
	return orch.Execute(ctx, paymentID, organizationID, amount, reason)
}

func (e refundExecutor) PrepareRefund(ctx context.Context, paymentID, organizationID string, amount float64, reason, idempotencyKey string) (*apppayments.PreparedRefund, error) {
	var out *apppayments.PreparedRefund
	err := e.uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		orch, err := e.orchestrator(tx)
		if err != nil {
			return err
		}
		prepared, err := orch.PrepareLocal(txCtx, paymentID, organizationID, amount, reason, idempotencyKey)
		if err != nil {
			return err
		}
		out = prepared
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (e refundExecutor) ClaimRefund(ctx context.Context, organizationID string, refund *domainpayments.Refund) (bool, *domainpayments.Refund, error) {
	refund.State = domainpayments.RefundStateProcessing
	refund.UpdatedAt = clock.SystemClock{}.Now()
	changed := false
	var current *domainpayments.Refund
	err := e.uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		refundsProvider, ok := tx.(interface {
			Refunds() domainpayments.RefundsRepo
		})
		if !ok {
			return apperrors.NewInternal("refund unavailable: transaction lacks refunds repository")
		}
		refunds := refundsProvider.Refunds()
		var err error
		changed, err = refunds.TransitionStateFrom(txCtx, refund, domainpayments.RefundStateRequested)
		if err != nil {
			return err
		}
		if !changed {
			current, err = refunds.GetByIDForOrganization(txCtx, refund.ID, organizationID)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return false, nil, err
	}
	if changed {
		current = refund
	}
	return changed, current, nil
}

func (e refundExecutor) FinalizeRefund(ctx context.Context, organizationID string, refund *domainpayments.Refund, fromState string) (*apppayments.FinalizeRefundOutcome, error) {
	var out *domainpayments.Refund
	applied := false
	err := e.uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		refundsProvider, ok := tx.(interface {
			Refunds() domainpayments.RefundsRepo
		})
		if !ok {
			return apperrors.NewInternal("refund unavailable: transaction lacks refunds repository")
		}
		refunds := refundsProvider.Refunds()
		changed, err := refunds.TransitionStateFrom(txCtx, refund, fromState)
		if err != nil {
			return err
		}
		applied = changed
		if !changed {
			current, err := refunds.GetByIDForOrganization(txCtx, refund.ID, organizationID)
			if err != nil {
				return err
			}
			out = current
			return nil
		}
		out = refund
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &apppayments.FinalizeRefundOutcome{Refund: out, Applied: applied}, nil
}

func (e refundExecutor) MarkRefundFailed(ctx context.Context, organizationID string, refund *domainpayments.Refund, fromState, code, message string) error {
	refund.State = domainpayments.RefundStateFailed
	if code != "" {
		c := code
		refund.ErrorCode = &c
	}
	if message != "" {
		m := message
		refund.ErrorMessage = &m
	}
	now := clock.SystemClock{}.Now()
	refund.CompletedAt = &now
	refund.UpdatedAt = now
	_, err := e.FinalizeRefund(ctx, organizationID, refund, fromState)
	return err
}

// refundRecoveryUoW resolves the optional global scanner inside a system
// transaction. The payment read uses the refund organization's strict scope;
// every call commits/rolls back before the provider query starts.
type refundRecoveryUoW struct {
	uow appuow.UnitOfWork
}

var _ apppayments.RefundRecoveryUoW = refundRecoveryUoW{}

func (u refundRecoveryUoW) ListProcessingRefunds(ctx context.Context, afterID string, limit int) ([]*domainpayments.Refund, error) {
	var out []*domainpayments.Refund
	err := u.uow.WithinTransaction(tenantctx.System(ctx), func(txCtx context.Context, tx appuow.UnitOfWork) error {
		provider, ok := tx.(interface {
			Refunds() domainpayments.RefundsRepo
		})
		if !ok {
			return apperrors.NewInternal("refund recovery unavailable: transaction lacks refunds repository")
		}
		scanner, ok := provider.Refunds().(apppayments.RefundRecoveryScanner)
		if !ok {
			return apperrors.NewUnimplemented("refund recovery scanner is not supported by this storage driver")
		}
		items, err := scanner.ListProcessingAfter(txCtx, afterID, limit)
		if err != nil {
			return err
		}
		out = items
		return nil
	})
	return out, err
}

func (u refundRecoveryUoW) PaymentForRefundRecovery(ctx context.Context, paymentID, organizationID string) (*domainpayments.Payment, error) {
	if organizationID == "" {
		return nil, apperrors.NewInvalidArgument("refund recovery requires a non-empty organization")
	}
	ctx = tenantctx.WithTenantScope(ctx, organizationID, "", tenantctx.TenantFilterStrict)
	var out *domainpayments.Payment
	err := u.uow.WithinTransaction(ctx, func(txCtx context.Context, tx appuow.UnitOfWork) error {
		provider, ok := tx.(interface {
			Payments() domainpayments.Repository
		})
		if !ok {
			return apperrors.NewInternal("refund recovery unavailable: transaction lacks payments repository")
		}
		payment, err := provider.Payments().GetByIDForOrganization(txCtx, paymentID, organizationID)
		if err != nil {
			return err
		}
		out = payment
		return nil
	})
	return out, err
}
