package gateway

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHealthCheckURLDoesNotPanicOnShortHosts(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		sslMode    string
		forceHTTPS bool
		want       string
	}{
		{name: "single character", host: "a", want: "http://a"},
		{name: "three characters", host: "abc", want: "http://abc"},
		{name: "short host forced https", host: "a", forceHTTPS: true, want: "https://a"},
		{name: "explicit http wins over force", host: "http://example.test/health", forceHTTPS: true, want: "http://example.test/health"},
		{name: "explicit https preserved", host: "https://example.test/health", forceHTTPS: true, want: "https://example.test/health"},
		{name: "uppercase scheme preserved", host: "HTTPS://example.test", want: "HTTPS://example.test"},
		{name: "plain host", host: "gateway.example.test", want: "http://gateway.example.test"},
		{name: "ssl off uses http", host: "gateway.example.test", sslMode: "off", forceHTTPS: true, want: "http://gateway.example.test"},
		{name: "whitespace trimmed", host: "  gateway.example.test  ", want: "http://gateway.example.test"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, healthCheckURL(tt.host, tt.sslMode, tt.forceHTTPS))
		})
	}
}
