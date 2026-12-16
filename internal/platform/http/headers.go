package http

import (
	"net/http"
	"net/url"

	"github.com/guliangiam/guliangiam/internal/platform/outboundhttp"
)

// Outbound policy lives in outboundhttp so startup config providers can use
// it without importing platform/http (which depends on config).
func IsSensitiveOutboundHeader(name string) bool {
	return outboundhttp.IsSensitiveOutboundHeader(name)
}

func SameOrigin(a, b *url.URL) bool {
	return outboundhttp.SameOrigin(a, b)
}

func HardenCrossOriginRedirect(req *http.Request, via []*http.Request) bool {
	return outboundhttp.HardenCrossOriginRedirect(req, via)
}
