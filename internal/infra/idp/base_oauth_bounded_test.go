package idp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
)

func TestBaseOAuthProvider_BoundedExternalResponses(t *testing.T) {
	oversized := bytes.Repeat([]byte("a"), int(maxOAuthResponseBodyBytes)+1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(oversized)
	}))
	defer srv.Close()

	config := &OAuthConfig{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		RedirectURI:  "http://127.0.0.1/callback",
		HTTPClient:   srv.Client(),
	}
	provider := newBaseOAuth(config, srv.URL+"/authorize", srv.URL+"/token", srv.URL+"/userinfo")
	ctx := context.Background()

	t.Run("generic request JSON", func(t *testing.T) {
		body, status, err := provider.requestJSON(ctx, http.MethodGet, srv.URL, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
		if body != nil {
			t.Fatalf("oversized body must not be returned, got %d bytes", len(body))
		}
		if !errors.Is(err, httpbody.ErrBodyTooLarge) {
			t.Fatalf("err = %v, want ErrBodyTooLarge in chain", err)
		}
	})

	t.Run("exchange code", func(t *testing.T) {
		token, err := provider.ExchangeCode(ctx, "code")
		if token != nil {
			t.Fatalf("token must be nil on overflow: %+v", token)
		}
		if !errors.Is(err, httpbody.ErrBodyTooLarge) {
			t.Fatalf("err = %v, want ErrBodyTooLarge in chain", err)
		}
	})

	t.Run("user info", func(t *testing.T) {
		info, err := provider.GetUserInfo(ctx, &OAuthToken{AccessToken: "access-token"})
		if info != nil {
			t.Fatalf("user info must be nil on overflow: %+v", info)
		}
		if !errors.Is(err, httpbody.ErrBodyTooLarge) {
			t.Fatalf("err = %v, want ErrBodyTooLarge in chain", err)
		}
	})
}
