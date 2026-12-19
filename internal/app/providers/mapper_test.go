package providers

import (
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/stretchr/testify/assert"
)

func TestToListItem(t *testing.T) {
	t.Run("full_mapping", func(t *testing.T) {
		now := time.Now()
		provider := &domain.Provider{
			ID:             "prov-001",
			OrganizationID: "org-001",
			Name:           "google-oidc",
			DisplayName:    "Google OIDC",
			Category:       "OIDC",
			ProviderType:   "google",
			SubType:        "oauth2",
			ClientID:       "client-123",
			ProviderURL:    "https://accounts.google.com",
			CreatedAt:      now,
			UpdatedAt:      now,
		}

		result := toListItem(provider)

		assert.Equal(t, "prov-001", result.ID)
		assert.Equal(t, "google-oidc", result.Name)
		assert.Equal(t, "OIDC", result.Category)
		assert.Equal(t, "google", result.ProviderType)
	})
}

func TestToDetail(t *testing.T) {
	t.Run("wecom_agent_id_round_trip", func(t *testing.T) {
		now := time.Now()
		provider := &domain.Provider{
			ID:             "prov-wecom",
			OrganizationID: "org-001",
			Name:           "wecom-internal",
			Category:       "OAuth",
			ProviderType:   "WeCom",
			ClientID:       "ww1234567890abcd",
			AgentID:        "1000002",
			CreatedAt:      now,
			UpdatedAt:      now,
		}

		result := toDetail(provider)

		assert.Equal(t, "1000002", result.AgentID)
	})

	t.Run("full_mapping", func(t *testing.T) {
		now := time.Now()
		provider := &domain.Provider{
			ID:             "prov-001",
			OrganizationID: "org-001",
			Name:           "google-oidc",
			DisplayName:    "Google OIDC",
			Category:       "OIDC",
			ProviderType:   "google",
			ClientSecret:   "secret-456",
			Scopes:         []string{"openid", "profile"},
			Revision:       1,
			CreatedAt:      now,
			UpdatedAt:      now,
		}

		result := toDetail(provider)

		assert.Equal(t, "prov-001", result.ID)
		assert.True(t, result.ClientSecretSet, "ClientSecret should be marked as set")
		assert.NotEmpty(t, result.ClientSecretMasked, "ClientSecretMasked should be populated")
		assert.NotEqual(t, "secret-456", result.ClientSecretMasked, "mask must not equal the plaintext")
		assert.Equal(t, []string{"openid", "profile"}, result.Scopes)
	})

	t.Run("sensitive_http_headers_are_masked", func(t *testing.T) {
		provider := &domain.Provider{HttpHeaders: map[string]string{
			"Authorization": "Bearer plaintext-token",
			"X-API-Key":     "plaintext-api-key",
			"X-Tenant":      "acme",
		}}
		result := toDetail(provider)
		assert.Equal(t, providerHTTPHeaderMask, result.HttpHeaders["Authorization"])
		assert.Equal(t, providerHTTPHeaderMask, result.HttpHeaders["X-API-Key"])
		assert.Equal(t, "acme", result.HttpHeaders["X-Tenant"])
		assert.Equal(t, "Bearer plaintext-token", provider.HttpHeaders["Authorization"])
	})
}

func TestToConfigDetail(t *testing.T) {
	t.Run("full_mapping", func(t *testing.T) {
		now := time.Now()
		config := &domain.ProviderConfig{
			ProviderID: "prov-001",
			ConfigType: "oidc",
			Config:     map[string]any{"issuer": "https://idp.example.com"},
			UpdatedAt:  now,
		}

		result := toConfigDetail(config)

		assert.Equal(t, "prov-001", result.ProviderID)
		assert.Equal(t, "oidc", result.ConfigType)
	})

	t.Run("nested_and_array_secrets_are_masked_without_mutating_stored_config", func(t *testing.T) {
		stored := map[string]any{
			"idvSceneId":     "scene-1",
			"sharedSecret":   "radius-shared-secret",
			"tokenUrl":       "https://idp.example.com/token",
			"secretId":       "cloud-access-key-id",
			"passwordPolicy": "strong",
			"nested": map[string]any{
				"apiKey":   "nested-api-key",
				"endpoint": "https://idp.example.com",
			},
			"items": []any{
				map[string]any{"accessToken": "array-token", "name": "safe"},
				"plain-array-value",
			},
		}
		result := toConfigDetail(&domain.ProviderConfig{
			ProviderID: "prov-001", ConfigType: "radius", Config: stored,
		})

		assert.Equal(t, "scene-1", result.Config["idvSceneId"])
		assert.Equal(t, "******", result.Config["sharedSecret"])
		assert.Equal(t, "https://idp.example.com/token", result.Config["tokenUrl"])
		assert.Equal(t, "cloud-access-key-id", result.Config["secretId"])
		assert.Equal(t, "strong", result.Config["passwordPolicy"])
		nested := result.Config["nested"].(map[string]any)
		assert.Equal(t, "******", nested["apiKey"])
		assert.Equal(t, "https://idp.example.com", nested["endpoint"])
		items := result.Config["items"].([]any)
		first := items[0].(map[string]any)
		assert.Equal(t, "******", first["accessToken"])
		assert.Equal(t, "safe", first["name"])
		// Sanitization must not mutate the domain object used by the runtime.
		assert.Equal(t, "radius-shared-secret", stored["sharedSecret"])
		assert.Equal(t, "nested-api-key", stored["nested"].(map[string]any)["apiKey"])
	})
}
