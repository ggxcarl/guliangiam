package bootstrap

import (
	"net/http"
	"testing"

	"github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
)

func TestPaymentNotifyCSRFExemptionIsNarrow(t *testing.T) {
	for _, path := range []string{
		"/api/v1/payments/notify/stripe",
		"/api/v1/payments/notify/wechat_pay",
		"/api/v1/payments/notify/{providerType}",
	} {
		if !auth.IsSignatureVerifiedServerCallback(http.MethodPost, path) {
			t.Errorf("POST %s must be exempt from browser CSRF", path)
		}
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/payments/notify/stripe"},
		{http.MethodPost, "/api/v1/payments/notify/stripe/extra"},
		{http.MethodPost, "/api/v1/payments/stripe"},
		{http.MethodPost, "/api/v1/payments/stripe/refund"},
		{http.MethodPost, "/api/v1/payments/notify"},
	} {
		if auth.IsSignatureVerifiedServerCallback(tc.method, tc.path) {
			t.Errorf("%s %s must not receive the callback CSRF exemption", tc.method, tc.path)
		}
	}
}
