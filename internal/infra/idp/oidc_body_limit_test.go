package idp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
)

// TestFetchOIDCDiscovery_RejectsOversizedDocument locks the typed overflow
// boundary on the OIDC discovery path used during login. The previous
// LimitReader(1MiB) silently truncated and surfaced a JSON parse error.
func TestFetchOIDCDiscovery_RejectsOversizedDocument(t *testing.T) {
	useOIDCTestClient(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != oidcWellKnownPath {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(strings.Repeat("x", int(maxOIDCDiscoveryResponseBodyBytes)+1)))
	}))
	defer srv.Close()

	_, err := fetchOIDCDiscovery(context.Background(), srv.URL)
	if err == nil {
		t.Fatal("expected oversized OIDC discovery document to fail")
	}
	if !errors.Is(err, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected errors.Is(%v, ErrBodyTooLarge), got %v", err, err)
	}
}
