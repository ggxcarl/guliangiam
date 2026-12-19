package storage

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
)

func newAzureTestStorage(t *testing.T, srv *httptest.Server) *AzureBlobStorage {
	t.Helper()
	return &AzureBlobStorage{
		accountName:   "testaccount",
		accountKey:    base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")),
		containerName: "test-container",
		baseURL:       srv.URL,
		httpClient:    srv.Client(),
	}
}

// Upstream error responses must not be buffered unbounded into the returned
// diagnostic error.
func TestAzureBounded_ErrorDiagnosticBodiesAreCapped(t *testing.T) {
	hugeError := strings.Repeat("E", int(maxAzureErrorResponseBodyBytes)+1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(hugeError))
	}))
	defer srv.Close()

	a := newAzureTestStorage(t, srv)
	ctx := context.Background()

	putErr := a.Put(ctx, "k", []byte("data"), "text/plain")
	_, getErr := a.Get(ctx, "k")
	delErr := a.Delete(ctx, "k")
	listErr := func() error { _, e := a.List(ctx, ""); return e }()

	for name, err := range map[string]error{
		"put": putErr, "get": getErr, "delete": delErr, "list": listErr,
	} {
		if err == nil {
			t.Errorf("%s: expected error for 500 response", name)
			continue
		}
		msg := err.Error()
		if strings.Contains(msg, strings.Repeat("E", 1024)) {
			t.Errorf("%s: diagnostic error embeds oversized upstream body", name)
		}
		if len(msg) > 4096 {
			t.Errorf("%s: diagnostic error unexpectedly large: %d bytes", name, len(msg))
		}
	}
}

// A success XML enumeration larger than the list cap is rejected with the
// stable sentinel instead of being buffered without limit.
func TestAzureBounded_ListOversizedRejected(t *testing.T) {
	payload := make([]byte, maxAzureListResponseBodyBytes+1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	a := newAzureTestStorage(t, srv)
	_, err := a.List(context.Background(), "")
	if !errors.Is(err, httpbody.ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge in chain, got %v", err)
	}
}

// A bounded, well-formed enumeration still decodes.
func TestAzureBounded_ListBoundedAccepted(t *testing.T) {
	xmlBody := `<?xml version="1.0" encoding="utf-8"?>
<EnumerationResults ServiceEndpoint="http://example.invalid/">
  <Blobs>
    <Blob><Name>a.txt</Name><Properties><Content-Length>3</Content-Length></Properties></Blob>
    <Blob><Name>b.txt</Name><Properties><Content-Length>5</Content-Length></Properties></Blob>
  </Blobs>
</EnumerationResults>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(xmlBody))
	}))
	defer srv.Close()

	a := newAzureTestStorage(t, srv)
	infos, err := a.List(context.Background(), "")
	if err != nil {
		t.Fatalf("expected bounded list accepted, got %v", err)
	}
	if len(infos) != 2 || infos[0].Key != "a.txt" || infos[0].Size != 3 {
		t.Fatalf("unexpected enumeration: %+v", infos)
	}
}
