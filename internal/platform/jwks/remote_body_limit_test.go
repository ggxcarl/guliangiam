package jwks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
)

// TestRemoteJWKS_FetchRejectsOversizedDocument pins the typed overflow
// boundary on the token-verification JWKS fetch path. Previously the read
// used LimitReader(1MiB) without +1 and silently truncated, producing a
// confusing JSON parse error; now overflow is a detectable sentinel.
func TestRemoteJWKS_FetchRejectsOversizedDocument(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// One byte over the accepted limit; content need not be valid JSON
		// because the read boundary fails first.
		_, _ = w.Write([]byte(strings.Repeat("x", int(maxJWKSResponseBodyBytes)+1)))
	}))
	defer srv.Close()

	cache := NewRemoteJWKSCache(5*time.Minute, 30*time.Minute, srv.Client())
	defer cache.Close()

	_, err := cache.fetch(context.Background(), srv.URL)
	if err == nil {
		t.Fatal("expected oversized JWKS fetch to fail")
	}
	if !errors.Is(err, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected errors.Is(%v, ErrBodyTooLarge), got %v", err, err)
	}
}
