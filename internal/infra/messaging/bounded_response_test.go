package messaging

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

func oversizedMessagingResponse() *http.Response {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        make(http.Header),
		Body:          io.NopCloser(strings.NewReader(strings.Repeat("x", int(maxMessagingResponseBodyBytes)+1))),
		ContentLength: -1,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
	}
}

func TestLegacySMSProvidersBoundExternalBodies(t *testing.T) {
	ctx := context.Background()
	transport := func(*http.Request) *http.Response { return oversizedMessagingResponse() }

	t.Run("twilio", func(t *testing.T) {
		sender := NewTwilioSmsSender("sid", "token", "+10000000000")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("volcengine", func(t *testing.T) {
		sender := NewVolcengineSmsSender("ak", "sk", "account", "sign", "template")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+8613800000000", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("alibaba send", func(t *testing.T) {
		sender := NewAlibabaPNVSSenderWithTemplate("ak", "sk", "sign", "template")
		sender.HTTPClient = newTestClient(transport)
		err := sender.Send(ctx, "+8613800000000", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("alibaba get mobile", func(t *testing.T) {
		sender := NewAlibabaPNVSSender("ak", "sk")
		sender.HTTPClient = newTestClient(transport)
		_, err := sender.VerifyPhone(ctx, "verification-token")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("azure acs", func(t *testing.T) {
		sender := NewAzureACSsmsSender(
			"endpoint=https://sms.example.com/;accesskey=abcdefghijklmnopqrstuvwxyz1234567890ab",
			"+10000000000",
		)
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("tencent", func(t *testing.T) {
		sender := NewTencentSmsSender("id", "key", "app", "sign", "template", "ap-guangzhou")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+8613800000000", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
}
