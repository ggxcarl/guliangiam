package payment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/smartwalle/alipay/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stripe/stripe-go/v82"
	refunddomestic "github.com/wechatpay-apiv3/wechatpay-go/services/refunddomestic"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestAlipayQueryRefundVerifiesUniqueRequestAndTrade(t *testing.T) {
	var got alipay.TradeFastPayRefundQuery
	gw := &AlipayGateway{refundQuery: func(_ context.Context, p alipay.TradeFastPayRefundQuery) (*alipay.TradeFastPayRefundQueryRsp, error) {
		got = p
		return &alipay.TradeFastPayRefundQueryRsp{
			Error:        alipay.Error{Code: alipay.CodeSuccess},
			OutTradeNo:   "order-1",
			OutRequestNo: "refund-1",
			RefundStatus: "REFUND_SUCCESS",
		}, nil
	}}
	res, err := gw.QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{
		OutTradeNo: "order-1", ChannelOrderNo: "trade-1", OutRefundNo: "refund-1",
	})
	require.NoError(t, err)
	assert.Equal(t, "order-1", got.OutTradeNo)
	assert.Equal(t, "refund-1", got.OutRequestNo)
	assert.Equal(t, statusSuccess, res.Status)

	for _, tc := range []struct {
		name string
		rsp  *alipay.TradeFastPayRefundQueryRsp
		code apperrors.Code
	}{
		{
			name: "different refund request",
			rsp: &alipay.TradeFastPayRefundQueryRsp{
				Error: alipay.Error{Code: alipay.CodeSuccess}, OutTradeNo: "order-1", OutRequestNo: "refund-2",
			},
			code: apperrors.CodeConflict,
		},
		{
			name: "different trade",
			rsp: &alipay.TradeFastPayRefundQueryRsp{
				Error: alipay.Error{Code: alipay.CodeSuccess}, OutTradeNo: "order-2", OutRequestNo: "refund-1",
			},
			code: apperrors.CodeConflict,
		},
		{
			name: "not found remains unavailable rather than failed",
			rsp:  &alipay.TradeFastPayRefundQueryRsp{Error: alipay.Error{Code: "ACQ.REFUND_NOT_EXIST"}},
			code: apperrors.CodeNotFound,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gw.refundQuery = func(context.Context, alipay.TradeFastPayRefundQuery) (*alipay.TradeFastPayRefundQueryRsp, error) {
				return tc.rsp, nil
			}
			_, err := gw.QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{OutTradeNo: "order-1", OutRefundNo: "refund-1"})
			require.Error(t, err)
			assert.Equal(t, tc.code, apperrors.FromError(err).Code)
		})
	}
}

func TestAlipayQueryRefundStatusesDoNotGuessFailure(t *testing.T) {
	for _, tc := range []struct {
		channelStatus string
		want          string
	}{
		{"REFUND_SUCCESS", statusSuccess},
		{"REFUND_FAIL", statusFailed},
		{"REFUND_PROCESSING", statusProcessing},
		{"", statusProcessing},
	} {
		t.Run(tc.channelStatus, func(t *testing.T) {
			gw := &AlipayGateway{refundQuery: func(context.Context, alipay.TradeFastPayRefundQuery) (*alipay.TradeFastPayRefundQueryRsp, error) {
				return &alipay.TradeFastPayRefundQueryRsp{
					Error: alipay.Error{Code: alipay.CodeSuccess}, OutRequestNo: "refund-1", OutTradeNo: "order-1", RefundAmount: "20", RefundStatus: tc.channelStatus,
				}, nil
			}}
			res, err := gw.QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{OutTradeNo: "order-1", OutRefundNo: "refund-1"})
			require.NoError(t, err)
			assert.Equal(t, tc.want, res.Status)
		})
	}
}

