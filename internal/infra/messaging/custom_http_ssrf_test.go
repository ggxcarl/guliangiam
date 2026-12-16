package messaging

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCustomHTTPProvidersBlockPrivateTargetsOnSend complements the provider
// connection-probe policy: real verification-code delivery must use the same
// SSRF boundary even when the probe was never executed. The listeners are
// loopback, so a reached handler would make the test fail rather than merely
// produce a connection error.
func TestCustomHTTPProvidersBlockPrivateTargetsOnSend(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	t.Run("sms", func(t *testing.T) {
		requests = 0
		sender := NewCustomHttpSmsSender(server.URL+"/sms", http.MethodPost, nil, "")
		err := sender.Send(context.Background(), "+10000000000", "123456")
		require.Error(t, err)
		require.Zero(t, requests, "SSRF dial must reject loopback before the request reaches the handler")
	})

	t.Run("email", func(t *testing.T) {
		requests = 0
		sender := NewCustomHTTPSender(server.URL+"/email", http.MethodPost, nil)
		err := sender.Send(context.Background(), "user@example.test", "code", "123456")
		require.Error(t, err)
		require.Zero(t, requests)
	})
}
