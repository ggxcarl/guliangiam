package messaging

import (
	"context"
	"encoding/json"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	ssrf "github.com/guliangiam/guliangiam/internal/platform/ssrf"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func NewCustomHttpSmsSender(apiURL, httpMethod string, headers map[string]string, bodyTemplate string) *CustomHttpSmsSender {
	return &CustomHttpSmsSender{
		APIURL:       apiURL,
		HTTPMethod:   httpMethod,
		Headers:      headers,
		BodyTemplate: bodyTemplate,
		client:       ssrf.SafeHTTPClient(10 * time.Second),
	}
}

// WithHTTPClient replaces the outbound transport for controlled integrations.
// The caller must preserve SSRF and cross-origin redirect policy; provider or
// request configuration cannot set this client. Nil keeps the safe default.
func (s *CustomHttpSmsSender) WithHTTPClient(client *http.Client) *CustomHttpSmsSender {
	if client != nil {
		s.client = client
	}
	return s
}

// Send sends an SMS via a custom HTTP endpoint.
func (s *CustomHttpSmsSender) Send(ctx context.Context, phone, code string) error {
	method := strings.ToUpper(strings.TrimSpace(s.HTTPMethod))
	if method == "" {
		method = http.MethodPost
	}
	if method != http.MethodPost && method != http.MethodPut {
		return apperrors.NewInvalidArgumentf("custom http sms: unsupported method %q (only POST and PUT are supported)", method)
	}

	body, contentType, err := s.requestBody(phone, code)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, method, s.APIURL, strings.NewReader(string(body)))
	if err != nil {
		return apperrors.WrapInternalf(err, "custom http sms: create request")
	}
	req.Header.Set("Content-Type", contentType)

	for k, v := range s.Headers {
		if strings.EqualFold(k, "Content-Type") {
			headerMediaType, headerParams, parseErr := mime.ParseMediaType(v)
			if parseErr != nil {
				return apperrors.WrapInvalidArgumentf(parseErr, "custom http sms: invalid Content-Type header")
			}
			bodyMediaType, bodyParams, _ := mime.ParseMediaType(contentType)
			normalizeCharset(headerParams)
			normalizeCharset(bodyParams)
			if !strings.EqualFold(headerMediaType, bodyMediaType) || !maps.Equal(headerParams, bodyParams) {
				return apperrors.NewInvalidArgument("custom http sms: Content-Type header conflicts with body encoding")
			}
		}
		req.Header.Set(k, v)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return apperrors.WrapInternalf(err, "custom http sms: request")
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return apperrors.NewInternalf("custom http sms: API error (status %d)", resp.StatusCode)
	}
	return nil
}

func (s *CustomHttpSmsSender) requestBody(phone, code string) ([]byte, string, error) {
	contentType := strings.TrimSpace(s.ContentType)
	if contentType == "" {
		contentType = "application/json"
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, "", apperrors.WrapInvalidArgumentf(err, "custom http sms: invalid content type")
	}

	switch strings.ToLower(mediaType) {
	case "application/json":
		if charset, present := params["charset"]; present && !strings.EqualFold(charset, "utf-8") {
			return nil, "", apperrors.NewInvalidArgument("custom http sms: JSON content type must use UTF-8")
		}
		if s.BodyTemplate == "" {
			body, err := jsonMarshal(map[string]any{"phone": phone, fieldCode: code})
			if err != nil {
				return nil, "", apperrors.WrapInternalf(err, "custom http sms: marshal")
			}
			return body, contentType, nil
		}
		if err := validateJSONTemplatePlaceholders(s.BodyTemplate); err != nil {
			return nil, "", err
		}
		body, err := renderCustomSMSTemplate(s.BodyTemplate, phone, code, jsonTemplateValue)
		if err != nil {
			return nil, "", err
		}
		if !json.Valid([]byte(body)) {
			return nil, "", apperrors.NewInvalidArgument("custom http sms: body template must render valid JSON")
		}
		return []byte(body), contentType, nil
	case "application/x-www-form-urlencoded":
		if s.BodyTemplate == "" {
			return []byte(url.Values{"phone": {phone}, fieldCode: {code}}.Encode()), contentType, nil
		}
		if err := validatePlainTemplatePlaceholders(s.BodyTemplate); err != nil {
			return nil, "", err
		}
		body, err := renderCustomSMSTemplate(s.BodyTemplate, phone, code, url.QueryEscape)
		if err != nil {
			return nil, "", err
		}
		return []byte(body), contentType, nil
	default:
		return nil, "", apperrors.NewInvalidArgumentf("custom http sms: unsupported content type %q", mediaType)
	}
}

func validateJSONTemplatePlaceholders(template string) error {
	inString := false
	escaped := false
	for i := 0; i < len(template); i++ {
		char := template[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case char == '\\':
				escaped = true
			case char == '"':
				inString = false
			case char == '}' && i+1 < len(template) && template[i+1] == '}':
				return apperrors.NewInvalidArgument("custom http sms: unmatched JSON body template placeholder closing delimiter")
			case char == '{' && i+1 < len(template) && template[i+1] == '{':
				end := strings.Index(template[i+2:], "}}")
				if end < 0 {
					return apperrors.NewInvalidArgument("custom http sms: malformed body template placeholder")
				}
				i += end + 3
			}
			continue
		}
		switch char {
		case '"':
			inString = true
		case '{':
			if i+1 < len(template) && template[i+1] == '{' {
				return apperrors.NewInvalidArgument("custom http sms: JSON body template placeholders must be inside quoted strings")
			}
		}
	}
	return nil
}

func normalizeCharset(params map[string]string) {
	if charset, ok := params["charset"]; ok {
		params["charset"] = strings.ToLower(charset)
	}
}

func validatePlainTemplatePlaceholders(template string) error {
	for offset := 0; offset < len(template); {
		start := strings.Index(template[offset:], "{{")
		closing := strings.Index(template[offset:], "}}")
		if closing >= 0 && (start < 0 || closing < start) {
			return apperrors.NewInvalidArgument("custom http sms: unmatched body template placeholder closing delimiter")
		}
		if start < 0 {
			break
		}
		start += offset
		end := strings.Index(template[start+2:], "}}")
		if end < 0 {
			return apperrors.NewInvalidArgument("custom http sms: malformed body template placeholder")
		}
		end += start + 2
		placeholder := template[start+2 : end]
		if placeholder != "phone" && placeholder != fieldCode {
			return apperrors.NewInvalidArgumentf("custom http sms: unsupported body template placeholder {{%s}}", placeholder)
		}
		offset = end + 2
	}
	return nil
}

func renderCustomSMSTemplate(template, phone, code string, escape func(string) string) (string, error) {
	remaining := template
	for {
		start := strings.Index(remaining, "{{")
		if start < 0 {
			break
		}
		remaining = remaining[start+2:]
		end := strings.Index(remaining, "}}")
		if end < 0 {
			return "", apperrors.NewInvalidArgument("custom http sms: malformed body template placeholder")
		}
		placeholder := remaining[:end]
		if placeholder != "phone" && placeholder != fieldCode {
			return "", apperrors.NewInvalidArgumentf("custom http sms: unsupported body template placeholder {{%s}}", placeholder)
		}
		remaining = remaining[end+2:]
	}
	return strings.NewReplacer("{{phone}}", escape(phone), "{{"+fieldCode+"}}", escape(code)).Replace(template), nil
}

func jsonTemplateValue(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded[1 : len(encoded)-1])
}

// Ensure CustomHttpSmsSender implements SmsSender.
var _ SmsSender = (*CustomHttpSmsSender)(nil)