func TestWeChatQueryRefundVerifiesTradeAndMapsStatus(t *testing.T) {
	outRefundNo := "refund-1"
	outTradeNo := "order-1"
	refundID := "wx-refund-1"
	for _, tc := range []struct {
		name   string
		status refunddomestic.Status
		want   string
	}{
		{"success", refunddomestic.STATUS_SUCCESS, statusSuccess},
		{"closed", refunddomestic.STATUS_CLOSED, statusFailed},
		{"processing", refunddomestic.STATUS_PROCESSING, statusProcessing},
		{"abnormal needs review instead of automatic retry", refunddomestic.STATUS_ABNORMAL, statusProcessing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got refunddomestic.QueryByOutRefundNoRequest
			gw := &WeChatPayGateway{refundQuery: func(_ context.Context, req refunddomestic.QueryByOutRefundNoRequest) (*refunddomestic.Refund, error) {
				got = req
				amount := int64(2000)
				return &refunddomestic.Refund{
					OutRefundNo: &outRefundNo, OutTradeNo: &outTradeNo, RefundId: &refundID, Status: &tc.status,
					Amount: &refunddomestic.Amount{Refund: &amount},
				}, nil
			}}
			res, err := gw.QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{OutTradeNo: "order-1", OutRefundNo: outRefundNo})
			require.NoError(t, err)
			assert.Equal(t, outRefundNo, *got.OutRefundNo)
			assert.Equal(t, tc.want, res.Status)
			assert.Equal(t, refundID, res.RefundNo)
		})
	}

	otherTrade := "order-2"
	gw := &WeChatPayGateway{refundQuery: func(context.Context, refunddomestic.QueryByOutRefundNoRequest) (*refunddomestic.Refund, error) {
		return &refunddomestic.Refund{OutRefundNo: &outRefundNo, OutTradeNo: &otherTrade}, nil
	}}
	_, err := gw.QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{OutTradeNo: "order-1", OutRefundNo: outRefundNo})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)

	t.Run("historical copied order number does not require a distinct transaction id", func(t *testing.T) {
		gw := &WeChatPayGateway{refundQuery: func(context.Context, refunddomestic.QueryByOutRefundNoRequest) (*refunddomestic.Refund, error) {
			return &refunddomestic.Refund{OutRefundNo: &outRefundNo, OutTradeNo: &outTradeNo, Status: &tcStatusSuccess}, nil
		}}
		res, queryErr := gw.QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{
			OutTradeNo: outTradeNo, ChannelOrderNo: outTradeNo, OutRefundNo: outRefundNo,
		})
		require.NoError(t, queryErr)
		assert.Equal(t, statusSuccess, res.Status)
	})
}

var tcStatusSuccess = refunddomestic.STATUS_SUCCESS

func TestStripeQueryRefundMatchesBusinessNumberAndPaymentIntent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/refunds", r.URL.Path)
		assert.Equal(t, "pi_1", r.URL.Query().Get("payment_intent"))
		writeJSON(w, `{"object":"list","data":[`+
			`{"id":"re-other","status":"succeeded","amount":1000,"metadata":{"out_refund_no":"refund-2"},"payment_intent":"pi_1"},`+
			`{"id":"re-1","status":"succeeded","amount":2000,"metadata":{"out_refund_no":"refund-1"},"payment_intent":"pi_1"}`+
			`]}`)
	}))
	defer server.Close()
	gw := newStripeTestGateway(server.URL)
	res, err := gw.QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{
		OutTradeNo: "local-order", ChannelOrderNo: "pi_1", OutRefundNo: "refund-1", Amount: 20,
	})
	require.NoError(t, err)
	assert.Equal(t, "re-1", res.RefundNo)
	assert.Equal(t, statusSuccess, res.Status)
	require.NotNil(t, res.Amount)
	assert.Equal(t, 20.0, *res.Amount)
}

