package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
)

// TestProbeAlibabaSMSOversizedBodyFailsClosed ensures an endpoint streaming
// more than the probe body limit produces the generic unreadable-body result
// rather than a silently truncated JSON document. The signed URL contains the
// AccessKeyId, so the error text must stay generic and never include the body.
func TestProbeAlibabaSMSOversizedBodyFailsClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(strings.Repeat("x", int(alibabaSMSProbeBodyLimit)+1)))
	}))
	defer srv.Close()

	provider := &domain.Provider{
		Category:     "SMS",
		ProviderType: "AlibabaSMS",
		Admin:        "access-key-id",
		Password:     "access-key-secret",
		Sender:       "Guliang",
		Template:     "SMS_000000001",
	}
	result, err := probeAlibabaSMS(context.Background(), srv.Client(), srv.URL, provider)
	if err != nil {
		t.Fatalf("probe errors are carried in the result, unexpected Go error: %v", err)
	}
	if result == nil {
		t.Fatal("expected a non-nil failure result")
	}
	if result.Connected {
		t.Fatal("oversized body must not be reported as connected")
	}
	if !strings.Contains(result.Error, "response body could not be read") {
		t.Fatalf("expected generic unreadable-body error, got %q", result.Error)
	}
	if strings.Contains(result.Error, "xxxx") {
		t.Fatal("probe error must not echo the upstream body")
	}
}
