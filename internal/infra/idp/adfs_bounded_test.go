package idp

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/stretchr/testify/require"
)

func TestADFSProviderBoundedExternalBodies(t *testing.T) {
	newProvider := func() *ADFSProvider {
		return NewADFSProvider(&OAuthConfig{
			ClientID:     "client-id",
			ClientSecret: "secret",
			HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return oversizedResponse(), nil
			})},
		})
	}

	t.Run("token endpoint", func(t *testing.T) {
		_, err := newProvider().ExchangeCode(context.Background(), "code-1")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "expected bounded token error, got %v", err)
	})

	t.Run("userinfo endpoint", func(t *testing.T) {
		_, err := newProvider().getUserInfoFromEndpoint(context.Background(), &OAuthToken{AccessToken: "token-1"})
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "expected bounded userinfo error, got %v", err)
	})
}
