package providers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainnotification "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	domainpayment "github.com/guliangiam/guliangiam/internal/domain/payments"
	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformssrf "github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

// probeAllowlist is retained for tests that call probeHTTP directly with the
// legacy package-level behavior. Production strategies use NetworkPolicy and
// fail closed for private targets unless explicitly enabled.
var probeAllowlist = []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}

func (s *UnifiedService) defaultStrategies() map[domain.Family]ProviderStrategy {
	return map[domain.Family]ProviderStrategy{
		domain.FamilyIdentity:     &identityStrategy{client: s.HTTPClient, idvProbe: s.IDVProbe, network: s.NetworkPolicy},
		domain.FamilyAI:           &aiStrategy{client: s.HTTPClient, port: s.effectiveAIPort(), network: s.NetworkPolicy},
		domain.FamilyPayment:      &paymentStrategy{tester: s.PaymentTester, cipher: s.cipher, now: s.Clock.Now},
		domain.FamilyNotification: &notificationStrategy{client: s.HTTPClient, tester: s.NotificationTester, network: s.NetworkPolicy},
	}
}

type identityStrategy struct {
	client   *http.Client
	idvProbe IDVConnectionProbe
	network  ProviderNetworkPolicy
}

func (s *identityStrategy) Family() domain.Family { return domain.FamilyIdentity }
func (s *identityStrategy) Validate(provider *Provider) error {
	if err := provider.Registration.Validate(); err != nil {
		return err
	}
	if detail, ok := provider.Detail.(*domain.Provider); ok {
		if err := detail.ValidateEmailRegex(); err != nil {
			return err
		}
	}
	kind := provider.Registration.Kind
	return validateIdentityKind(kind)
}
func (s *identityStrategy) TestConnection(ctx context.Context, provider *Provider) (*TestConnectionResult, error) {
	detail := provider.Detail.(*domain.Provider)
	mode := identityConnectionProbeMode(detail)
	switch mode {
	case connectionProbeSMTP:
		s.network.auditPrivateProbe(ctx, detail.ID, detail.OrganizationID, string(provider.Registration.Family), detail.Host)
		return testEmailConnectionWithPolicy(ctx, detail, s.network)
	case connectionProbeAlibabaSMS:
		if problem := validateSMSProviderConfig(detail); problem != "" {
			return &TestConnectionResult{
				Connected: false,
				Error:     problem + " (structural validation only, connectivity NOT verified)",
			}, nil
		}
		return probeAlibabaSMS(ctx, s.client, alibabaSMSEndpoint, detail)
	case connectionProbeHTTP:
		s.network.auditPrivateProbe(ctx, detail.ID, detail.OrganizationID, string(provider.Registration.Family), detail.ProviderURL)
		return probeHTTPWithPolicy(ctx, s.client, s.network, detail.ProviderURL, 5*time.Second)
	case connectionProbeIDV:
		if s.idvProbe == nil {
			return &TestConnectionResult{
				Connected: false,
				Error:     "identity-verification probe is not wired; connectivity NOT verified",
			}, nil
		}
		if err := s.idvProbe(ctx, detail, provider.config); err != nil {
			return &TestConnectionResult{Connected: false, Error: err.Error()}, nil
		}
		return &TestConnectionResult{Connected: true}, nil
	default:
		// No real probe exists for this family/category. Structural checks may
		// still run, but the result is always connected=false and explicitly
		// states that connectivity was not verified.
		if strings.EqualFold(string(detail.Category), "sms") {
			if problem := validateSMSProviderConfig(detail); problem != "" {
				return &TestConnectionResult{
					Connected: false,
					Error:     problem + " (structural validation only, connectivity NOT verified)",
				}, nil
			}
			return &TestConnectionResult{
				Connected: false,
				Error: fmt.Sprintf(
					"structural validation passed; connectivity NOT verified (no real connection probe is implemented for SMS provider type %q)",
					detail.ProviderType,
				),
			}, nil
		}
		if strings.EqualFold(string(detail.Category), "email") {
			if problem := validateEmailProviderConfig(detail); problem != "" {
				return &TestConnectionResult{
					Connected: false,
					Error:     problem + " (structural validation only, connectivity NOT verified)",
				}, nil
			}
			return &TestConnectionResult{
				Connected: false,
				Error: fmt.Sprintf(
					"structural validation passed; connectivity NOT verified (no real connection probe is implemented for email provider type %q)",
					detail.ProviderType,
				),
			}, nil
		}
		return &TestConnectionResult{
			Connected: false,
			Error: fmt.Sprintf(
				"structural validation only; connectivity NOT verified (no real connection probe is implemented for category %q)",
				detail.Category,
			),
		}, nil
	}
}
func (s *identityStrategy) Sanitize(_ *Provider) map[string]any { return nil }
func (s *identityStrategy) BeforeActivate(_ context.Context, _ appuow.UnitOfWork, provider *Provider) error {
	detail := provider.Detail.(*domain.Provider)
	// 启用是全量生效点：PATCH 只校验变更字段，存量里带 userinfo/fragment 的
	// providerUrl/callbackUrl 不会在编辑时被拦下，却会直接进入登录跳转。这里按
	// 写侧同一规则整体复核，拒绝发生在状态/审计/outbox 写入之前。
	if err := validateOptionalURL(detail.ProviderURL, "providerUrl"); err != nil {
		return err
	}
	if err := validateOptionalCallbackURL(detail.CallbackUrl); err != nil {
		return err
	}
	// Third-party OAuth catalogs carry their endpoints in the adapter, so
	// requiring authUrl/tokenUrl would force admins to duplicate them.
	if isThirdPartyOAuthType(string(detail.ProviderType)) {
		if strings.TrimSpace(detail.ClientID) == "" {
			return apperrors.NewInvalidArgument("clientId is required for OAuth/OIDC providers")
		}
		return nil
	}
	// The canonical kind resolved by the control plane is the single source for
	// the category closure in domain.Provider.Validate; no app-layer bypass.
	detail.Kind = provider.Registration.Kind
	return detail.Validate()
}

