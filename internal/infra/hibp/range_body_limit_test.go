package hibp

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

// TestRangeLookup_RejectsOversizedBody locks the read boundary on the
// password k-anonymity path. Silently truncating the HIBP suffix list could
// make a breached hash appear absent, so overflow must fail closed rather
// than cache an incomplete body.
func TestRangeLookup_RejectsOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", rangeResponseLimit+1)))
	}))
	defer srv.Close()

	c := NewRangeChecker(srv.URL, 2*time.Second, nil)
	body, err := c.rangeBody(context.Background(), "01234")
	if err == nil {
		t.Fatalf("expected oversized HIBP range body to fail, got body len %d", len(body))
	}
	if !errors.Is(err, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge in chain, got %v", err)
	}
}
