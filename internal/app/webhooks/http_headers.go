package webhooks

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
)

const webhookHTTPHeaderMask = "******"

// sensitiveWebhookHTTPHeader is deliberately conservative for read projection
// only. It never changes the values used by the delivery worker.
func sensitiveWebhookHTTPHeader(name string) bool {
	canonical := http.CanonicalHeaderKey(strings.TrimSpace(name))
	switch canonical {
	case "Authorization", "Proxy-Authorization", "Cookie", "Set-Cookie",
		"X-API-Key", "X-Auth", "X-Auth-Token", "X-Access-Token", "X-CSRF-Token",
		"X-Functions-Key", "X-Amz-Security-Token":
		return true
	}
	lower := strings.ToLower(canonical)
	for _, marker := range []string{
		"token", "secret", "password", "passwd", "credential", "private-key",
		"api-key", "apikey", "access-key", "auth-key", "signature", "jwt", "session",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(lower)
	return strings.HasSuffix(compact, "key")
}

func normalizedWebhookHeaderEntryKey(key string) string {
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(key)))
}

func webhookHeaderEntryName(entry map[string]any) (string, bool) {
	for _, candidate := range []string{"name", "key", "headername", "header"} {
		for entryKey, raw := range entry {
			if normalizedWebhookHeaderEntryKey(entryKey) != candidate {
				continue
			}
			name, ok := raw.(string)
			return name, ok
		}
	}
	return "", false
}

func webhookHeaderEntryValueKey(entry map[string]any) (string, bool) {
	for _, candidate := range []string{"value", "val", "headervalue"} {
		for key := range entry {
			if normalizedWebhookHeaderEntryKey(key) == candidate {
				return key, true
			}
		}
	}
	return "", false
}

func webhookHeaderValueEmpty(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case map[string]any:
		return len(typed) == 0
	case []any:
		return len(typed) == 0
	default:
		return false
	}
}

func sanitizeWebhookNestedHeaderValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		masked := make(map[string]any, len(typed))
		for key, item := range typed {
			if sensitiveWebhookHTTPHeader(key) && !webhookHeaderValueEmpty(item) {
				masked[key] = webhookHTTPHeaderMask
				continue
			}
			masked[key] = sanitizeWebhookNestedHeaderValue(item)
		}
		return masked
	case []any:
		masked := make([]any, len(typed))
		for i, item := range typed {
			masked[i] = sanitizeWebhookNestedHeaderValue(item)
		}
		return masked
	default:
		return value
	}
}

func maskWebhookHeaderObject(headers map[string]any) map[string]any {
	masked := make(map[string]any, len(headers))
	for name, value := range headers {
		if sensitiveWebhookHTTPHeader(name) && !webhookHeaderValueEmpty(value) {
			masked[name] = webhookHTTPHeaderMask
			continue
		}
		masked[name] = sanitizeWebhookNestedHeaderValue(value)
	}
	return masked
}

func maskWebhookHeaderArray(items []any) ([]any, bool) {
	masked := make([]any, len(items))
	for i, raw := range items {
		entry, ok := raw.(map[string]any)
		if !ok {
			return nil, false
		}
		name, ok := webhookHeaderEntryName(entry)
		if !ok {
			return nil, false
		}
		clone := make(map[string]any, len(entry))
		for key, value := range entry {
			clone[key] = value
		}
		if valueKey, exists := webhookHeaderEntryValueKey(entry); exists {
			if sensitiveWebhookHTTPHeader(name) && !webhookHeaderValueEmpty(entry[valueKey]) {
				clone[valueKey] = webhookHTTPHeaderMask
			}
		}
		for key, value := range clone {
			if _, isValue := webhookHeaderEntryValueKey(map[string]any{key: nil}); isValue {
				continue
			}
			if sensitiveWebhookHTTPHeader(key) && !webhookHeaderValueEmpty(value) {
				clone[key] = webhookHTTPHeaderMask
			} else {
				clone[key] = sanitizeWebhookNestedHeaderValue(value)
			}
		}
		masked[i] = clone
	}
	return masked, true
}

// maskWebhookHeaderBlob returns the existing JSON object/array with only
// credential-bearing values masked. Empty and non-JSON legacy blobs are safe
// to return unchanged; every other unrecognized encoding is masked wholly.
func maskWebhookHeaderBlob(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	switch trimmed[0] {
	case '{':
		var headers map[string]any
		if err := json.Unmarshal([]byte(trimmed), &headers); err != nil || headers == nil {
			return webhookHTTPHeaderMask
		}
		masked := maskWebhookHeaderObject(headers)
		if reflect.DeepEqual(headers, masked) {
			return raw
		}
		encoded, err := json.Marshal(masked)
		if err != nil {
			return webhookHTTPHeaderMask
		}
		return string(encoded)
	case '[':
		var items []any
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil || items == nil {
			return webhookHTTPHeaderMask
		}
		masked, ok := maskWebhookHeaderArray(items)
		if !ok {
			return webhookHTTPHeaderMask
		}
		if reflect.DeepEqual(items, masked) {
			return raw
		}
		encoded, err := json.Marshal(masked)
		if err != nil {
			return webhookHTTPHeaderMask
		}
		return string(encoded)
	default:
		return webhookHTTPHeaderMask
	}
}

