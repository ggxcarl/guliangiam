package providers

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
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

func TestMaskAndMergeProviderCustomHeaders(t *testing.T) {
	stored := `{"Authorization":"Bearer legacy-secret","X-Tenant":"acme"}`
	masked := maskProviderCustomHeaders(stored)
	require.Contains(t, masked, providerHTTPHeaderMask)
	require.NotContains(t, masked, "legacy-secret")
	require.Contains(t, masked, "acme")

	var maskedHeaders map[string]string
	require.NoError(t, json.Unmarshal([]byte(masked), &maskedHeaders))
	echoed := masked
	merged := mergeProviderCustomHeaderSecrets(&echoed, stored)
	require.NotNil(t, merged)
	require.JSONEq(t, stored, *merged)

	rotated := `{"Authorization":"Bearer new-secret","X-Tenant":"acme"}`
	require.JSONEq(t, rotated, *mergeProviderCustomHeaderSecrets(&rotated, stored))

	malformed := "Authorization: Bearer raw-legacy-secret"
	require.Equal(t, providerCustomHeaderMask, maskProviderCustomHeaders(malformed))
	echoMask := providerCustomHeaderMask
	require.Equal(t, malformed, *mergeProviderCustomHeaderSecrets(&echoMask, malformed), "whole-value echo must preserve an unparseable legacy value")
}

func TestProviderConfigHeaderSecretsAreMaskedAndPreserved(t *testing.T) {
	stored := map[string]any{
		"endpoint": "https://example.test/hook",
		"headers": map[string]any{
			"Authorization": "Bearer config-secret",
			"X-Tenant":      "acme",
		},
		"customHeader": `{"X-API-Key":"custom-config-secret","X-Trace":"trace-1"}`,
		"tokenUrl":     "https://example.test/token",
	}
	masked := sanitizeConfig(stored)
	headers := masked["headers"].(map[string]any)
	require.Equal(t, providerHTTPHeaderMask, headers["Authorization"])
	require.Equal(t, "acme", headers["X-Tenant"])
	require.NotContains(t, masked["customHeader"], "custom-config-secret")
	require.Equal(t, stored["tokenUrl"], masked["tokenUrl"], "tokenUrl is protocol metadata, not a secret")

	preserved := preserveMaskedProviderSecrets(stored, masked)
	preservedHeaders := preserved["headers"].(map[string]any)
	require.Equal(t, "Bearer config-secret", preservedHeaders["Authorization"])
	require.JSONEq(t, stored["customHeader"].(string), preserved["customHeader"].(string))
}

func TestProviderConfigReadMaskThenUpdatePreservesHeaderSecrets(t *testing.T) {
	stored := map[string]any{
		"headers":      map[string]any{"Authorization": "Bearer config-secret", "X-Tenant": "acme"},
		"customHeader": `{"X-API-Key":"custom-config-secret"}`,
	}
	repo := &mockProviderRepo{
		providers: []*domain.Provider{{ID: "prov-1", OrganizationID: "org-1", Name: "notify"}},
		configs:   []*domain.ProviderConfig{{ProviderID: "prov-1", ConfigType: "webhook", Config: stored}},
	}
	svc := Service{Clock: fakeClock{fixedTime: time.Now()}, UOW: &testUnitOfWork{providerRepo: repo}}

	detail, err := svc.GetProviderConfig(context.Background(), "prov-1", "org-1")
	require.NoError(t, err)
	require.NotContains(t, detail.Config["headers"].(map[string]any)["Authorization"], "config-secret")
	require.NotContains(t, detail.Config["customHeader"], "custom-config-secret")

	err = svc.UpdateProviderConfig(context.Background(), UpdateProviderConfigCommand{
		ProviderID: "prov-1", OrganizationID: "org-1", ConfigType: "webhook", Config: detail.Config,
	})
	require.NoError(t, err)
	require.Equal(t, "Bearer config-secret", repo.configs[0].Config["headers"].(map[string]any)["Authorization"])
	require.JSONEq(t, `{"X-API-Key":"custom-config-secret"}`, repo.configs[0].Config["customHeader"].(string))
}

