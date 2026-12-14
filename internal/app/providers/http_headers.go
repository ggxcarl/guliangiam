package providers

import (
	"encoding/json"
	"net/http"
	"strings"
)

const providerHTTPHeaderMask = "******"

// providerCustomHeaderMask replaces an unparseable legacy customHeader value
// as a whole. Valid JSON objects are masked per header instead.
const providerCustomHeaderMask = "******"

// sensitiveProviderHTTPHeader marks headers that commonly carry bearer
// credentials, API keys, cookies or signing material. Matching is intentionally
// conservative for display only: it does not alter outbound request behavior.
func sensitiveProviderHTTPHeader(name string) bool {
	canonical := http.CanonicalHeaderKey(strings.TrimSpace(name))
	switch canonical {
	case "Authorization", "Proxy-Authorization", "Cookie", "Set-Cookie",
		"X-API-Key", "X-Auth", "X-Auth-Token", "X-Access-Token", "X-CSRF-Token",
		"X-Functions-Key", "X-Amz-Security-Token":
		return true
	}
	lower := strings.ToLower(canonical)
	for _, marker := range []string{
		"token", "secret", "password", "credential", "private-key",
		"api-key", "apikey", "access-key", "auth-key", "signature", "jwt", "session",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func maskedProviderHTTPHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	masked := make(map[string]string, len(headers))
	for name, value := range headers {
		if value == "" {
			masked[name] = value
			continue
		}
		if sensitiveProviderHTTPHeader(name) {
			masked[name] = providerHTTPHeaderMask
			continue
		}
		masked[name] = value
	}
	return masked
}

// mergeProviderHTTPHeaderSecrets restores an old value only when the client
// echoes the read-side mask for the same sensitive header. A new non-mask value
// rotates it; omitting a key removes it under the existing whole-map PATCH
// semantics, and an empty non-nil map clears all headers.
func mergeProviderHTTPHeaderSecrets(submitted, stored map[string]string) map[string]string {
	if submitted == nil {
		return nil
	}
	merged := make(map[string]string, len(submitted))
	for name, value := range submitted {
		if value == providerHTTPHeaderMask && sensitiveProviderHTTPHeader(name) {
			if old, ok := stored[name]; ok {
				merged[name] = old
				continue
			}
			// Header-name casing may differ between read and PATCH. Resolve the
			// old key case-insensitively before treating the mask as a literal.
			for oldName, oldValue := range stored {
				if strings.EqualFold(oldName, name) {
					merged[name] = oldValue
					break
				}
			}
			if _, exists := merged[name]; exists {
				continue
			}
		}
		merged[name] = value
	}
	return merged
}

// maskProviderCustomHeaders protects the legacy customHeader JSON string used
// by custom HTTP email/SMS providers. Non-JSON historical values are fully
// masked because their syntax cannot be classified safely.
func maskProviderCustomHeaders(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	headers, ok := decodeProviderCustomHeaders(raw)
	if !ok {
		return providerCustomHeaderMask
	}
	masked := maskedProviderHTTPHeaders(headers)
	if len(masked) == 0 {
		return raw
	}
	encoded, err := json.Marshal(masked)
	if err != nil {
		return providerCustomHeaderMask
	}
	return string(encoded)
}

func decodeProviderCustomHeaders(raw string) (map[string]string, bool) {
	headers := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &headers); err != nil {
		return nil, false
	}
	return headers, true
}

// mergeProviderCustomHeaderSecrets restores sensitive values echoed as masks.
// A malformed/legacy stored value can only be preserved when the client echoes
// the whole-value mask unchanged.
func mergeProviderCustomHeaderSecrets(submitted *string, stored string) *string {
	if submitted == nil {
		return nil
	}
	value := *submitted
	if value == providerCustomHeaderMask && strings.TrimSpace(stored) != "" && maskProviderCustomHeaders(stored) == providerCustomHeaderMask {
		restored := stored
		return &restored
	}
	headers, submittedOK := decodeProviderCustomHeaders(value)
	storedHeaders, storedOK := decodeProviderCustomHeaders(stored)
	if !submittedOK || !storedOK {
		return submitted
	}
	merged := mergeProviderHTTPHeaderSecrets(headers, storedHeaders)
	encoded, err := json.Marshal(merged)
	if err != nil {
		return submitted
	}
	result := string(encoded)
	return &result
}
