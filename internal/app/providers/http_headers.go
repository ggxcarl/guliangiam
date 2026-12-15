package providers

import (
	"encoding/json"
	"reflect"
	"strings"

	platformhttp "github.com/guliangiam/guliangiam/internal/platform/http"
)

const providerHTTPHeaderMask = "******"

// providerCustomHeaderMask replaces an unparseable legacy customHeader value
// as a whole. Valid JSON objects are masked per header instead.
const providerCustomHeaderMask = "******"

// sensitiveProviderHTTPHeader delegates to the shared outbound/header policy.
// The same classification is used by IdP redirect handling so masked secrets
// cannot be replayed to a different origin after a redirect.
func sensitiveProviderHTTPHeader(name string) bool {
	return platformhttp.IsSensitiveOutboundHeader(name)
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

func lookupProviderHTTPHeader(stored map[string]string, name string) (string, bool) {
	if old, ok := stored[name]; ok {
		return old, true
	}
	// Header-name casing may differ between read and PATCH.
	for oldName, oldValue := range stored {
		if strings.EqualFold(strings.TrimSpace(oldName), strings.TrimSpace(name)) {
			return oldValue, true
		}
	}
	return "", false
}

func providerHeaderSubmissionKeepsSecret(name string, value any) bool {
	if !sensitiveProviderHTTPHeader(name) {
		return false
	}
	if value == nil {
		return true
	}
	text, ok := value.(string)
	if !ok {
		return false
	}
	trimmed := strings.TrimSpace(text)
	return trimmed == "" || trimmed == providerHTTPHeaderMask
}

// mergeProviderHTTPHeaderSecrets restores an old value when the client echoes
// the read-side mask or submits an empty value for a sensitive header. A new
// non-empty, non-mask value rotates it; omitting a key removes it under the
// existing whole-map PATCH semantics, and an empty non-nil map clears all.
func mergeProviderHTTPHeaderSecrets(submitted, stored map[string]string) map[string]string {
	if submitted == nil {
		return nil
	}
	merged := make(map[string]string, len(submitted))
	for name, value := range submitted {
		if providerHeaderSubmissionKeepsSecret(name, value) {
			if old, ok := lookupProviderHTTPHeader(stored, name); ok {
				merged[name] = old
				continue
			}
		}
		merged[name] = value
	}
	return merged
}

func decodeProviderCustomHeaders(raw string) (map[string]string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed[0] != '{' {
		return nil, false
	}
	headers := map[string]string{}
	if err := json.Unmarshal([]byte(trimmed), &headers); err != nil || headers == nil {
		return nil, false
	}
	return headers, true
}

// maskProviderCustomHeaders protects the legacy customHeader JSON string used
// by custom HTTP email/SMS providers. Historical {name,value} arrays are also
// supported. Anything whose structure cannot be classified is masked wholly
// so an unknown encoding cannot leak credentials.
func maskProviderCustomHeaders(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	switch trimmed[0] {
	case '{':
		headers, ok := decodeProviderCustomHeaders(trimmed)
		if !ok {
			return providerCustomHeaderMask
		}
		if len(headers) == 0 {
			return raw
		}
		masked := maskedProviderHTTPHeaders(headers)
		if reflect.DeepEqual(headers, masked) {
			return raw
		}
		encoded, err := json.Marshal(masked)
		if err != nil {
			return providerCustomHeaderMask
		}
		return string(encoded)
	case '[':
		var items []any
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return providerCustomHeaderMask
		}
		masked, ok := maskProviderHeaderArrayItems(items)
		if !ok {
			return providerCustomHeaderMask
		}
		if reflect.DeepEqual(items, masked) {
			return raw
		}
		encoded, err := json.Marshal(masked)
		if err != nil {
			return providerCustomHeaderMask
		}
		return string(encoded)
	default:
		return providerCustomHeaderMask
	}
}

func normalizeProviderHeaderEntryKey(key string) string {
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(key)))
}

func providerHeaderEntryName(entry map[string]any) (key, name string, ok bool) {
	for _, candidate := range []string{"name", "key", "headername", "header"} {
		for entryKey, raw := range entry {
			if normalizeProviderHeaderEntryKey(entryKey) != candidate {
				continue
			}
			text, isString := raw.(string)
			if !isString {
				return "", "", false
			}
			return entryKey, text, true
		}
	}
	return "", "", false
}

func providerHeaderEntryValueKey(entry map[string]any) (string, bool) {
	for _, candidate := range []string{"value", "val", "headervalue"} {
		for key := range entry {
			if normalizeProviderHeaderEntryKey(key) == candidate {
				return key, true
			}
		}
	}
	return "", false
}

