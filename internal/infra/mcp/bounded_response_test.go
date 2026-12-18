package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
)

// oversizedChunkedServer serves a 200 response whose body exceeds limit and is
// delivered without a known Content-Length (chunked-style).
func oversizedChunkedServer(payload []byte) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
}

func TestMCPBounded_CallToolOversizedRejected(t *testing.T) {
	payload := make([]byte, maxMCPToolResponseBodyBytes+1)
	srv := oversizedChunkedServer(payload)
	defer srv.Close()

	p := NewProxy()
	p.SetHTTPClient(http.DefaultClient) // bypass SSRF dial layer for httptest loopback
	p.RegisterServer(&MCPServerConfig{ID: "srv-over", Endpoint: srv.URL})

	_, err := p.CallTool(context.Background(), "srv-over", "echo", nil)
	if !errors.Is(err, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge in chain, got %v", err)
	}
}

func TestMCPBounded_CallToolBoundedAccepted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"content":[{"type":"text","text":"ok"}]}}`))
	}))
	defer srv.Close()

	p := NewProxy()
	p.SetHTTPClient(http.DefaultClient)
	p.RegisterServer(&MCPServerConfig{ID: "srv-ok", Endpoint: srv.URL})

	raw, err := p.CallTool(context.Background(), "srv-ok", "echo", nil)
	if err != nil {
		t.Fatalf("expected bounded response to be accepted, got %v", err)
	}
	if raw == nil {
		t.Fatal("expected decoded result")
	}
}

func TestMCPBounded_GetAccessTokenOversizedRejected(t *testing.T) {
	payload := make([]byte, maxMCPTokenResponseBodyBytes+1)
	srv := oversizedChunkedServer(payload)
	defer srv.Close()

	p := NewProxy()
	p.SetHTTPClient(http.DefaultClient)
	cfg := &MCPServerConfig{
		ID:           "srv-token",
		Endpoint:     "http://localhost:1/mcp",
		TokenURL:     srv.URL,
		ClientID:     "cid",
		ClientSecret: "secret",
	}

	_, err := p.getAccessToken(context.Background(), cfg)
	if !errors.Is(err, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge in chain, got %v", err)
	}
}

func TestMCPBounded_FetchToolsOversizedRejected(t *testing.T) {
	payload := make([]byte, maxMCPToolResponseBodyBytes+1)
	srv := oversizedChunkedServer(payload)
	defer srv.Close()

	p := NewProxy()
	p.SetHTTPClient(http.DefaultClient)
	cfg := &MCPServerConfig{ID: "srv-tools-over", Endpoint: srv.URL}

	_, err := p.fetchTools(context.Background(), cfg)
	if !errors.Is(err, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge, got %v", err)
	}
}

func TestMCPBounded_FetchToolsBoundedAccepted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tools":[{"name":"echo","description":"returns input"}]}`))
	}))
	defer srv.Close()

	p := NewProxy()
	p.SetHTTPClient(http.DefaultClient)
	cfg := &MCPServerConfig{ID: "srv-tools-ok", Endpoint: srv.URL}

	tools, err := p.fetchTools(context.Background(), cfg)
	if err != nil {
		t.Fatalf("expected bounded tools response accepted, got %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("unexpected tools: %+v", tools)
	}
}
