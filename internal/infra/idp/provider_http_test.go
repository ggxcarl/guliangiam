package idp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestHeaderInjectorAddsProviderHeaders(t *testing.T) {
	var seen *http.Request
	client := &http.Client{Transport: headerInjector{
		base: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			seen = req
			return &http.Response{StatusCode: 200, Body: io.NopCloser(nil)}, nil
		}),
		headers: map[string]string{"X-Tenant": "acme"},
	}}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com", http.NoBody)
	require.NoError(t, err)

	_, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, "acme", seen.Header.Get("X-Tenant"))
	assert.Empty(t, req.Header.Get("X-Tenant"), "the caller's request must not be mutated")
}

func TestProviderHeadersFollowRedirectCredentialPolicy(t *testing.T) {
	const secret = "provider-secret"
	newClient := func() *http.Client {
		client := ssrf.SafeHTTPClientWithAllowlist(5*time.Second, []string{"127.0.0.0/8", "::1/128"})
		client.Transport = headerInjector{
			base:    client.Transport,
			headers: map[string]string{"X-API-Key": secret, "X-Tenant": "acme"},
		}
		return withRedirectHeaderPolicy(client)
	}

	t.Run("same origin retains configured headers", func(t *testing.T) {
		var redirectedAPIKey string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/start" {
				http.Redirect(w, r, "/next", http.StatusFound)
				return
			}
			redirectedAPIKey = r.Header.Get("X-API-Key")
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		resp, err := newClient().Get(server.URL + "/start")
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, secret, redirectedAPIKey)
	})

	t.Run("cross origin strips and never reinjects sensitive headers", func(t *testing.T) {
		type observed struct {
			apiKey, tenant string
		}
		targetSeen := make(chan observed, 2)
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			targetSeen <- observed{r.Header.Get("X-API-Key"), r.Header.Get("X-Tenant")}
			if r.URL.Path == "/bounce" {
				http.Redirect(w, r, r.URL.Query().Get("back"), http.StatusFound)
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer target.Close()

		var sourceFinalKey string
		var finalURL string
		source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/start":
				http.Redirect(w, r, target.URL+"/landed", http.StatusFound)
			case "/leave":
				http.Redirect(w, r, target.URL+"/bounce?back="+url.QueryEscape(finalURL), http.StatusFound)
			default:
				sourceFinalKey = r.Header.Get("X-API-Key")
				w.WriteHeader(http.StatusOK)
			}
		}))
		defer source.Close()
		finalURL = source.URL + "/final"

		client := newClient()
		resp, err := client.Get(source.URL + "/start")
		require.NoError(t, err)
		_ = resp.Body.Close()
		got := <-targetSeen
		assert.Empty(t, got.apiKey)
		assert.Equal(t, "acme", got.tenant, "non-sensitive tracing headers may follow the redirect")

		// Cross origin and then back to the original origin: credentials must
		// remain suppressed for the rest of the chain.
		resp, err = client.Get(source.URL + "/leave")
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Empty(t, sourceFinalKey)
	})
}

func TestProviderHTTPClientAlwaysHasSSRFGuard(t *testing.T) {
	for _, provider := range []*providers.Provider{nil, {}} {
		client := providerHTTPClient(provider)
		require.NotNil(t, client)
		require.NotNil(t, client.Transport)
		assert.NotSame(t, http.DefaultClient, client)
	}
	assert.NotNil(t, providerHTTPClient(&providers.Provider{HttpHeaders: map[string]string{"X-Tenant": "acme"}}))
}

func TestSupportedGothProvidersAcceptSSRFHTTPClient(t *testing.T) {
	client := ssrf.SafeHTTPClientWithAllowlist(time.Second, []string{"127.0.0.0/8"})
	for _, providerType := range SupportedGothTypes() {
		if providerType == "mailru" {
			continue // native Mailru adapter below; Goth lacks a public client hook
		}
		t.Run(providerType, func(t *testing.T) {
			provider, err := NewGothProvider(providerType, &OAuthConfig{
				ClientID: "synthetic-client", ClientSecret: "synthetic-secret",
				RedirectURI: "https://console.example.test/callback", Host: "https://idp.example.test",
			})
			require.NoError(t, err)
			require.NoError(t, provider.SetHTTPClient(client))
			value := reflect.ValueOf(provider.gothProv).Elem().FieldByName("HTTPClient")
			if !value.IsValid() {
				value = reflect.ValueOf(provider.gothProv).Elem().FieldByName("Client")
			}
			require.True(t, value.IsValid())
			assert.Same(t, client, value.Interface())
		})
	}
}

