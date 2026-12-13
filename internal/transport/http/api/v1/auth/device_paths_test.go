package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeviceVerifyRequestUsesTrustedSessionIdentity(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device/verify", nil)
	req = req.WithContext(WithSessionContext(req.Context(), SessionContext{
		UserID: "user-1", OrganizationID: "org-1", Username: "alice",
	}))
	command := DeviceVerifyRequest{UserCode: "ABCD-EFGH"}.toCommand(req)
	assert.Equal(t, "user-1", command.UserID)
	assert.Equal(t, "org-1", command.OrganizationID)
	assert.Equal(t, "alice", command.Username)

	// A request without verified session context yields empty IDs; the app
	// layer rejects it rather than trusting headers or body-supplied identity.
	anonymous := DeviceVerifyRequest{UserCode: "ABCD-EFGH"}.toCommand(httptest.NewRequest(http.MethodPost, "/api/v1/auth/device/verify", nil))
	assert.Empty(t, anonymous.UserID)
	assert.Empty(t, anonymous.OrganizationID)
}

func TestDecodeDeviceTokenRequestAliasesAndClientAuth(t *testing.T) {
	t.Run("snake case json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device/token", strings.NewReader(`{"grant_type":"urn:ietf:params:oauth:grant-type:device_code","client_id":"client-1","device_code":"device-1"}`))
		req.Header.Set("Content-Type", "application/json")
		var decoded DeviceTokenRequest
		require.NoError(t, decodeDeviceOAuthRequest(req, &decoded))
		assert.Equal(t, "client-1", decoded.ClientID)
		assert.Equal(t, "device-1", decoded.DeviceCode)
		assert.Equal(t, "urn:ietf:params:oauth:grant-type:device_code", decoded.GrantType)
	})

	t.Run("legacy camel case json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device/token", strings.NewReader(`{"clientId":"client-1","clientSecret":"secret","deviceCode":"device-1"}`))
		req.Header.Set("Content-Type", "application/json")
		var decoded DeviceTokenRequest
		require.NoError(t, decodeDeviceOAuthRequest(req, &decoded))
		assert.Equal(t, "client-1", decoded.ClientID)
		assert.Equal(t, "secret", decoded.ClientSecret)
		assert.Equal(t, "client_secret_post", decoded.ClientAuthMethod)
	})

	t.Run("form and basic", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device/token", strings.NewReader("grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code&device_code=device-1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth("client-1", "basic-secret")
		var decoded DeviceTokenRequest
		require.NoError(t, decodeDeviceOAuthRequest(req, &decoded))
		assert.Equal(t, "client-1", decoded.ClientID)
		assert.Equal(t, "basic-secret", decoded.ClientSecret)
		assert.Equal(t, "client_secret_basic", decoded.ClientAuthMethod)
	})

	t.Run("mixed basic and body secret rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device/token", strings.NewReader(`{"clientId":"client-1","clientSecret":"body","deviceCode":"device-1"}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth("client-1", "basic-secret")
		var decoded DeviceTokenRequest
		err := decodeDeviceOAuthRequest(req, &decoded)
		require.Error(t, err)
		assert.Equal(t, "invalid_client", err.(apperrors.ProtocolCodeError).ProtocolCode())
	})

	t.Run("conflicting aliases rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device/token", strings.NewReader(`{"clientId":"client-1","client_id":"client-2","deviceCode":"device-1"}`))
		req.Header.Set("Content-Type", "application/json")
		var decoded DeviceTokenRequest
		err := decodeDeviceOAuthRequest(req, &decoded)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "conflicting values")
	})
}

func TestDeviceAuthorizeCommandCarriesRequestClientEvidence(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://iam.example.com/api/v1/auth/device/authorize", strings.NewReader(`{"client_id":"client-1","client_assertion":"assertion","client_assertion_type":"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"}`))
	req.Header.Set("Content-Type", "application/json")
	var decoded DeviceAuthorizeRequest
	require.NoError(t, decodeDeviceOAuthRequest(req, &decoded))
	command := decoded.toCommand(req)
	assert.Equal(t, "assertion", command.ClientAssertion)
	assert.Equal(t, "private_key_jwt", command.ClientAuthMethod)
	assert.Equal(t, "https://iam.example.com/api/v1/auth/device/authorize", command.TokenEndpointURL)
}

func TestDeviceFlowAnonymousBoundary(t *testing.T) {
	public := []string{"/api/v1/auth/device/authorize", "/api/v1/auth/device/token"}
	for _, path := range public {
		if !isTrulyPublicRequest(http.MethodPost, path) {
			t.Fatalf("%s must be anonymous for RFC 8628", path)
		}
	}
	sessionBound := []string{"/api/v1/auth/device/verify", "/api/v1/auth/device/cancel"}
	for _, path := range sessionBound {
		if isTrulyPublicRequest(http.MethodPost, path) {
			t.Fatalf("%s must require a session", path)
		}
		if !isAuthRequiringSession(path) {
			t.Fatalf("%s must be session-required", path)
		}
	}
}
