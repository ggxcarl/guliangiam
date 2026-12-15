package http

import (
	"net/http"
	"net/url"
	"strings"
)

// IsSensitiveOutboundHeader marks request headers that commonly carry
// credentials, API keys, cookies or signing material. It is shared by
// read-side masking and outbound redirect policy so a header cannot be
// considered secret in one path and re-injected on another.
func IsSensitiveOutboundHeader(name string) bool {
	canonical := http.CanonicalHeaderKey(strings.TrimSpace(name))
	switch canonical {
	case "Authorization", "Proxy-Authorization", "Cookie", "Set-Cookie",
		"X-API-Key", "X-Auth", "X-Auth-Token", "X-Access-Token", "X-CSRF-Token",
		"X-Functions-Key", "X-Amz-Security-Token":
		return true
	}
	lower := strings.ToLower(canonical)
	for _, marker := range []string{
		"token", "secret", "password", "passwd", "credential", "private-key",
		"api-key", "apikey", "access-key", "auth-key", "signature", "jwt", "session",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(lower)
	return strings.HasSuffix(compact, "key")
}

// SameOrigin reports whether two URLs share scheme, hostname and effective
// port. This is intentionally stricter than net/http's parent-subdomain rule
// for explicitly configured provider/webhook credentials.
func SameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(a.Hostname(), b.Hostname()) &&
		effectivePort(a) == effectivePort(b)
}

func effectivePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return "443"
	case "http":
		return "80"
	default:
		return ""
	}
}

// HardenCrossOriginRedirect removes credential-like headers and replayable
// request bodies after any origin change, including a later redirect back to
// the original origin. Once via contains a different origin, the chain stays
// untrusted for those values.
//
// Go preserves method and body for 307/308 redirects. Header stripping alone
// therefore does not prevent verification codes, form secrets or webhook
// payloads from being disclosed to a different origin. The initial request may
// still have GetBody, so every redirect hop must call this policy again.
func HardenCrossOriginRedirect(req *http.Request, via []*http.Request) bool {
	if req == nil || len(via) == 0 {
		return false
	}
	sameOriginThroughout := true
	for _, previous := range via {
		if !SameOrigin(previous.URL, req.URL) {
			sameOriginThroughout = false
			break
		}
	}
	if sameOriginThroughout {
		return false
	}
	for name := range req.Header {
		if IsSensitiveOutboundHeader(name) {
			req.Header.Del(name)
		}
	}
	if req.Body != nil && req.Body != http.NoBody {
		_ = req.Body.Close()
	}
	req.Body = nil
	req.GetBody = nil
	req.ContentLength = 0
	req.Header.Del("Content-Encoding")
	req.Header.Del("Content-Type")
	return true
}