func TestMailruNativeProviderUsesGuardedClientAndVendorUserInfoQuery(t *testing.T) {
	var tokenExchanged, userInfoCalled bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "synthetic-code", r.Form.Get("code"))
			tokenExchanged = true
			_, _ = w.Write([]byte(`{"access_token":"synthetic-access","token_type":"Bearer"}`))
		case "/userinfo":
			assert.Equal(t, "synthetic-access", r.URL.Query().Get("access_token"))
			userInfoCalled = true
			_, _ = w.Write([]byte(`{"id":"mailru-1","email":"user@example.test","nickname":"synthetic","first_name":"Test","last_name":"User","image":"https://avatars.example.test/a.png"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	provider := NewMailruProvider(&OAuthConfig{
		ClientID: "synthetic-client", ClientSecret: "synthetic-secret", RedirectURI: "https://console.example.test/callback",
		HTTPClient: ssrf.SafeHTTPClientWithAllowlist(time.Second, []string{"127.0.0.0/8"}),
	})
	provider.tokenURL = server.URL + "/token"
	provider.userURL = server.URL + "/userinfo"
	token, err := provider.ExchangeCode(context.Background(), "synthetic-code")
	require.NoError(t, err)
	info, err := provider.GetUserInfo(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, "mailru-1", info.ID)
	assert.Equal(t, "user@example.test", info.Email)
	assert.Equal(t, "Test User", info.DisplayName)
	assert.True(t, tokenExchanged)
	assert.True(t, userInfoCalled)
}

func TestBaseOAuthExchangeCodeSendsPKCEVerifier(t *testing.T) {
	var gotVerifier string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		gotVerifier = r.Form.Get("code_verifier")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "token-1", "token_type": "Bearer"})
	}))
	defer server.Close()

	provider := newBaseOAuth(&OAuthConfig{
		ClientID:     "client",
		ClientSecret: "secret",
		TokenURL:     server.URL,
		CodeVerifier: "verifier-0123456789abcdef0123456789abcdef",
		HTTPClient:   ssrf.SafeHTTPClientWithAllowlist(5*time.Second, []string{"127.0.0.0/8"}),
	}, "", server.URL, "")

	token, err := provider.ExchangeCode(context.Background(), "auth-code")
	require.NoError(t, err)
	assert.Equal(t, "token-1", token.AccessToken)
	assert.Equal(t, "verifier-0123456789abcdef0123456789abcdef", gotVerifier)
}

func TestSAMLProviderPrefersCertColumn(t *testing.T) {
	config := &OAuthConfig{IdPCert: "cert-from-cert-column", ClientSecret: "legacy-secret"}
	provider := NewSAMLIdPProvider(config)
	assert.Equal(t, "cert-from-cert-column", provider.idpCert)
}

func TestSanitizeURLError(t *testing.T) {
	plain := errors.New("dial failed")
	assert.Equal(t, plain, sanitizeURLError(plain), "non-url errors pass through")

	urlErr := &url.Error{Op: "Get", URL: "https://example.com/cgi-bin/gettoken?corpid=c&corpsecret=s3cret", Err: plain}
	sanitized := sanitizeURLError(urlErr)
	assert.NotContains(t, sanitized.Error(), "s3cret")
	assert.Contains(t, sanitized.Error(), "https://example.com/cgi-bin/gettoken?redacted")
	assert.True(t, errors.Is(sanitized, plain), "unwrap chain must be preserved")
}

func TestWeComInternalExchangeCodeEncodesSecretAndRedactsTransportError(t *testing.T) {
	var gotRawQuery string
	var gotQuery url.Values
	failing := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotRawQuery = req.URL.RawQuery
		gotQuery = req.URL.Query()
		return nil, errors.New("dial tcp: connection refused")
	})
	provider := NewWeComInternalProvider(&OAuthConfig{
		ClientID:     "corp-id",
		ClientSecret: "secret+with&specials",
		HTTPClient:   &http.Client{Transport: failing},
	})

	_, err := provider.ExchangeCode(context.Background(), "code-1")
	require.Error(t, err)

	assert.Equal(t, "secret+with&specials", gotQuery.Get("corpsecret"), "query must round-trip through percent encoding")
	assert.Contains(t, gotRawQuery, "corpsecret=secret%2Bwith%26specials")
	assert.NotContains(t, err.Error(), "secret%2Bwith", "transport errors must not echo the query")
	assert.NotContains(t, err.Error(), "corpsecret")
	assert.Contains(t, err.Error(), "?redacted")
}

func TestWeChatExchangeCodeRedactsSecretInTransportError(t *testing.T) {
	failing := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("no such host")
	})
	provider := NewWeChatProvider(&OAuthConfig{
		ClientID:     "app-id",
		ClientSecret: "app-secret-value",
		HTTPClient:   &http.Client{Transport: failing},
	})

	_, err := provider.ExchangeCode(context.Background(), "code-1")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "app-secret-value")
	assert.Contains(t, err.Error(), "?redacted")
}