func webhookHeaderSubmissionKeepsSecret(name string, value any) bool {
	if !sensitiveWebhookHTTPHeader(name) {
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
	return trimmed == "" || trimmed == webhookHTTPHeaderMask
}

// storedWebhookHeaderValues indexes both current objects and legacy
// {name,value} arrays so the UI can normalize an array into an object and
// still preserve an echoed mask on PATCH.
func storedWebhookHeaderValues(raw string) map[string]any {
	values := map[string]any{}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return values
	}
	switch trimmed[0] {
	case '{':
		var headers map[string]any
		if json.Unmarshal([]byte(trimmed), &headers) == nil {
			for name, value := range headers {
				values[name] = value
			}
		}
	case '[':
		var items []any
		if json.Unmarshal([]byte(trimmed), &items) != nil {
			return values
		}
		for _, rawItem := range items {
			entry, ok := rawItem.(map[string]any)
			if !ok {
				continue
			}
			name, ok := webhookHeaderEntryName(entry)
			if !ok {
				continue
			}
			if valueKey, exists := webhookHeaderEntryValueKey(entry); exists {
				values[name] = entry[valueKey]
			}
		}
	}
	return values
}

func lookupStoredWebhookHeader(stored map[string]any, name string) (any, bool) {
	if value, ok := stored[name]; ok {
		return value, true
	}
	for oldName, value := range stored {
		if strings.EqualFold(strings.TrimSpace(oldName), strings.TrimSpace(name)) {
			return value, true
		}
	}
	return nil, false
}

func mergeWebhookHeaderObject(submitted map[string]any, stored map[string]any) map[string]any {
	merged := make(map[string]any, len(submitted))
	for name, value := range submitted {
		if webhookHeaderSubmissionKeepsSecret(name, value) {
			if old, ok := lookupStoredWebhookHeader(stored, name); ok {
				merged[name] = old
				continue
			}
		}
		merged[name] = value
	}
	return merged
}

func mergeWebhookHeaderArray(submitted []any, stored map[string]any) []any {
	merged := make([]any, len(submitted))
	for i, rawItem := range submitted {
		entry, ok := rawItem.(map[string]any)
		if !ok {
			merged[i] = rawItem
			continue
		}
		name, hasName := webhookHeaderEntryName(entry)
		clone := make(map[string]any, len(entry))
		for key, value := range entry {
			clone[key] = value
		}
		if hasName {
			if valueKey, exists := webhookHeaderEntryValueKey(entry); exists {
				if webhookHeaderSubmissionKeepsSecret(name, entry[valueKey]) {
					if old, ok := lookupStoredWebhookHeader(stored, name); ok {
						clone[valueKey] = old
					}
				}
			}
		}
		merged[i] = clone
	}
	return merged
}

func isWebhookHeaderJSONArray(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed[0] != '[' {
		return false
	}
	var items []any
	return json.Unmarshal([]byte(trimmed), &items) == nil && items != nil
}

func equivalentWebhookHeaderBlob(left, right string) bool {
	if left == right {
		return true
	}
	var leftValue, rightValue any
	if json.Unmarshal([]byte(left), &leftValue) != nil || json.Unmarshal([]byte(right), &rightValue) != nil {
		return false
	}
	return reflect.DeepEqual(leftValue, rightValue)
}

// mergeWebhookHeaderSecrets preserves stored credentials when a PATCH echoes
// the read mask, sends an empty sensitive value, or sends a blank whole blob.
// Explicit "{}"/"[]" or omission of individual keys clears/removes headers;
// any other new value rotates the credential.
func mergeWebhookHeaderSecrets(submitted *string, stored string) *string {
	if submitted == nil {
		return nil
	}
	value := *submitted
	trimmed := strings.TrimSpace(value)
	storedTrimmed := strings.TrimSpace(stored)
	if trimmed == "" && storedTrimmed != "" {
		restored := stored
		return &restored
	}
	if value == webhookHTTPHeaderMask && storedTrimmed != "" {
		restored := stored
		return &restored
	}

	storedValues := storedWebhookHeaderValues(stored)
	if strings.HasPrefix(trimmed, "{") {
		var headers map[string]any
		if json.Unmarshal([]byte(trimmed), &headers) == nil && headers != nil {
			encoded, err := json.Marshal(mergeWebhookHeaderObject(headers, storedValues))
			if err == nil {
				result := string(encoded)
				return &result
			}
		}
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []any
		if json.Unmarshal([]byte(trimmed), &items) == nil && items != nil {
			encoded, err := json.Marshal(mergeWebhookHeaderArray(items, storedValues))
			if err == nil {
				result := string(encoded)
				return &result
			}
		}
	}
	return submitted
}