// validateDelegatedIdentityCreate is the create-side kind gate. It runs after
// newProvider resolved kind/providerType and before any native write, secret
// status row or audit/outbox embed.
func validateDelegatedIdentityCreate(provider *Provider) error {
	return rejectDelegatedIdentityProvider(provider)
}

// validateDelegatedIdentityPatch is the patch-side kind gate. A historical row
// that already belongs to a dedicated subsystem cannot change kind/providerType
// in either direction, and a row outside the set cannot be moved into it. A
// secret rotation on a delegated row is rejected for the same reason. Renaming
// and other non-kind edits stay allowed so the console can still manage what
// exists; disable/delete have their own call sites.
func validateDelegatedIdentityPatch(provider *Provider, command PatchProviderCommand) error {
	if provider == nil || provider.Registration.Family != domain.FamilyIdentity {
		return nil
	}
	currentProviderType := ""
	if detail, ok := provider.Detail.(*domain.Provider); ok {
		currentProviderType = strings.TrimSpace(string(detail.ProviderType))
	}
	currentKind, currentManagedBy, currentDelegated := delegatedIdentityOf(provider)

	nextKind := provider.Registration.Kind
	kindChanged := false
	if command.Kind != nil {
		nextKind = domain.Kind(strings.ToLower(strings.TrimSpace(*command.Kind)))
		kindChanged = nextKind != provider.Registration.Kind
	}
	providerTypeChanged := false
	if command.ProviderType != nil {
		next := strings.TrimSpace(*command.ProviderType)
		providerTypeChanged = !strings.EqualFold(next, currentProviderType)
	}

	// Moving a delegated row out of its dedicated subsystem is as forbidden as
	// moving a unified row in: both desynchronize the registry from the table
	// the runtime actually reads.
	if currentDelegated && (kindChanged || providerTypeChanged) {
		return newDelegatedKindError(currentKind, currentManagedBy)
	}
	if kindChanged {
		if err := rejectDelegatedKind(nextKind); err != nil {
			return err
		}
	}
	if providerTypeChanged {
		next := strings.TrimSpace(*command.ProviderType)
		if err := rejectDelegatedKind(canonicalIdentityKind(next)); err != nil {
			return err
		}
	}
	if patchRotatesSecret(command) && currentDelegated {
		return newDelegatedKindError(currentKind, currentManagedBy)
	}
	return nil
}

// patchRotatesSecret mirrors the secret branches of Patch: clientSecret is
// converted to RotateProviderSecretCommand before the transaction, while
// clientSecret2/password are written directly to the native row.
func patchRotatesSecret(command PatchProviderCommand) bool {
	return command.Secret != nil || command.ClientSecret != nil ||
		command.ClientSecret2 != nil || command.Password != nil || command.AppSecret != nil
}

type aiStrategy struct {
	client  *http.Client
	port    AIProviderPort
	network ProviderNetworkPolicy
}