func TestProviderHeaderCredentialNameVariantsAndNestedConfig(t *testing.T) {
	secretValues := []string{
		"Bearer provider-authorization-secret",
		"Basic cHJveHktcHJvdmlkZXItc2VjcmV0",
		"provider-x-api-key-secret",
		"provider-x-auth-token-secret",
		"provider-x-access-token-secret",
		"provider-api-key-secret",
		"provider-apikey-secret",
		"provider-spaced-api-key-secret",
	}
	stored := map[string]string{
		"authorization":       secretValues[0],
		"Proxy-Authorization": secretValues[1],
		"x-api-key":           secretValues[2],
		"X-Auth-Token":        secretValues[3],
		"x-access-token":      secretValues[4],
		"api-key":             secretValues[5],
		"apikey":              secretValues[6],
		"  X-Api-Key  ":       secretValues[7],
		"X-Tenant":            "acme",
	}
	storedCustomHeader := `[{"name":"Authorization","value":"provider-array-secret"},{"name":"X-Tenant","value":"acme"}]`
	detail := toDetail(&domain.Provider{
		HttpHeaders:  stored,
		CustomHeader: storedCustomHeader,
	})
	for name := range stored {
		if name == "X-Tenant" {
			continue
		}
		require.Equal(t, providerHTTPHeaderMask, detail.HttpHeaders[name], name)
	}
	require.Equal(t, "acme", detail.HttpHeaders["X-Tenant"])
	for _, plaintext := range secretValues {
		require.NotContains(t, detail.CustomHeader, plaintext)
		require.NotContains(t, detail.HttpHeaders, plaintext)
	}
	require.NotContains(t, detail.CustomHeader, "provider-array-secret")
	require.Contains(t, detail.CustomHeader, providerHTTPHeaderMask)
	require.Contains(t, detail.CustomHeader, "acme")
	detailJSON, err := json.Marshal(detail)
	require.NoError(t, err)
	for _, plaintext := range secretValues {
		require.NotContains(t, string(detailJSON), plaintext)
	}
	require.NotContains(t, string(detailJSON), "provider-array-secret")
	arrayEcho := detail.CustomHeader
	require.JSONEq(t, storedCustomHeader,
		*mergeProviderCustomHeaderSecrets(&arrayEcho, storedCustomHeader))

	nonSecretRaw := ` { "X-Tenant" : "acme" } `
	require.Equal(t, nonSecretRaw, maskProviderCustomHeaders(nonSecretRaw))

	config := sanitizeConfig(map[string]any{
		"notification": map[string]any{
			"headers": []any{
				map[string]any{"name": "Authorization", "value": "provider-nested-array-secret"},
				map[string]any{"name": "X-Tenant", "value": "acme"},
			},
		},
		"customHeaders": `not-json provider-malformed-secret`,
	})
	nested := config["notification"].(map[string]any)["headers"].([]any)
	first := nested[0].(map[string]any)
	require.Equal(t, providerHTTPHeaderMask, first["value"])
	require.NotContains(t, config["notification"], "provider-nested-array-secret")
	require.Equal(t, providerCustomHeaderMask, config["customHeaders"])
	configJSON, err := json.Marshal(toConfigDetail(&domain.ProviderConfig{Config: map[string]any{
		"headers":       []any{map[string]any{"name": "Authorization", "value": "provider-nested-array-secret"}},
		"customHeaders": `not-json provider-malformed-secret`,
	}}))
	require.NoError(t, err)
	require.NotContains(t, string(configJSON), "provider-nested-array-secret")
	require.NotContains(t, string(configJSON), "provider-malformed-secret")
	for _, name := range []string{"X-Custom-Key", "X-Auth"} {
		require.True(t, sensitiveProviderHTTPHeader(name), name)
	}
	require.False(t, sensitiveProviderHTTPHeader("X-Tenant"))
}

