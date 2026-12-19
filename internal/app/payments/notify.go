package payments

import (
	"context"

	commerceuow "github.com/guliangiam/guliangiam/internal/app/uow/commerce"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// NotifyPayment transitions payment state based on external provider callback
func (s Service) NotifyPayment(ctx context.Context, id, state, message, outOrderId string) error {
	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx commerceuow.CommerceAccessors) error {
		p, err := tx.Payments().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p.State != domain.StateCreated {
			return apperrors.NewInvalidArgument("payment is not in created state")
		}
		fromState := p.State
		if err := p.TransitionTo(state); err != nil {
			return err
		}
		p.Message = message
		p.OutOrderId = outOrderId
		p.UpdatedAt = s.Clock.Now()
		p.Revision++
		changed, err := tx.Payments().TransitionStateFrom(ctx, p, fromState)
		if err != nil {
			return err
		}
		if !changed {
			return apperrors.NewConflict("payment state changed concurrently")
		}

		if err := s.embedAuditEvent(
			tx,
			ctx,
			p.OrganizationID,
			p.User,
			"payment.notified",
			p.ID,
			"payment.notified",
			map[string]any{},
		); err != nil {
			return err
		}
		return nil
	})
}
