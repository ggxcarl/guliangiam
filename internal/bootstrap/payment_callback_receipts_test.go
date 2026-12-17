package bootstrap

import (
	"testing"

	domainpayments "github.com/guliangiam/guliangiam/internal/domain/payments"
)

func TestOrderCallbackReceiptProjection_PreservesLegacyAuditFields(t *testing.T) {
	message := "previous failure"
	legacy := &domainpayments.CallbackReceipt{
		ID: "receipt-1", RawEvent: map[string]any{"state": "SUCCESS"}, ErrorMessage: &message,
	}
	orderReceipt := fromPaymentCallbackReceipt(legacy)
	roundTrip := toPaymentCallbackReceipt(orderReceipt)
	if roundTrip.RawEvent["state"] != "SUCCESS" || roundTrip.ErrorMessage == nil || *roundTrip.ErrorMessage != message {
		t.Fatalf("legacy audit fields lost in projection: %+v", roundTrip)
	}
}