func (s *aiStrategy) Family() domain.Family { return domain.FamilyAI }
func (s *aiStrategy) Validate(provider *Provider) error {
	if err := provider.Registration.Validate(); err != nil {
		return err
	}
	if s.port == nil {
		return apperrors.NewUnavailable("ai provider port is not configured")
	}
	return s.port.ValidateDetail(provider.Detail)
}
func (s *aiStrategy) TestConnection(ctx context.Context, provider *Provider) (*TestConnectionResult, error) {
	if s.port == nil {
		return nil, apperrors.NewUnavailable("ai provider port is not configured")
	}
	url, timeout, err := s.port.ProbeTarget(provider.Detail)
	if err != nil {
		return nil, err
	}
	s.network.auditPrivateProbe(ctx, provider.Registration.ID, provider.Registration.OrganizationID, string(provider.Registration.Family), url)
	return probeHTTPWithPolicy(ctx, s.client, s.network, url, timeout)
}
func (s *aiStrategy) Sanitize(provider *Provider) map[string]any {
	if s.port == nil {
		return nil
	}
	view, err := s.port.View(provider.Detail)
	if err != nil {
		return nil
	}
	return map[string]any{
		"providerType": view.ProviderType, "baseUrl": view.BaseURL, metaKeyStatus: view.Status,
		"supportedProtocols": view.SupportedProtocols, "preferredProtocol": view.PreferredProtocol,
		"requestTimeoutMs": view.RequestTimeoutMs, "maxRetries": view.MaxRetries,
		"priority": view.Priority, "weight": view.Weight,
		"rpmLimit": view.RPMLimit, "tpmLimit": view.TPMLimit,
		"apiKeySet": view.APIKeySealed != "", "apiKeyMasked": maskedCredential(view.APIKeySealed),
		"apiKeyFingerprint": view.APIKeyFingerprint, metaKeyRevision: view.Revision,
	}
}
func (s *aiStrategy) BeforeActivate(ctx context.Context, _ appuow.UnitOfWork, provider *Provider) error {
	if err := s.Validate(provider); err != nil {
		return err
	}
	url, err := s.port.BaseURL(provider.Detail)
	if err != nil {
		return err
	}
	return platformssrf.ValidateURL(url)
}

type paymentStrategy struct {
	tester PaymentConnectionTester
	cipher func() FieldCipher
	now    func() time.Time
}

func (s *paymentStrategy) Family() domain.Family { return domain.FamilyPayment }
func (s *paymentStrategy) Validate(provider *Provider) error {
	if err := provider.Registration.Validate(); err != nil {
		return err
	}
	detail := provider.Detail.(*domainpayment.PayChannelConfig)
	if err := validatePaymentKind(provider.Registration.Kind); err != nil {
		return err
	}
	if err := validatePaymentEnvironment(detail.Environment, provider.Registration.Variant); err != nil {
		return err
	}
	if detail.ConfigSealed == "" {
		return apperrors.NewInvalidArgument("payment config is required")
	}
	return detail.Validate()
}
func (s *paymentStrategy) TestConnection(ctx context.Context, provider *Provider) (*TestConnectionResult, error) {
	detail := provider.Detail.(*domainpayment.PayChannelConfig)
	if s.tester == nil {
		// Config-only validation is not connectivity: without a real probe the
		// result must stay false instead of reporting a fake "connected".
		return &TestConnectionResult{Connected: false, Error: "real payment connectivity probe is not configured"}, nil
	}
	if strings.TrimSpace(detail.ConfigSealed) == "" {
		return &TestConnectionResult{Connected: false, Error: "payment config verification failed: config is not set"}, nil
	}
	plaintext, err := paymentConfigFromSealed(s.cipher(), provider)
	if err != nil {
		slog.DebugContext(ctx, "payment provider config decrypt failed", "provider_id", provider.Registration.ID, "error", err)
		return &TestConnectionResult{Connected: false, Error: "payment config verification failed: sealed config cannot be decrypted"}, nil
	}
	if err := s.tester(ctx, detail, plaintext); err != nil {
		// The API surface only exposes a coarse failure reason, so keep the
		// upstream detail in debug logs for troubleshooting.
		slog.DebugContext(ctx, "payment provider connection test failed", "provider_id", provider.Registration.ID, "error", err)
		if retryable, ok := apperrors.IsRetryable(err); ok && retryable {
			// Rate-limited / temporarily unavailable upstream: surface the
			// classified platform error so route.WriteError can answer
			// 429/503 with error.meta.retryable and the upstream Retry-After.
			// Non-retryable outcomes keep the connected=false envelope.
			return nil, err
		}
		return &TestConnectionResult{Connected: false, Error: paymentProbeFailureReason(err)}, nil
	}
	return &TestConnectionResult{Connected: true}, nil
}