func TestStripeQueryRefundRejectsMissingAndAmbiguousMatch(t *testing.T) {
	t.Run("missing metadata match is not a not-found authorization to refund", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{"object":"list","data":[{"id":"re-1","status":"succeeded","amount":2000,"payment_intent":"pi_1"}]}`)
		}))
		defer server.Close()
		_, err := newStripeTestGateway(server.URL).QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{
			ChannelOrderNo: "pi_1", OutRefundNo: "refund-1",
		})
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
	})

	t.Run("duplicate business numbers fail closed", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{"object":"list","data":[`+
				`{"id":"re-1","status":"pending","metadata":{"out_refund_no":"refund-1"},"payment_intent":"pi_1"},`+
				`{"id":"re-2","status":"succeeded","metadata":{"out_refund_no":"refund-1"},"payment_intent":"pi_1"}`+
				`]}`)
		}))
		defer server.Close()
		_, err := newStripeTestGateway(server.URL).QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{
			ChannelOrderNo: "pi_1", OutRefundNo: "refund-1",
		})
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
	})

	t.Run("known refund id still requires exact PaymentIntent and metadata", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/v1/refunds/re_1", r.URL.Path)
			writeJSON(w, `{"id":"re_1","status":"succeeded","amount":2000,"payment_intent":"pi_1"}`)
		}))
		defer server.Close()
		_, err := newStripeTestGateway(server.URL).QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{
			ChannelOrderNo: "pi_1", ChannelRefundNo: "re_1", OutRefundNo: "refund-1",
		})
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
	})

	t.Run("missing PaymentIntent cannot scan every refund", func(t *testing.T) {
		_, err := NewStripeGateway("sk_test").QueryRefundByOutRefundNo(context.Background(), RefundQueryRequest{OutRefundNo: "refund-1"})
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	})
}

type requestRefundGateway struct {
	keyedStub
	got RefundRequest
}

func (g *requestRefundGateway) RefundWithRequest(_ context.Context, req RefundRequest) (*RefundResult, error) {
	g.got = req
	return &RefundResult{RefundNo: "re-1", Status: statusSuccess}, nil
}

func TestChannelAdapterRefundPassesMerchantAndChannelOrderReferences(t *testing.T) {
	gw := &requestRefundGateway{}
	adapter := NewChannelAdapter(channelAlipay, gw)
	_, chErr := adapter.Refund(context.Background(), domain.RefundRequest{
		OutTradeNo: "order-1", ChannelOrderNo: "trade-1", OutRefundNo: "refund-1", Amount: 20,
	})
	require.Nil(t, chErr)
	assert.Equal(t, "order-1", gw.got.OutTradeNo)
	assert.Equal(t, "trade-1", gw.got.ChannelOrderNo)
	assert.Equal(t, "refund-1", gw.got.OutRefundNo)
}

func TestMerchantOrderNumberIsRequiredForAlipayAndWeChatRefund(t *testing.T) {
	for _, gw := range []PaymentGateway{&AlipayGateway{}, &WeChatPayGateway{}} {
		adapter := NewChannelAdapter("test", gw)
		_, chErr := adapter.Refund(context.Background(), domain.RefundRequest{
			ChannelOrderNo: "provider-trade-1", OutRefundNo: "refund-1", Amount: 20,
		})
		require.NotNil(t, chErr)
		assert.Equal(t, domain.ErrorCategoryPermanent, chErr.Category)
		var appErr *apperrors.Error
		require.ErrorAs(t, chErr, &appErr)
		assert.Equal(t, apperrors.CodeInvalidArgument, appErr.Code)
	}
}

func TestChannelAdapterQueryRefundUnsupportedRemainsExplicit(t *testing.T) {
	adapter := NewChannelAdapter(channelStripe, &keyedStub{})
	_, chErr := adapter.QueryRefund(context.Background(), domain.QueryRefundRequest{OutRefundNo: "refund-1"})
	require.NotNil(t, chErr)
	assert.Equal(t, "not_implemented", chErr.Code)
	assert.Equal(t, domain.ErrorCategoryPermanent, chErr.Category)
}

func newStripeTestGateway(serverURL string) *StripeGateway {
	client := stripe.NewClient("sk_test_key", stripe.WithBackends(
		stripe.NewBackendsWithConfig(&stripe.BackendConfig{URL: stripe.String(serverURL)}),
	))
	return newStripeGatewayWithClient("sk_test_key", client)
}
