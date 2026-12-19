package providers

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProbeHTTPNetworkPolicy(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		assert.Equal(t, http.MethodHead, r.Method)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ctx := context.Background()
	result, err := probeHTTPWithPolicy(ctx, nil, ProviderNetworkPolicy{}, server.URL, 2*time.Second)
	require.NoError(t, err)
	require.False(t, result.Connected, "loopback must be blocked by default: %+v", result)
	require.Zero(t, requests.Load(), "default SSRF policy must reject before the test listener is reached")

	result, err = probeHTTPWithPolicy(ctx, nil, ProviderNetworkPolicy{AllowPrivateTargets: true}, server.URL, 2*time.Second)
	require.NoError(t, err)
	require.True(t, result.Connected, "explicit private-target policy should allow the probe: %+v", result)
	require.Equal(t, int32(1), requests.Load())
	require.Equal(t, http.StatusNoContent, result.StatusCode)

	// The exception never includes link-local cloud instance metadata.
	result, err = probeHTTPWithPolicy(ctx, nil, ProviderNetworkPolicy{AllowPrivateTargets: true},
		"http://169.254.169.254/latest/meta-data/", 500*time.Millisecond)
	require.NoError(t, err)
	require.False(t, result.Connected)
}

func TestAuditPrivateProbeEmitsStructuredWarningOnlyWhenEnabled(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	policy := ProviderNetworkPolicy{}
	policy.auditPrivateProbe(context.Background(), "p-1", "org-1", "identity", "http://127.0.0.1:8080/hook")
	assert.Empty(t, logs.String())

	policy.AllowPrivateTargets = true
	policy.auditPrivateProbe(context.Background(), "p-1", "org-1", "identity", "http://127.0.0.1:8080/hook?token=synthetic-secret")
	output := logs.String()
	assert.Contains(t, output, "provider.private_probe.allowed")
	assert.Contains(t, output, "provider_id=p-1")
	assert.Contains(t, output, "organization_id=org-1")
	assert.Contains(t, output, "endpoint_host=127.0.0.1:8080")
	assert.False(t, strings.Contains(output, "synthetic-secret"), "endpoint query must not be logged")
}

func TestIDVEndpointCredentialBinding(t *testing.T) {
	provider := &Provider{
		Registration: domain.Registration{ID: "p-1", Family: domain.FamilyIdentity, Kind: idvKindJumio},
		row: &domain.Provider{
			ID: "p-1", Category: domain.CategoryIDVerification, Kind: idvKindJumio,
			ProviderType: idvKindJumio, ProviderURL: "https://api.example.com/v4",
		},
	}

	t.Run("same host path change does not require secret", func(t *testing.T) {
		cmd, err := validateIDVEndpointCredentialBinding(provider, nil,
			map[string]any{"idvEndpoint": "https://api.example.com/other"}, ProviderNetworkPolicy{}, nil, nil)
		require.NoError(t, err)
		require.Nil(t, cmd)
	})

	t.Run("host change without fresh secret is rejected", func(t *testing.T) {
		_, err := validateIDVEndpointCredentialBinding(provider, nil,
			map[string]any{"idvEndpoint": "https://attacker.example.com/v4"}, ProviderNetworkPolicy{}, nil, nil)
		requireErrorCode(t, err, apperrors.CodeUnprocessableEntity)
	})

	t.Run("masked secret is not re-entry", func(t *testing.T) {
		masked := "******"
		_, err := validateIDVEndpointCredentialBinding(provider, nil,
			map[string]any{"idvEndpoint": "https://attacker.example.com/v4"}, ProviderNetworkPolicy{}, &masked, nil)
		requireErrorCode(t, err, apperrors.CodeUnprocessableEntity)
	})

	t.Run("host allowlist permits regional endpoint", func(t *testing.T) {
		cmd, err := validateIDVEndpointCredentialBinding(provider, nil,
			map[string]any{"idvEndpoint": "https://regional.example.com/v4"},
			ProviderNetworkPolicy{IDVAllowedEndpointHosts: []string{"regional.example.com"}}, nil, nil)
		require.NoError(t, err)
		require.Nil(t, cmd)
	})

	t.Run("fresh client secret is returned for same transaction rotation", func(t *testing.T) {
		fresh := "new-secret"
		cmd, err := validateIDVEndpointCredentialBinding(provider, nil,
			map[string]any{"idvEndpoint": "https://regional.example.com/v4"}, ProviderNetworkPolicy{}, &fresh, nil)
		require.NoError(t, err)
		require.NotNil(t, cmd)
		require.Equal(t, secretTypeClientSecret, cmd.SecretType)
		require.Equal(t, fresh, cmd.Plaintext)
	})

	t.Run("aliyun uses password secret type", func(t *testing.T) {
		aliyun := &Provider{
			Registration: domain.Registration{Family: domain.FamilyIdentity, Kind: idvKindAliyunIDV},
			row:          &domain.Provider{Category: domain.CategoryIDVerification, Kind: idvKindAliyunIDV, ProviderURL: "https://old.example.com"},
		}
		fresh := "new-access-key-secret"
		cmd, err := validateIDVEndpointCredentialBinding(aliyun, nil,
			map[string]any{"idvEndpoint": "https://new.example.com"}, ProviderNetworkPolicy{}, nil, &fresh)
		require.NoError(t, err)
		require.NotNil(t, cmd)
		require.Equal(t, secretTypePassword, cmd.SecretType)
	})

	t.Run("non IDV config remains unrestricted", func(t *testing.T) {
		other := &Provider{row: &domain.Provider{Category: domain.CategorySMS, ProviderURL: "https://sms.example.com"}}
		cmd, err := validateIDVEndpointCredentialBinding(other, nil,
			map[string]any{"idvEndpoint": "https://attacker.example.com"}, ProviderNetworkPolicy{}, nil, nil)
		require.NoError(t, err)
		require.Nil(t, cmd)
	})
}

func requireErrorCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, code, appErr.Code)
}
