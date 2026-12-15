package idp

import (
	"context"
	"net/http"
	"time"

	"github.com/guliangiam/guliangiam/internal/domain/providers"
	platformhttp "github.com/guliangiam/guliangiam/internal/platform/http"
	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

// providerHTTPClient builds the outbound client for a provider row. Native
// providers accept nil as their SSRF-guarded default; Goth providers require
// an explicit client because their own fallback is http.DefaultClient. Return
// the shared safe client when no row-specific behavior is needed.
func providerHTTPClient(p *providers.Provider) *http.Client {
	if p == nil {
		return ssrf.DefaultHTTPClient
	}
	base := ssrf.DefaultHTTPClient
	if p.EnableProxy {
		base = ssrf.SafeProxyHTTPClient(30 * time.Second)
	}
	if len(p.HttpHeaders) == 0 {
		return base
	}
	clone := *base
	transport := clone.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	clone.Transport = headerInjector{base: transport, headers: p.HttpHeaders}
	return withRedirectHeaderPolicy(&clone)
}

func withRedirectHeaderPolicy(client *http.Client) *http.Client {
	previousRedirect := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if previousRedirect != nil {
			if err := previousRedirect(req, via); err != nil {
				return err
			}
		} else if err := ssrf.CheckRedirect(req, via); err != nil {
			return err
		}
		suppressSensitiveHeadersAfterCrossOriginRedirect(req, via)
		return nil
	}
	return client
}

func suppressSensitiveHeadersAfterCrossOriginRedirect(req *http.Request, via []*http.Request) {
	if platformhttp.HardenCrossOriginRedirect(req, via) {
		*req = *req.WithContext(context.WithValue(req.Context(), redirectHeaderPolicyKey{}, true))
	}
}

// headerWasStrippedByRedirect marks a request whose sensitive custom headers
// were removed by CheckRedirect. RoundTrip must not inject them again. The
// context value is local to this request chain and is never derived from input.
type redirectHeaderPolicyKey struct{}

func sensitiveHeadersStrippedByRedirect(req *http.Request) bool {
	stripped, _ := req.Context().Value(redirectHeaderPolicyKey{}).(bool)
	return stripped
}

// headerInjector adds the provider's configured HTTP headers to every outbound
// request without mutating the caller's request object.
type headerInjector struct {
	base    http.RoundTripper
	headers map[string]string
}

func (h headerInjector) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	suppressSensitive := sensitiveHeadersStrippedByRedirect(req)
	for key, value := range h.headers {
		if suppressSensitive && platformhttp.IsSensitiveOutboundHeader(key) {
			continue
		}
		clone.Header.Set(key, value)
	}
	return h.base.RoundTrip(clone)
}
