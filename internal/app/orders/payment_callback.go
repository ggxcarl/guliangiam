package orders

import (
	"context"
	"strings"
	"time"
)

// PaymentCallback is the signature-verified transport envelope needed to
// persist a provider callback. It deliberately contains no trusted organization
// field: orders resolves the organization from the local order trade number.
type PaymentCallback struct {
	Channel       string
	Payload       []byte
	PayloadSHA256 string
	Headers       map[string][]string
	ClientIP      string
	EventKey      string
	OutTradeNo    string
	// OrderID is an optional local order identifier carried in verified channel
	// metadata. It is used only as a fallback when OutTradeNo is a channel
	// payment-intent ID and therefore differs from orders.trade_no.
	OrderID string
}

// CallbackReceipt is the orders-owned projection of a payment callback receipt.
// The composition root adapts it to the payment domain's persistence model so
// the orders context does not import commerce/payments.
type CallbackReceipt struct {
	ID             string
	OrganizationID string
	Channel        string
	PayloadSHA256  string
	Payload        []byte
	Headers        map[string]any
	ClientIP       *string
	ProcessState   string
	EventKey       *string
	OutTradeNo     *string
	RawEvent       map[string]any
	ErrorMessage   *string
	ReceivedAt     time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Revision       int64
}

// CallbackReceiptStore is the minimal receipt capability used by the order
// callback path. Implementations must honor the tenant context carried by ctx.
type CallbackReceiptStore interface {
	GetByPayloadHashForOrganization(ctx context.Context, organizationID, channel, sha256 string) (*CallbackReceipt, error)
	Create(ctx context.Context, receipt *CallbackReceipt) error
	UpdateExpectedRevision(ctx context.Context, receipt *CallbackReceipt) (bool, error)
}

const (
	callbackReceiptReceived   = "received"
	callbackReceiptNormalized = "normalized"
	callbackReceiptAccepted   = "accepted"
	callbackReceiptDuplicated = "duplicated"
)

// CallbackAuditHeaders keeps only protocol tracing/signature material. Cookies,
// authorization headers and unrelated caller metadata must never be persisted
// with the raw callback body.
func CallbackAuditHeaders(headers map[string][]string) map[string]any {
	kept := make(map[string]any)
	for name, values := range headers {
		lower := strings.ToLower(name)
		if lower != "stripe-signature" && lower != "x-request-id" &&
			!strings.HasPrefix(lower, "wechatpay-") {
			continue
		}
		if len(values) == 1 {
			kept[name] = values[0]
		} else {
			kept[name] = values
		}
	}
	return kept
}
