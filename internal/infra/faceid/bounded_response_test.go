package faceid

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/stretchr/testify/require"
)

func oversizedFaceResponse() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", int(maxFaceVerificationResponseBodyBytes)+1)))
	}))
}

func TestLocalUniFaceVerifierBoundedResponse(t *testing.T) {
	server := oversizedFaceResponse()
	defer server.Close()

	verifier := NewLocalUniFaceVerifier(server.URL, "key")
	verifier.HTTPClient = server.Client()

	_, err := verifier.CompareFace(context.Background(), "image-a", "image-b")
	require.Error(t, err)
	require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "expected bounded response error, got %v", err)
}

func TestAliyunVerifierBoundedResponse(t *testing.T) {
	server := oversizedFaceResponse()
	defer server.Close()

	verifier := NewAliyunVerifier("access-key-id", "access-key-secret", server.URL)
	verifier.HTTPClient = server.Client()

	_, err := verifier.callAPI(context.Background(), map[string]string{})
	require.Error(t, err)
	require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "expected bounded response error, got %v", err)
}