// paymentProbeFailureReason maps the tester's platform error code to the coarse
// reason returned by the API. Config errors and unsupported channels must stay
// distinguishable from a probe that actually ran and failed.
func paymentProbeFailureReason(err error) string {
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		switch appErr.Code {
		case apperrors.CodeInvalidArgument:
			return "payment config verification failed"
		case apperrors.CodeUnimplemented:
			return "real payment connectivity probe is not supported for this channel"
		}
	}
	return "payment connectivity probe failed"
}
func (s *paymentStrategy) Sanitize(provider *Provider) map[string]any {
	p := provider.Detail.(*domainpayment.PayChannelConfig)
	return map[string]any{
		"channel": p.Channel, "environment": p.Environment, metaKeyStatus: p.Status,
		"configSet": p.ConfigSet, "configMasked": maskedCredential(p.ConfigSealed),
		"configFingerprint": p.ConfigFingerprint, "versionNo": p.VersionNo,
		"testPassedAt": p.TestPassedAt, "activatedAt": p.ActivatedAt, "disabledAt": p.DisabledAt,
		metaKeyRevision: p.Revision,
	}
}
func (s *paymentStrategy) BeforeActivate(ctx context.Context, tx appuow.UnitOfWork, provider *Provider) error {
	if err := s.Validate(provider); err != nil {
		return err
	}
	detail := provider.Detail.(*domainpayment.PayChannelConfig)
	if err := validateActivationReadiness(detail.TestPassedAt); err != nil {
		return err
	}
	repo, err := paymentChannelConfigs(tx)
	if err != nil {
		return err
	}
	items, err := repo.List(ctx, detail.OrganizationID)
	if err != nil {
		return err
	}
	now := s.now()
	for _, other := range items {
		if other.ID == detail.ID || other.Channel != detail.Channel || other.Environment != detail.Environment || other.Status != domainpayment.ChannelConfigStatusActive {
			continue
		}
		other.Status = domainpayment.ChannelConfigStatusDisabled
		other.DisabledAt = &now
		other.UpdatedAt = now
		other.Revision++
		if err := repo.Update(ctx, other); err != nil {
			return err
		}
	}
	return nil
}

type notificationStrategy struct {
	client  *http.Client
	tester  NotificationConnectionTester
	network ProviderNetworkPolicy
}

func (s *notificationStrategy) Family() domain.Family { return domain.FamilyNotification }
func (s *notificationStrategy) Validate(provider *Provider) error {
	if err := provider.Registration.Validate(); err != nil {
		return err
	}
	if err := validateNotificationKind(provider.Registration.Kind); err != nil {
		return err
	}
	detail := provider.Detail.(*domainnotification.NotificationProvider)
	if detail.Name == "" || detail.OrganizationID == "" {
		return apperrors.NewInvalidArgument("notification provider name and organizationId are required")
	}
	if detail.WebhookURL != "" {
		return validateOptionalURL(detail.WebhookURL, "webhookUrl")
	}
	return nil
}
func (s *notificationStrategy) TestConnection(ctx context.Context, provider *Provider) (*TestConnectionResult, error) {
	detail := provider.Detail.(*domainnotification.NotificationProvider)
	if s.tester != nil {
		if err := s.tester(ctx, detail); err != nil {
			// The API surface only exposes a coarse failure reason, so keep the
			// upstream detail in debug logs for troubleshooting.
			slog.DebugContext(ctx, "notification provider connection test failed", "provider_id", provider.Registration.ID, "error", err)
			return &TestConnectionResult{Connected: false, Error: "notification connection test failed"}, nil
		}
		return &TestConnectionResult{Connected: true}, nil
	}
	if detail.WebhookURL == "" {
		return &TestConnectionResult{Connected: false, Error: "notification connection test requires a webhookUrl or configured tester"}, nil
	}
	s.network.auditPrivateProbe(ctx, detail.ID, detail.OrganizationID, string(provider.Registration.Family), detail.WebhookURL)
	return probeHTTPWithPolicy(ctx, s.client, s.network, detail.WebhookURL, 5*time.Second)
}
func (s *notificationStrategy) Sanitize(provider *Provider) map[string]any {
	p := provider.Detail.(*domainnotification.NotificationProvider)
	return map[string]any{
		"providerType": p.ProviderType, "webhookUrl": p.WebhookURL, "isEnabled": p.IsEnabled,
		"accessTokenSet": p.AccessToken != "", "accessTokenMasked": maskedCredential(p.AccessToken),
		metaKeyConfig: sanitizeConfig(p.Config), metaKeyRevision: p.Revision,
	}
}
func (s *notificationStrategy) BeforeActivate(_ context.Context, _ appuow.UnitOfWork, provider *Provider) error {
	return s.Validate(provider)
}

