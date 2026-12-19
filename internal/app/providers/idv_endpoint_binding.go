package providers

import (
	"net/url"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// validateIDVEndpointCredentialBinding prevents a provider config update from
// redirecting an IDV integration to a different host while reusing the stored
// Basic/API credentials. The rule is intentionally limited to actual host
// changes: path/query edits on the same origin and unrelated scene-id updates
// do not force rotation. A deployment-level exact-host allowlist supports
// controlled regional endpoints; otherwise fresh native credentials are
// required in the SAME config-update transaction.
func validateIDVEndpointCredentialBinding(
	provider *Provider,
	currentConfig, submittedConfig map[string]any,
	network ProviderNetworkPolicy,
	clientSecret, password *string,
) (*RotateProviderSecretCommand, error) {
	if !isIDVProvider(provider) {
		return nil, nil
	}
	oldEndpoint := effectiveIDVEndpoint(provider.row, currentConfig)
	newEndpoint := effectiveIDVEndpoint(provider.row, submittedConfig)
	return validateIDVHostChange(provider, oldEndpoint, newEndpoint, network, clientSecret, password)
}

func isIDVProvider(provider *Provider) bool {
	return provider != nil && provider.row != nil &&
		provider.Registration.Family == domain.FamilyIdentity &&
		strings.EqualFold(string(provider.row.Category), string(domain.CategoryIDVerification))
}

func validateIDVHostChange(
	provider *Provider,
	oldEndpoint, newEndpoint string,
	network ProviderNetworkPolicy,
	clientSecret, password *string,
) (*RotateProviderSecretCommand, error) {
	if !isIDVProvider(provider) || sameEndpointHost(oldEndpoint, newEndpoint) {
		return nil, nil
	}
	if network.hostAllowedForIDVCredentialReuse(newEndpoint) {
		return nil, nil
	}

	kind := strings.ToLower(strings.TrimSpace(string(provider.row.Kind)))
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(string(provider.row.ProviderType)))
	}
	secretType := secretTypeClientSecret
	if kind == idvKindAliyunIDV || kind == idvKindTencentIDV {
		secretType = secretTypePassword
	}
	var supplied *string
	if secretType == secretTypePassword {
		supplied = password
	} else {
		supplied = clientSecret
	}
	if supplied == nil || strings.TrimSpace(*supplied) == "" || isMaskedSecret(*supplied) {
		return nil, apperrors.NewWithMeta(
			apperrors.CodeUnprocessableEntity,
			"changing the IDV endpoint host requires re-entering the provider client secret; add it to the request or configure IDV_ALLOWED_ENDPOINT_HOSTS",
			map[string]any{"field": "clientSecret", "reason": "idv_endpoint_host_changed"},
		)
	}
	return &RotateProviderSecretCommand{SecretType: secretType, Plaintext: strings.TrimSpace(*supplied)}, nil
}

func effectiveIDVEndpoint(provider *domain.Provider, config map[string]any) string {
	if override := configString(config, "idvEndpoint"); override != "" {
		return override
	}
	if provider == nil {
		return ""
	}
	return strings.TrimSpace(provider.ProviderURL)
}

func endpointHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Host)
}

func sameEndpointHost(oldRaw, newRaw string) bool {
	oldTrimmed, newTrimmed := strings.TrimSpace(oldRaw), strings.TrimSpace(newRaw)
	if oldTrimmed == newTrimmed {
		// Includes the both-empty case: unrelated scene/config updates must
		// not be treated as an endpoint redirect.
		return true
	}
	if oldTrimmed == "" || newTrimmed == "" {
		return false
	}
	oldHost, newHost := endpointHost(oldRaw), endpointHost(newRaw)
	return oldHost != "" && newHost != "" && oldHost == newHost
}

func (p ProviderNetworkPolicy) hostAllowedForIDVCredentialReuse(raw string) bool {
	host := endpointHost(raw)
	if host == "" {
		return false
	}
	for _, allowed := range p.IDVAllowedEndpointHosts {
		if strings.ToLower(strings.TrimSpace(allowed)) == host {
			return true
		}
	}
	return false
}

func isMaskedSecret(value string) bool {
	return strings.TrimSpace(value) == maskedSecretSentinel || strings.Contains(value, "***")
}