func maskProviderHeaderArrayItems(items []any) ([]any, bool) {
	masked := make([]any, len(items))
	for i, raw := range items {
		entry, ok := raw.(map[string]any)
		if !ok {
			return nil, false
		}
		nameKey, name, ok := providerHeaderEntryName(entry)
		if !ok {
			return nil, false
		}
		clone := make(map[string]any, len(entry))
		for key, value := range entry {
			clone[key] = value
		}
		if valueKey, exists := providerHeaderEntryValueKey(entry); exists {
			switch value := entry[valueKey].(type) {
			case string:
				if value != "" && sensitiveProviderHTTPHeader(name) {
					clone[valueKey] = providerHTTPHeaderMask
				}
			case nil:
				// No value to expose or preserve.
			default:
				return nil, false
			}
		}
		for key, value := range clone {
			if key == nameKey {
				continue
			}
			if _, isValue := providerHeaderEntryValueKey(map[string]any{key: nil}); isValue {
				continue
			}
			if sensitiveProviderHTTPHeader(key) {
				clone[key] = maskedConfigValue(value)
			} else {
				clone[key] = sanitizeConfigValue(value)
			}
		}
		masked[i] = clone
	}
	return masked, true
}

func decodeProviderHeaderArray(raw string) ([]any, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed[0] != '[' {
		return nil, false
	}
	var items []any
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil || items == nil {
		return nil, false
	}
	return items, true
}

func lookupProviderHeaderValue(stored map[string]any, name string) (any, bool) {
	if old, ok := stored[name]; ok {
		return old, true
	}
	for oldName, oldValue := range stored {
		if strings.EqualFold(strings.TrimSpace(oldName), strings.TrimSpace(name)) {
			return oldValue, true
		}
	}
	return nil, false
}

func decodeProviderHeaderJSON(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	switch trimmed[0] {
	case '{':
		var value map[string]any
		if json.Unmarshal([]byte(trimmed), &value) == nil {
			return value
		}
	case '[':
		var value []any
		if json.Unmarshal([]byte(trimmed), &value) == nil {
			return value
		}
	}
	return nil
}

func storedProviderHeaderValues(stored any) map[string]any {
	values := map[string]any{}
	switch typed := stored.(type) {
	case map[string]string:
		for name, value := range typed {
			values[name] = value
		}
	case map[string]any:
		for name, value := range typed {
			values[name] = value
		}
	case []any:
		for _, raw := range typed {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			_, name, ok := providerHeaderEntryName(entry)
			if !ok {
				continue
			}
			if valueKey, exists := providerHeaderEntryValueKey(entry); exists {
				values[name] = entry[valueKey]
			}
		}
	}
	return values
}

func mergeProviderHeaderConfigObject(submitted, stored map[string]any) map[string]any {
	merged := make(map[string]any, len(submitted))
	for name, value := range submitted {
		if providerHeaderSubmissionKeepsSecret(name, value) {
			if old, ok := lookupProviderHeaderValue(stored, name); ok {
				merged[name] = old
				continue
			}
		}
		merged[name] = value
	}
	return merged
}

func mergeProviderHeaderArraySecrets(submitted []any, stored map[string]any) ([]any, bool) {
	merged := make([]any, len(submitted))
	for i, raw := range submitted {
		entry, ok := raw.(map[string]any)
		if !ok {
			return nil, false
		}
		_, name, ok := providerHeaderEntryName(entry)
		if !ok {
			return nil, false
		}
		clone := make(map[string]any, len(entry))
		for key, value := range entry {
			clone[key] = value
		}
		if valueKey, exists := providerHeaderEntryValueKey(entry); exists {
			if providerHeaderSubmissionKeepsSecret(name, entry[valueKey]) {
				if old, found := lookupProviderHeaderValue(stored, name); found {
					clone[valueKey] = old
				}
			}
		}
		merged[i] = clone
	}
	return merged, true
}

// mergeProviderCustomHeaderSecrets restores sensitive values echoed as masks
// or submitted blank. A blank whole blob preserves the stored blob; clients
// can clear it explicitly with "{}" (or by omitting individual keys). The
// whole-value mask also preserves an unparseable legacy stored value.
func mergeProviderCustomHeaderSecrets(submitted *string, stored string) *string {
	if submitted == nil {
		return nil
	}
	value := *submitted
	if strings.TrimSpace(value) == "" && strings.TrimSpace(stored) != "" {
		restored := stored
		return &restored
	}
	if value == providerCustomHeaderMask && strings.TrimSpace(stored) != "" {
		restored := stored
		return &restored
	}

	trimmed := strings.TrimSpace(value)
	storedValues := storedProviderHeaderValues(decodeProviderHeaderJSON(stored))
	if strings.HasPrefix(trimmed, "[") {
		if submittedItems, submittedOK := decodeProviderHeaderArray(value); submittedOK {
			if merged, ok := mergeProviderHeaderArraySecrets(submittedItems, storedValues); ok {
				if encoded, err := json.Marshal(merged); err == nil {
					result := string(encoded)
					return &result
				}
			}
		}
		return submitted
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
