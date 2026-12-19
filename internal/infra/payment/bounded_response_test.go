package payment

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/stretchr/testify/require"
)

type paymentBoundedRoundTripFunc func(*http.Request) (*http.Response, error)

func (f paymentBoundedRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func oversizedPaymentResponse() *http.Response {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        make(http.Header),
		Body:          io.NopCloser(strings.NewReader(strings.Repeat("x", int(maxPaymentResponseBodyBytes)+1))),
		ContentLength: -1,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
	}
}

func useOversizedPaymentTransport(client **http.Client) {
	*client = &http.Client{Transport: paymentBoundedRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return oversizedPaymentResponse(), nil
	})}
}

func TestLegacyPaymentGatewaysBoundExternalBodies(t *testing.T) {
	ctx := context.Background()
	const orderID = "order-1"

	t.Run("paddle request", func(t *testing.T) {
		g := NewPaddleGateway("token", "secret", true)
		useOversizedPaymentTransport(&g.client)
		_, err := g.doRequest(ctx, http.MethodGet, "/v1/orders", nil)
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("airwallex auth", func(t *testing.T) {
		g := NewAirwallexGateway("client-id", "api-key", "secret", true)
		useOversizedPaymentTransport(&g.client)
		_, err := g.doRequest(ctx, http.MethodGet, "/api/v1/pa/payment_intents/test", nil)
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("airwallex request", func(t *testing.T) {
		g := NewAirwallexGateway("client-id", "api-key", "secret", true)
		g.accessToken = "cached-token"
		g.tokenExpiry = time.Now().Add(time.Hour)
		useOversizedPaymentTransport(&g.client)
		_, err := g.doRequest(ctx, http.MethodGet, "/api/v1/pa/payment_intents/test", nil)
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("polar request", func(t *testing.T) {
		g := NewPolarGateway("token", "secret", true)
		useOversizedPaymentTransport(&g.client)
		_, err := g.doRequest(ctx, http.MethodGet, "/v1/checkouts/test", nil)
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("fastspring create", func(t *testing.T) {
		g := NewFastSpringGateway("user", "pass", "store")
		useOversizedPaymentTransport(&g.client)
		_, err := g.CreatePayment(ctx, orderID, 10, "USD", "Plan", "https://notify.example", "https://return.example")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("fastspring query", func(t *testing.T) {
		g := NewFastSpringGateway("user", "pass", "store")
		useOversizedPaymentTransport(&g.client)
		_, err := g.QueryPayment(ctx, orderID)
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("gc post", func(t *testing.T) {
		g := NewGCGateway("merchant", "secret", "https://gc.example/api")
		useOversizedPaymentTransport(&g.client)
		_, err := g.doPost(ctx, []byte("{}"))
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("lemon create", func(t *testing.T) {
		g := NewLemonSqueezyGateway("key", "store", "secret")
		useOversizedPaymentTransport(&g.client)
		_, err := g.CreatePayment(ctx, orderID, 10, "USD", "Plan", "https://notify.example", "https://return.example")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("lemon query", func(t *testing.T) {
		g := NewLemonSqueezyGateway("key", "store", "secret")
		useOversizedPaymentTransport(&g.client)
		_, err := g.QueryPayment(ctx, orderID)
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("adyen create", func(t *testing.T) {
		g := NewAdyenGateway("key", "merchant", "hmac", true)
		useOversizedPaymentTransport(&g.client)
		_, err := g.CreatePayment(ctx, orderID, 10, "USD", "Plan", "https://notify.example", "https://return.example")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("adyen query", func(t *testing.T) {
		g := NewAdyenGateway("key", "merchant", "hmac", true)
		useOversizedPaymentTransport(&g.client)
		_, err := g.QueryPayment(ctx, orderID)
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("adyen refund", func(t *testing.T) {
		g := NewAdyenGateway("key", "merchant", "hmac", true)
		useOversizedPaymentTransport(&g.client)
		_, err := g.Refund(ctx, orderID, 10, "customer request")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
}
