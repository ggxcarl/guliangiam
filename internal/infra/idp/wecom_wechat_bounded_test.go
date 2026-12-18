package idp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/stretchr/testify/require"
)

func oversizedResponse() *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body: io.NopCloser(
			strings.NewReader(strings.Repeat("x", int(maxOAuthResponseBodyBytes)+1)),
		),
	}
}

func TestWeComAndMiniProgramProvidersBoundExternalBodies(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T) error
	}{
		{
			name: "wecom third-party token",
			run: func(t *testing.T) error {
				provider := NewWeComThirdPartyProvider(&OAuthConfig{
					ClientID:     "corp-id",
					ClientSecret: "secret",
					HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return oversizedResponse(), nil
					})},
				})
				_, err := provider.ExchangeCode(context.Background(), "code-1")
				return err
			},
		},
		{
			name: "wecom third-party login info",
			run: func(t *testing.T) error {
				provider := NewWeComThirdPartyProvider(&OAuthConfig{
					ClientID:     "corp-id",
					ClientSecret: "secret",
					HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return oversizedResponse(), nil
					})},
				})
				_, err := provider.GetUserInfo(context.Background(), &OAuthToken{Scope: "auth-code"})
				return err
			},
		},
		{
			name: "wecom internal token",
			run: func(t *testing.T) error {
				provider := NewWeComInternalProvider(&OAuthConfig{
					ClientID:     "corp-id",
					ClientSecret: "secret",
					HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return oversizedResponse(), nil
					})},
				})
				_, err := provider.ExchangeCode(context.Background(), "code-1")
				return err
			},
		},
		{
			name: "wecom internal user id",
			run: func(t *testing.T) error {
				provider := NewWeComInternalProvider(&OAuthConfig{
					ClientID:     "corp-id",
					ClientSecret: "secret",
					HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return oversizedResponse(), nil
					})},
				})
				_, err := provider.GetUserInfo(context.Background(), &OAuthToken{Scope: "code-1"})
				return err
			},
		},
		{
			name: "wechat miniprogram session",
			run: func(t *testing.T) error {
				provider := NewWeChatMiniProgramProvider(&OAuthConfig{
					ClientID:     "app-id",
					ClientSecret: "secret",
					HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return oversizedResponse(), nil
					})},
				})
				_, err := provider.GetSessionByCode(context.Background(), "js-code")
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.run(t)
			require.Error(t, err)
			require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "expected bounded read error, got %v", err)
		})
	}
}
