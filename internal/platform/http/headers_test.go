package http

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsSensitiveOutboundHeader(t *testing.T) {
	for _, name := range []string{
		"Authorization", "authorization", "Cookie", "X-API-Key", "x-auth-token",
		"X-External-Secret", "X-AccessKey", "X-Signature", "X-Session",
	} {
		assert.True(t, IsSensitiveOutboundHeader(name), name)
	}
	for _, name := range []string{"X-Tenant", "X-Trace-ID", "Accept", "Content-Type"} {
		assert.False(t, IsSensitiveOutboundHeader(name), name)
	}
}