const maskedSecretSentinel = "******"

func maskedCredential(value string) string {
	if value == "" {
		return ""
	}
	return maskedSecretSentinel
}

func sanitizeConfig(config map[string]any) map[string]any {
	if config == nil {
		return map[string]any{}
	}
	result := make(map[string]any, len(config))
	for key, value := range config {
		if isProviderHeaderConfigKey(key) {
			result[key] = sanitizeProviderHeaderConfigValue(value)
			continue
		}
		if isSensitiveConfigKey(key) {
			result[key] = maskedConfigValue(value)
			continue
		}
		result[key] = sanitizeConfigValue(value)
	}
	return result
}

func isProviderHeaderConfigKey(key string) bool {
	normalized := strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(key)))
	switch normalized {
	case "headers", "httpheaders", "customheader", "customheaders":
		return true
	default:
		return false
	}
}

func sanitizeProviderHeaderConfigValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case map[string]any:
		result := make(map[string]any, len(typed))
		for name, item := range typed {
			if text, ok := item.(string); ok {
				if text == "" {
					result[name] = text
				} else if sensitiveProviderHTTPHeader(name) {
					result[name] = providerHTTPHeaderMask
				} else {
					result[name] = text
				}
				continue
			}
			if sensitiveProviderHTTPHeader(name) {
				result[name] = maskedConfigValue(item)
			} else {
				result[name] = sanitizeConfigValue(item)
			}
		}
		return result
	case map[string]string:
		return maskedProviderHTTPHeaders(typed)
	case []any:
		masked, ok := maskProviderHeaderArrayItems(typed)
		if !ok {
			return providerCustomHeaderMask
		}
		return masked
	case string:
		return maskProviderCustomHeaders(typed)
	default:
		// Scalar header blobs have no trustworthy name/value classification.
		return maskedConfigValue(value)
	}
}

func sanitizeConfigValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return sanitizeConfig(typed)
	case []any:
		items := make([]any, len(typed))
		for i, item := range typed {
			items[i] = sanitizeConfigValue(item)
		}
		return items
	default:
		return value
	}
}

func isSensitiveConfigKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "").Replace(key))
	// Metadata and protocol settings often contain a credential noun without
	// being a secret themselves (tokenUrl, secretId, passwordPolicy,
	// accessTokenMasked). Classify by the head/suffix before substring rules.
	for _, suffix := range []string{
		"set", "masked", "id", "ids", "url", "uri", "endpoint", "format",
		"type", "name", "prefix", "header", "algorithm", "alg", "kid", "ttl",
		"duration", "expiresat", "expiry", "status", "enabled", "policy",
		"required", "version", "options", "path", "scope", "scopes", "method",
	} {
		if strings.HasSuffix(normalized, suffix) {
			return false
		}
	}
	if strings.Contains(normalized, "publickey") {
		return false
	}
	return strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "password") ||
		strings.Contains(normalized, "passwd") ||
		strings.Contains(normalized, "apikey") ||
		strings.Contains(normalized, "appkey") ||
		strings.Contains(normalized, "authkey") ||
		strings.Contains(normalized, "accesskey") ||
		strings.Contains(normalized, "privatekey") ||
		strings.Contains(normalized, "credential")
}

// maskedConfigValue never echoes a non-empty secret. A nil/empty value stays
// empty so the UI can distinguish "not configured" from "stored and masked".
func maskedConfigValue(value any) any {
	if value == nil || fmt.Sprint(value) == "" {
		return value
	}
	return maskedSecretSentinel
}

// preserveMaskedProviderSecrets merges a config read-modify-write back into
// the stored secret values. A client that echoes the "******" sentinel (or
// sends null for an unchanged secret) must not erase the real credential.
// Dedicated secret fields retain their existing explicit-empty clear semantics.
// Free-form HTTP headers additionally treat blank values as unchanged and use
// an empty object/array or omitted keys for intentional removal. Keys omitted
// from a full replacement are dropped, matching UpdateConfig semantics.
func preserveMaskedProviderSecrets(stored, submitted map[string]any) map[string]any {
	return preserveMaskedProviderSecretsWithin(stored, submitted, false)
}

