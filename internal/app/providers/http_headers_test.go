package providers

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMaskedProviderHTTPHeaders(t *testing.T) {
	headers := map[string]string{
		"Authorization": "Bearer super-secret-token",
		"X-API-Key":     "api-key-secret",
		"X-Tenant":      "acme",
		"X-Trace":       "trace-1",
	}
	masked := maskedProviderHTTPHeaders(headers)
	require.Equal(t, providerHTTPHeaderMask, masked["Authorization"])
	require.Equal(t, providerHTTPHeaderMask, masked["X-API-Key"])
	require.Equal(t, "acme", masked["X-Tenant"])
	require.Equal(t, "trace-1", masked["X-Trace"])
	require.Equal(t, "Bearer super-secret-token", headers["Authorization"], "masking must not mutate the outbound domain object")
}

func TestMergeProviderHTTPHeaderSecrets(t *testing.T) {
	stored := map[string]string{
		"Authorization": "Bearer old-secret",
		"X-API-Key":     "old-api-key",
		"X-Tenant":      "acme",
	}

	t.Run("mask echo preserves secrets", func(t *testing.T) {
		submitted := map[string]string{
			"Authorization": providerHTTPHeaderMask,
			"X-API-Key":     providerHTTPHeaderMask,
			"X-Tenant":      "acme",
		}
		merged := mergeProviderHTTPHeaderSecrets(submitted, stored)
		require.Equal(t, "Bearer old-secret", merged["Authorization"])
		require.Equal(t, "old-api-key", merged["X-API-Key"])
	})

	t.Run("new values rotate and omitted keys are removed", func(t *testing.T) {
		submitted := map[string]string{
			"Authorization": "Bearer new-secret",
			"X-Tenant":      "new-tenant",
		}
		merged := mergeProviderHTTPHeaderSecrets(submitted, stored)
		require.Equal(t, "Bearer new-secret", merged["Authorization"])
		require.Equal(t, "new-tenant", merged["X-Tenant"])
		_, present := merged["X-API-Key"]
		require.False(t, present)
	})

	t.Run("nil means not provided and empty clears", func(t *testing.T) {
		require.Nil(t, mergeProviderHTTPHeaderSecrets(nil, stored))
		require.Empty(t, mergeProviderHTTPHeaderSecrets(map[string]string{}, stored))
	})
}

func TestUnifiedPatchHTTPHeaderMaskPreservesStoredSecret(t *testing.T) {
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	svc, repo, _, _ := newUnifiedTestService(now)
	_, err := svc.CreateProvider(context.Background(), createIdentityCommand(""))
	require.NoError(t, err)
	repo.providers[0].HttpHeaders = map[string]string{
		"Authorization": "Bearer stored-secret",
		"X-Tenant":      "acme",
	}
	settings, err := settingsFromProvider(repo.providers[0]).config("provider-1")
	require.NoError(t, err)
	repo.configs = append(repo.configs, settings)

	masked, err := svc.GetProvider(context.Background(), "provider-1", "org-1")
	require.NoError(t, err)
	require.Equal(t, providerHTTPHeaderMask, masked.HttpHeaders["Authorization"])

	_, err = svc.Unified.Patch(context.Background(), PatchProviderCommand{
		ID: "provider-1", OrganizationID: "org-1", Revision: 1,
		HttpHeaders: masked.HttpHeaders,
	})
	require.NoError(t, err)
	require.Equal(t, "Bearer stored-secret", repo.providers[0].HttpHeaders["Authorization"])
	require.Equal(t, "acme", repo.providers[0].HttpHeaders["X-Tenant"])
}
