package config

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
)

// newVaultTestProvider wires a vaultKeyProvider at an httptest server.
func newVaultTestProvider(t *testing.T, srv *httptest.Server) *vaultKeyProvider {
	t.Helper()
	return &vaultKeyProvider{
		addr:   srv.URL,
		token:  "test-vault-token",
		path:   "secret/data/guliangiam/test/keys",
		client: srv.Client(),
	}
}

func TestVaultKeyProvider_OversizedSuccessBodyFailsClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(strings.Repeat("x", int(vaultKeysBodyLimit)+1)))
	}))
	defer srv.Close()

	p := newVaultTestProvider(t, srv)
	p.ReadAll()
	if p.readErr == nil {
		t.Fatal("expected oversized Vault document to set readErr")
	}
	if !errors.Is(p.readErr, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge in chain, got %v", p.readErr)
	}
}

func TestVaultKeyProvider_OversizedErrorBodyIsTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(strings.Repeat("z", int(vaultErrorBodyLimit)+1)))
	}))
	defer srv.Close()

	p := newVaultTestProvider(t, srv)
	p.ReadAll()
	if p.readErr == nil {
		t.Fatal("expected non-2xx Vault response to set readErr")
	}
	if !strings.Contains(p.readErr.Error(), "403") {
		t.Fatalf("expected status in error, got %v", p.readErr)
	}
	if strings.Contains(p.readErr.Error(), strings.Repeat("z", int(vaultErrorBodyLimit)+1)) {
		t.Fatal("Vault diagnostic body must be capped, oversized payload leaked into error")
	}
	if !strings.HasSuffix(p.readErr.Error(), strings.Repeat("z", int(vaultErrorBodyLimit))) {
		t.Fatalf("expected diagnostic body to be truncated at exactly %d bytes", vaultErrorBodyLimit)
	}
}

func TestVaultKeyProvider_ParsesSmallKVv2Document(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"data":{"ENCRYPTION_KEY":"k-v1","ETAG_HMAC_KEY":"hmac"}}}`))
	}))
	defer srv.Close()

	p := newVaultTestProvider(t, srv)
	p.ReadAll()
	if p.readErr != nil {
		t.Fatalf("unexpected read error: %v", p.readErr)
	}
	if got := p.cached["ENCRYPTION_KEY"]; got != "k-v1" {
		t.Fatalf("expected cached ENCRYPTION_KEY=k-v1, got %q", got)
	}
	if got := p.cached["ETAG_HMAC_KEY"]; got != "hmac" {
		t.Fatalf("expected cached ETAG_HMAC_KEY=hmac, got %q", got)
	}
}