func TestProviderConfigHeaderArrayRoundTripPreservesSecrets(t *testing.T) {
	stored := map[string]any{
		"headers": []any{
			map[string]any{"name": "Authorization", "value": "Bearer config-array-secret"},
			map[string]any{"name": "X-Tenant", "value": "acme"},
		},
	}
	masked := sanitizeConfig(stored)
	maskedArray := masked["headers"].([]any)
	require.Equal(t, providerHTTPHeaderMask, maskedArray[0].(map[string]any)["value"])
	preserved := preserveMaskedProviderSecrets(stored, masked)
	preservedArray := preserved["headers"].([]any)
	require.Equal(t, "Bearer config-array-secret", preservedArray[0].(map[string]any)["value"])

	normalized := map[string]any{"headers": map[string]any{
		"Authorization": providerHTTPHeaderMask,
		"X-Tenant":      "acme",
	}}
	preservedNormalized := preserveMaskedProviderSecrets(stored, normalized)
	normalizedHeaders := preservedNormalized["headers"].(map[string]any)
	require.Equal(t, "Bearer config-array-secret", normalizedHeaders["Authorization"])
}

func TestProviderPatchEmptyHeaderValuesPreserveSecrets(t *testing.T) {
	storedHeaders := map[string]string{"Authorization": "Bearer stored-secret", "X-Tenant": "acme"}
	storedCustom := `{"X-API-Key":"stored-custom-key","X-Tenant":"acme"}`

	require.Equal(t, map[string]string{"Authorization": "Bearer stored-secret"},
		mergeProviderHTTPHeaderSecrets(map[string]string{"Authorization": ""}, storedHeaders))
	require.Equal(t, map[string]string{}, mergeProviderHTTPHeaderSecrets(map[string]string{}, storedHeaders))

	empty := ""
	preserved := mergeProviderCustomHeaderSecrets(&empty, storedCustom)
	require.NotNil(t, preserved)
	require.JSONEq(t, storedCustom, *preserved)

	emptyObject := `{}`
	cleared := mergeProviderCustomHeaderSecrets(&emptyObject, storedCustom)
	require.NotNil(t, cleared)
	require.JSONEq(t, `{}`, *cleared)

	emptySensitiveValue := `{"X-API-Key":"","X-Tenant":"acme"}`
	merged := mergeProviderCustomHeaderSecrets(&emptySensitiveValue, storedCustom)
	require.NotNil(t, merged)
	require.JSONEq(t, `{"X-API-Key":"stored-custom-key","X-Tenant":"acme"}`, *merged)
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
	repo.providers[0].CustomHeader = `{"X-API-Key":"legacy-custom-secret","X-Tenant":"acme"}`
	settings, err := settingsFromProvider(repo.providers[0]).config("provider-1")
	require.NoError(t, err)
	repo.configs = append(repo.configs, settings)

	masked, err := svc.GetProvider(context.Background(), "provider-1", "org-1")
	require.NoError(t, err)
	require.Equal(t, providerHTTPHeaderMask, masked.HttpHeaders["Authorization"])
	require.Contains(t, masked.CustomHeader, providerHTTPHeaderMask)
	require.NotContains(t, masked.CustomHeader, "legacy-custom-secret")

	_, err = svc.Unified.Patch(context.Background(), PatchProviderCommand{
		ID: "provider-1", OrganizationID: "org-1", Revision: 1,
		HttpHeaders:  masked.HttpHeaders,
		CustomHeader: &masked.CustomHeader,
	})
	require.NoError(t, err)
	require.Equal(t, "Bearer stored-secret", repo.providers[0].HttpHeaders["Authorization"])
	require.Equal(t, "acme", repo.providers[0].HttpHeaders["X-Tenant"])
	require.JSONEq(t, `{"X-API-Key":"legacy-custom-secret","X-Tenant":"acme"}`, repo.providers[0].CustomHeader)
}
