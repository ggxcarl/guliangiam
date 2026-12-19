package aiupstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/httpbody"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// aiDoRequestFunc invokes the adapter-specific non-streaming HTTP plumbing.
type aiDoRequestFunc func(rt http.RoundTripper) ([]byte, error)

func aiAdapterCases(t *testing.T) map[string]aiDoRequestFunc {
	t.Helper()
	return map[string]aiDoRequestFunc{
		"openai_compat": func(rt http.RoundTripper) ([]byte, error) {
			a := NewOpenAICompat("https://upstream.example.invalid/v1", "test-key", time.Second)
			a.httpClient = &http.Client{Transport: rt}
			return a.doRequest(context.Background(), http.MethodPost, "/chat/completions", nil)
		},
		"anthropic": func(rt http.RoundTripper) ([]byte, error) {
			a := NewAnthropicMessages("https://upstream.example.invalid", "test-key", time.Second)
			a.httpClient = &http.Client{Transport: rt}
			return a.doRequest(context.Background(), http.MethodPost, "/v1/messages", nil)
		},
		"gemini": func(rt http.RoundTripper) ([]byte, error) {
			a := NewGeminiGenerateContent("https://upstream.example.invalid", "test-key", time.Second)
			a.httpClient = &http.Client{Transport: rt}
			return a.doRequest(context.Background(), http.MethodPost, "/v1beta/models/test:generateContent", nil)
		},
	}
}

func aiRoundTripperWithBody(payload []byte) transportRoundTripper {
	return transportRoundTripper(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(bytes.NewReader(payload)),
			ContentLength: -1, // emulate a chunked/unknown-length upstream body
		}, nil
	})
}

// Non-streaming adapter reads must reject bodies larger than the package cap
// and preserve the stable sentinel through the platform error cause chain.
func TestAdaptersDoRequest_OversizedBodyRejected(t *testing.T) {
	oversized := make([]byte, maxUpstreamResponseBodyBytes+1)
	for name, do := range aiAdapterCases(t) {
		t.Run(name, func(t *testing.T) {
			_, err := do(aiRoundTripperWithBody(oversized))
			require.Error(t, err)
			assert.True(t, errors.Is(err, httpbody.ErrBodyTooLarge),
				"expected ErrBodyTooLarge in chain, got %v", err)

			var ae *apperrors.Error
			require.ErrorAs(t, err, &ae)
			assert.Equal(t, apperrors.CodeUnavailable, ae.Code)
		})
	}
}

// Bodies at or below the cap must still flow through unchanged.
func TestAdaptersDoRequest_BoundedBodyAccepted(t *testing.T) {
	payload := []byte(`{"id":"chatcmpl-bounded","object":"chat.completion"}`)
	for name, do := range aiAdapterCases(t) {
		t.Run(name, func(t *testing.T) {
			raw, err := do(aiRoundTripperWithBody(payload))
			require.NoError(t, err)
			assert.Equal(t, payload, raw)
		})
	}
}
