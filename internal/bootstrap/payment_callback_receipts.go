package bootstrap

import (
	"context"

	apporders "github.com/guliangiam/guliangiam/internal/app/orders"
	domainpayments "github.com/guliangiam/guliangiam/internal/domain/payments"
)

// orderCallbackReceiptStore adapts the orders-owned receipt projection to the
// payment context's repository. All tenant predicates and RLS remain in the
// infrastructure repository and the context passed by the order use case.
type orderCallbackReceiptStore struct {
	repo domainpayments.CallbackReceiptsRepo
}

func (s orderCallbackReceiptStore) GetByPayloadHashForOrganization(ctx context.Context, organizationID, channel, sha256 string) (*apporders.CallbackReceipt, error) {
	receipt, err := s.repo.GetByPayloadHashForOrganization(ctx, organizationID, channel, sha256)
	if err != nil {
		return nil, err
	}
	return fromPaymentCallbackReceipt(receipt), nil
}

func (s orderCallbackReceiptStore) Create(ctx context.Context, receipt *apporders.CallbackReceipt) error {
	return s.repo.Create(ctx, toPaymentCallbackReceipt(receipt))
}

func (s orderCallbackReceiptStore) UpdateExpectedRevision(ctx context.Context, receipt *apporders.CallbackReceipt) (bool, error) {
	persisted := toPaymentCallbackReceipt(receipt)
	changed, err := s.repo.UpdateExpectedRevision(ctx, persisted)
	if err != nil || !changed {
		return changed, err
	}
	receipt.Revision = persisted.Revision
	return true, nil
}

func fromPaymentCallbackReceipt(receipt *domainpayments.CallbackReceipt) *apporders.CallbackReceipt {
	if receipt == nil {
		return nil
	}
	return &apporders.CallbackReceipt{
		ID:             receipt.ID,
		OrganizationID: receipt.OrganizationID,
		Channel:        receipt.Channel,
		PayloadSHA256:  receipt.PayloadSHA256,
		Payload:        receipt.Payload,
		Headers:        receipt.Headers,
		ClientIP:       receipt.ClientIP,
		ProcessState:   receipt.ProcessState,
		EventKey:       receipt.EventKey,
		OutTradeNo:     receipt.OutTradeNo,
		RawEvent:       receipt.RawEvent,
		ErrorMessage:   receipt.ErrorMessage,
		ReceivedAt:     receipt.ReceivedAt,
		CreatedAt:      receipt.CreatedAt,
		UpdatedAt:      receipt.UpdatedAt,
		Revision:       receipt.Revision,
	}
}

func toPaymentCallbackReceipt(receipt *apporders.CallbackReceipt) *domainpayments.CallbackReceipt {
	if receipt == nil {
		return nil
	}
	return &domainpayments.CallbackReceipt{
		ID:             receipt.ID,
		OrganizationID: receipt.OrganizationID,
		Channel:        receipt.Channel,
		PayloadSHA256:  receipt.PayloadSHA256,
		Payload:        receipt.Payload,
		Headers:        receipt.Headers,
		ClientIP:       receipt.ClientIP,
		ProcessState:   receipt.ProcessState,
		EventKey:       receipt.EventKey,
		OutTradeNo:     receipt.OutTradeNo,
		RawEvent:       receipt.RawEvent,
		ErrorMessage:   receipt.ErrorMessage,
		ReceivedAt:     receipt.ReceivedAt,
		CreatedAt:      receipt.CreatedAt,
		UpdatedAt:      receipt.UpdatedAt,
		Revision:       receipt.Revision,
	}
}
