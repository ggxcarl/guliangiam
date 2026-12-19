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

func oversizedResponseOfSize(n int) *http.Response {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        make(http.Header),
		Body:          io.NopCloser(strings.NewReader(strings.Repeat("x", n))),
		ContentLength: -1,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
	}
}

// TestRemainingSMSProvidersBoundExternalBodies covers the legacy SMS adapters
// that previously used a bare io.LimitReader without +1 and silently truncated
// oversized vendor responses.
func TestRemainingSMSProvidersBoundExternalBodies(t *testing.T) {
	ctx := context.Background()
	transport := func(*http.Request) *http.Response { return oversizedMessagingResponse() }

	t.Run("plivo", func(t *testing.T) {
		sender := NewPlivoSmsSender("id", "token", "+10000000000")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("jdcloud", func(t *testing.T) {
		sender := NewJDCloudSmsSender("ak", "sk", "sign-id", "tpl-id", "cn-north-1")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+8613800000000", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("yunpian", func(t *testing.T) {
		sender := NewYunpianSmsSender("api-key", "sign", "code=%s", "https://sms.yunpian.com")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "13800000000", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("sinch token endpoint", func(t *testing.T) {
		sender := NewSinchSmsSender("key-id", "key-secret", "project", "+10000000000", "https://sms.example.com")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("sinch send endpoint", func(t *testing.T) {
		sender := NewSinchSmsSender("key-id", "key-secret", "project", "+10000000000", "https://sms.example.com")
		sender.TokenURL = "https://auth.example.com/oauth2/token"
		sender.client = newTestClient(func(req *http.Request) *http.Response {
			if req.URL.Host == "auth.example.com" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"access_token":"token-1"}`)),
				}
			}
			return oversizedMessagingResponse()
		})
		err := sender.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("africastalking", func(t *testing.T) {
		sender := NewAfricastalkingSmsSender("user", "api-key", "+10000000000")
		sender.client = newTestClient(transport)
		err := sender.Send(ctx, "+254711000000", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})

	t.Run("smsbao uses 1KiB status body limit", func(t *testing.T) {
		sender := NewSmsBaoSender("user", "0123456789abcdef0123456789abcdef", "Sign", "%s", "")
		sender.client = newTestClient(func(*http.Request) *http.Response {
			return oversizedResponseOfSize(int(smsBaoResponseBodyBytes) + 1)
		})
		err := sender.Send(ctx, "13800000000", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
}

// TestEmailAndRemainingSMSProvidersBoundExternalBodies covers the 2026-12-18
// sweep: eight more email vendors, Submail and the three SMS adapters that
// still used a bare io.LimitReader without +1.
func TestEmailAndRemainingSMSProvidersBoundExternalBodies(t *testing.T) {
	ctx := context.Background()
	transport := func(*http.Request) *http.Response { return oversizedMessagingResponse() }

	t.Run("postmark", func(t *testing.T) {
		s := NewPostmarkEmailSender("token", "from@example.com", "")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("mailersend", func(t *testing.T) {
		s := NewMailerSendEmailSender("token", "from@example.com", "From", "")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("brevo", func(t *testing.T) {
		s := NewBrevoEmailSender("key", "from@example.com", "From")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("sendcloud", func(t *testing.T) {
		s := NewSendCloudEmailSender("user", "key", "from@example.com", "From", "")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("zoho", func(t *testing.T) {
		s := NewZohoMailEmailSender("token", "acct", "from@example.com", "")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("mailgun", func(t *testing.T) {
		s := NewMailgunEmailSender("key", "mg.example.com", "from@example.com", "")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("tencent ses", func(t *testing.T) {
		s := NewTencentSESEmailSender("id", "key", "from@example.com", "ap-guangzhou", "")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("directmail", func(t *testing.T) {
		s := NewDirectMailEmailSender("ak", "sk", "from@example.com", "cn-hangzhou", "")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("submail", func(t *testing.T) {
		s := NewSubmailEmailSender("app", "key", "from@example.com")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "to@example.com", "S", "B")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("clickatell", func(t *testing.T) {
		s := NewClickatellSmsSender("key", "+10000000000")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("vonage", func(t *testing.T) {
		s := NewVonageSmsSender("key", "secret", "+10000000000")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
	t.Run("bird", func(t *testing.T) {
		s := NewBirdSmsSender("key", "+10000000000")
		s.client = newTestClient(transport)
		err := s.Send(ctx, "+10000000001", "123456")
		require.Error(t, err)
		require.True(t, errors.Is(err, httpbody.ErrBodyTooLarge), "got %v", err)
	})
}
