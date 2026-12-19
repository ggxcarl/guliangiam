package payment

import "context"

// maxPaymentResponseBodyBytes bounds synchronous payment API JSON and
// provider error responses.
const maxPaymentResponseBodyBytes int64 = 1 << 20

// PaymentGateway is the interface for payment gateways.
type PaymentGateway interface {
	// CreatePayment creates a payment and returns the payment URL for the user to complete payment.
	CreatePayment(ctx context.Context, orderID string, amount float64, currency string, subject string, notifyURL string, returnUrl string) (*PaymentURLResult, error)
	// QueryPayment queries the payment status by the out trade number.
	QueryPayment(ctx context.Context, outTradeNo string) (*PaymentStatusResult, error)
	// Refund processes a refund for a payment.
	Refund(ctx context.Context, outTradeNo string, refundAmount float64, refundReason string) (*RefundResult, error)
	// VerifyNotify verifies a payment notification/callback from the provider.
	VerifyNotify(ctx context.Context, params map[string]string) (*NotifyResult, error)
}

// KeyedRefunder is an optional interface for gateways whose refund
// idempotency depends on a business refund number (Stripe/Square
// Idempotency-Key, WeChat out_refund_no, Alipay out_request_no).
// ChannelAdapter forwards RefundRequest.OutRefundNo to these gateways so two
// same-amount partial refunds on one order cannot collide on a synthesized
// order+amount key; gateways without this interface keep the legacy 3-arg path.
type KeyedRefunder interface {
	RefundWithOutRefundNo(ctx context.Context, outTradeNo string, refundAmount float64, refundReason, outRefundNo string) (*RefundResult, error)
}

// RefundQuerier is implemented by gateways that can recover a refund by its
// unique business refund number. Implementations must verify both the refund
// number and the original payment association; amount-only matching is unsafe
// for multiple partial refunds.
type RefundQuerier interface {
	QueryRefundByOutRefundNo(ctx context.Context, req RefundQueryRequest) (*RefundResult, error)
}

// RequestRefunder receives both merchant and channel order references. It is
// used by channels such as Alipay/WeChat that address a trade by out_trade_no
// even after query callbacks have learned the provider transaction id.
type RequestRefunder interface {
	RefundWithRequest(ctx context.Context, req RefundRequest) (*RefundResult, error)
}

// RefundRequest identifies a payment and one unique refund intent.
type RefundRequest struct {
	OutTradeNo      string
	ChannelOrderNo  string
	OutRefundNo     string
	ChannelRefundNo string
	Amount          float64
	Reason          string
}

// RefundQueryRequest identifies one local refund. ChannelOrderNo is the
// provider's order/payment id and may be required by some channels.
type RefundQueryRequest struct {
	OutTradeNo      string
	ChannelOrderNo  string
	OutRefundNo     string
	ChannelRefundNo string
	Amount          float64
}

// PaymentURLResult contains the result of creating a payment.
type PaymentURLResult struct {
	PaymentURL string // URL to redirect user for payment
	TradeNo    string // gateway trade number
}

// PaymentStatusResult contains the status of a payment.
type PaymentStatusResult struct {
	TradeNo string  // gateway trade number
	Status  string  // "pending", "paid", "failed", "refunded"
	Amount  float64 // payment amount
}

// RefundResult contains the result of a refund.
type RefundResult struct {
	RefundNo string   // refund transaction number
	Status   string   // "success", "failed", "processing"
	Amount   *float64 // provider-reported refund amount, when available
}

// NotifyResult contains the result of verifying a payment notification.
type NotifyResult struct {
	OutTradeNo string  // merchant order number
	Status     string  // "paid", "failed"
	Amount     float64 // payment amount
}