func preserveMaskedProviderSecretsWithin(stored, submitted map[string]any, inheritedSensitive bool) map[string]any {
	if submitted == nil {
		return nil
	}
	result := make(map[string]any, len(submitted))
	for key, submittedValue := range submitted {
		storedValue, exists := stored[key]
		if isProviderHeaderConfigKey(key) {
			result[key] = preserveProviderHeaderConfigValue(storedValue, submittedValue)
			continue
		}
		sensitive := inheritedSensitive || isSensitiveConfigKey(key)
		if sensitive && exists && configValueUnchanged(submittedValue) {
			result[key] = storedValue
			continue
		}
		result[key] = preserveMaskedProviderSecretValue(storedValue, submittedValue, sensitive)
	}
	return result
}

func preserveProviderHeaderConfigValue(stored, submitted any) any {
	if submitted == nil && stored != nil {
		return stored
	}
	switch submittedValue := submitted.(type) {
	case string:
		storedText, _ := stored.(string)
		return *mergeProviderCustomHeaderSecrets(&submittedValue, storedText)
	case []any:
		storedValues := storedProviderHeaderValues(stored)
		if merged, ok := mergeProviderHeaderArraySecrets(submittedValue, storedValues); ok {
			return merged
		}
		return submitted
	case map[string]any:
		storedValues := storedProviderHeaderValues(stored)
		return mergeProviderHeaderConfigObject(submittedValue, storedValues)
	case map[string]string:
		storedValues := storedProviderHeaderValues(stored)
		submittedValues := make(map[string]any, len(submittedValue))
		for name, value := range submittedValue {
			submittedValues[name] = value
		}
		merged := mergeProviderHeaderConfigObject(submittedValues, storedValues)
		result := make(map[string]string, len(merged))
		for name, value := range merged {
			if text, ok := value.(string); ok {
				result[name] = text
			}
		}
		return result
	default:
		return preserveMaskedProviderSecretValue(stored, submitted, false)
	}
}

func preserveMaskedProviderSecretValue(stored, submitted any, sensitive bool) any {
	switch submittedValue := submitted.(type) {
	case map[string]any:
		storedMap, _ := stored.(map[string]any)
		return preserveMaskedProviderSecretsWithin(storedMap, submittedValue, sensitive)
	case []any:
		storedItems, _ := stored.([]any)
		items := make([]any, len(submittedValue))
		for i, item := range submittedValue {
			var storedItem any
			if i < len(storedItems) {
				storedItem = storedItems[i]
			}
			items[i] = preserveMaskedProviderSecretValue(storedItem, item, sensitive)
		}
		return items
	default:
		if sensitive && configValueUnchanged(submitted) && stored != nil {
			return stored
		}
		return submitted
	}
}

func configValueUnchanged(value any) bool {
	if value == nil {
		return true
	}
	text, ok := value.(string)
	return ok && text == maskedSecretSentinel
}

func probeHTTP(ctx context.Context, client *http.Client, rawURL string, timeout time.Duration) (*TestConnectionResult, error) {
	// Backward-compatible test helper: never imply that private targets are
	// allowed by default. Production strategies pass their explicit policy to
	// probeHTTPWithPolicy.
	return probeHTTPWithPolicy(ctx, client, ProviderNetworkPolicy{}, rawURL, timeout)
}

func probeHTTPWithPolicy(ctx context.Context, client *http.Client, network ProviderNetworkPolicy, rawURL string, timeout time.Duration) (*TestConnectionResult, error) {
	if err := platformssrf.ValidateURL(rawURL); err != nil {
		return nil, apperrors.NewInvalidArgumentf("invalid provider endpoint: %v", err)
	}
	if client == nil {
		client = network.probeClient(timeout)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, http.NoBody)
	if err != nil {
		return nil, apperrors.NewInvalidArgument("invalid provider endpoint")
	}
	start := time.Now()
	response, err := client.Do(request)
	result := &TestConnectionResult{LatencyMs: time.Since(start).Milliseconds()}
	if err != nil {
		result.Error = "provider endpoint is unreachable"
		return result, nil
	}
	defer response.Body.Close()
	result.Connected = true
	result.StatusCode = response.StatusCode
	return result, nil
}
