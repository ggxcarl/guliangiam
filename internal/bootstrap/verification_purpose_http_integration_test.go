package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	appproviders "github.com/guliangiam/guliangiam/internal/app/providers"
	domainproviders "github.com/guliangiam/guliangiam/internal/domain/providers"
	domainverifications "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/guliangiam/guliangiam/internal/infra/captcha"
	"github.com/guliangiam/guliangiam/internal/infra/cred"
	"github.com/guliangiam/guliangiam/internal/infra/messaging"
	httpmiddleware "github.com/guliangiam/guliangiam/internal/platform/middleware"
	"github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

const (
	v30InitialPassword = "V30-Initial-2026!A"
	v30ResetPassword   = "V30-Reset-2026!B"
	v30OtherPassword   = "V30-Other-2026!C"
)

type v30HTTPUser struct {
	id       string
	username string
	email    string
	phone    string
}

type v30HTTPClient struct {
	t       *testing.T
	client  *http.Client
	csrf    string
	baseURL string
}

// loopbackSMSBuilder preserves the real provider construction path and only
// relaxes the dial target for the local synthetic SMS receiver. Request and
// provider configuration cannot install this client.
type loopbackSMSBuilder struct {
	base   domainproviders.MessagingSenderBuilder
	client *http.Client
}

func (b loopbackSMSBuilder) BuildSmsSender(ctx context.Context, cfg *domainproviders.MessagingProviderConfig) (domainverifications.SmsSender, error) {
	sender, err := b.base.BuildSmsSender(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if custom, ok := sender.(*messaging.CustomHttpSmsSender); ok {
		custom.WithHTTPClient(b.client)
	}
	return sender, nil
}

func (b loopbackSMSBuilder) BuildEmailSender(ctx context.Context, cfg *domainproviders.MessagingProviderConfig) (domainverifications.EmailSender, error) {
	return b.base.BuildEmailSender(ctx, cfg)
}

type v30HTTPFixture struct {
	t          *testing.T
	ctx        context.Context
	db         roleVerifyDB
	baseURL    string
	orgID      string
	orgSlug    string
	appID      string
	otherAppID string
	otherID    string
	modelID    string
	enforcerID string
	adminRole  string
	users      map[string]v30HTTPUser
}

func TestVerificationBoundaryHTTP_PG(t *testing.T) {
	db, appDSN := openRoleVerifyPG(t)
	t.Setenv("DB_DRIVER", "pgx")
	for _, key := range []string{"DB_DSN", "POSTGRES_DSN", "DATABASE_URL"} {
		t.Setenv(key, appDSN)
	}
	runVerificationBoundaryHTTP(t, db)
}

func TestVerificationBoundaryHTTP_MySQL(t *testing.T) {
	db, dsn := openRoleVerifyMySQL(t)
	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("MYSQL_DSN", dsn)
	runVerificationBoundaryHTTP(t, db)
}

func runVerificationBoundaryHTTP(t *testing.T, db roleVerifyDB) {
	t.Helper()
	// The fixture deliberately exercises several successful and failing signup
	// attempts from one loopback address; keep the IP limiter from masking the
	// verification-state assertions. The limiter itself has dedicated tests.
	t.Setenv("RATE_LIMIT_SIGNUP_RATE", "10000")
	t.Setenv("RATE_LIMIT_SIGNUP_BURST", "10000")
	t.Setenv("RATE_LIMIT_PER_IP_REQUESTS", "10000")
	t.Setenv("RATE_LIMIT_PER_IP_WINDOW", "60")
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	f := &v30HTTPFixture{
		t:          t,
		ctx:        ctx,
		db:         db,
		orgID:      uuid.NewString(),
		orgSlug:    "v30-verify-" + suffix,
		appID:      uuid.NewString(),
		otherAppID: uuid.NewString(),
		otherID:    uuid.NewString(),
		modelID:    uuid.NewString(),
		enforcerID: uuid.NewString(),
		adminRole:  "v30-users-write-" + suffix,
		users:      make(map[string]v30HTTPUser),
	}
	passwordHash, err := cred.NewArgon2idProvider().Hash(v30InitialPassword)
	require.NoError(t, err)

	f.exec(`INSERT INTO organizations (id, slug, display_name, status)
		VALUES (?, ?, 'V30 Verification Boundary', 'active')`, f.orgID, f.orgSlug)
	f.exec(`INSERT INTO organizations (id, slug, display_name, status)
		VALUES (?, ?, 'V30 Other Tenant', 'active')`, f.otherID, "v30-other-"+suffix)
	f.exec(`INSERT INTO applications
		(id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'v30-verify-app', 'V30 Verify App', 'identity', 'web', 'active', ?)`,
		f.appID, f.orgID, "v30-client-"+suffix)
	f.exec(`INSERT INTO applications
		(id, organization_id, slug, display_name, category, app_type, status, client_id)
		VALUES (?, ?, 'v30-other-app', 'V30 Other App', 'identity', 'web', 'active', ?)`,
		f.otherAppID, f.orgID, "v30-other-client-"+suffix)

	phoneSeq := 0
	newUser := func(key string, withEmail, withPhone bool) v30HTTPUser {
		t.Helper()
		u := v30HTTPUser{
			id:       uuid.NewString(),
			username: "v30-" + key + "-" + suffix,
		}
		if withEmail {
			u.email = u.username + "@example.test"
		}
		if withPhone {
			phoneSeq++
			// Unique per fixture unless a subtest deliberately duplicates it
			// (the shared-contact attack matrix).
			u.phone = "+86139" + digitsFromSuffix(suffix, 6) + fmt.Sprintf("%02d", phoneSeq)
		}
		f.users[key] = u
		f.exec(`INSERT INTO users (id, organization_id, username, user_type, status, is_admin, is_verified)
			VALUES (?, ?, ?, 'human', 'active', false, true)`, u.id, f.orgID, u.username)
		f.exec(`INSERT INTO user_credentials
			(user_id, password_hash, password_algo, password_updated_at, need_update_password)
			VALUES (?, ?, 'argon2id', NOW(), false)`, u.id, passwordHash)
		f.exec(`INSERT INTO user_profiles (user_id, email, email_verified, phone, phone_verified)
			VALUES (?, ?, ?, ?, ?)`, u.id, nullableContact(u.email), withEmail, nullableContact(u.phone), withPhone)
		return u
	}
	newUser("reset", true, false)
	newUser("preflight-reset", true, false)
	newUser("smtp", true, false)
	newUser("purpose", true, false)
	newUser("tenant-isolation", true, false)
	newUser("app-scope", true, false)
	newUser("legacy", true, false)
	newUser("replay", true, false)
	newUser("otp", true, false)
	newUser("sms-reset", false, true)
	newUser("mfa", true, false)
	newUser("shared-a", false, true)
	newUser("shared-b", false, true)
	newUser("subject-a", true, false)
	newUser("subject-b", true, false)
	newUser("concurrent", true, false)
	newUser("cross-tenant-a", true, false)
	newUser("concurrent-profile", true, false)
	newUser("cross-purpose", true, false)
	newUser("mfa-reset-cross", true, false)
	newUser("mfa-setup-a", true, false)
	newUser("mfa-setup-b", true, false)
	newUser("contact-admin", true, false)
	newUser("contact-unauthorized", true, false)
	newUser("contact-target", true, false)
	newUser("contact-other", true, false)
	newUser("contact-bind", true, false)
	newUser("object-owner", true, false)
	newUser("object-other", true, false)
	newUser("object-reader", true, false)
	newUser("object-platform", true, false)
	objectPlatformAdminID := uuid.NewString()
	objectPlatformScopeID := uuid.NewString()
	otherObjectModelID, otherObjectEnforcerID := "", ""
	emptyTenants := `'{}'`
	if db.driver != "pg" {
		emptyTenants = `JSON_ARRAY()`
	}
	f.exec(`INSERT INTO platform_admins (id, user_id, created_by, is_active)
		VALUES (?, ?, ?, true)`, objectPlatformAdminID, f.users["object-platform"].id, f.users["object-platform"].id)
	objectScopeExpiry := `NOW() + INTERVAL '1 hour'`
	objectScopeTenants := `ARRAY[?::uuid]`
	if db.driver != "pg" {
		objectScopeExpiry = `DATE_ADD(NOW(6), INTERVAL 1 HOUR)`
		objectScopeTenants = `JSON_ARRAY(?)`
	}
	// Initially targeted only to the source organization; the object subtest
	// expands it to all after proving the non-covered target is denied.
	f.exec(`INSERT INTO platform_admin_scopes
		(id, platform_admin_id, scope_type, target_tenants, expires_at, is_bootstrap)
		VALUES (?, ?, 'targeted', `+objectScopeTenants+`, `+objectScopeExpiry+`, true)`,
		objectPlatformScopeID, objectPlatformAdminID, f.orgID)
	// Non-admin management authorization comes from a real direct user→role
	// grouping and a users:write policy, matching the seeded RBAC model.
	f.exec(`INSERT INTO models (id, organization_id, name, display_name, model_text)
		VALUES (?, ?, 'v30-verify-model', 'V30 Verify Model', ?)`, f.modelID, f.orgID, roleVerifyModel)
	f.exec(`INSERT INTO enforcers (id, organization_id, name, display_name, model_id, is_enabled)
		VALUES (?, ?, 'v30-verify-enforcer', 'V30 Verify Enforcer', ?, true)`, f.enforcerID, f.orgID, f.modelID)
	f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', ?, ?, 'users', 'write')`, uuid.NewString(), f.enforcerID, f.adminRole, f.orgSlug)
	f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'g', ?, ?, ?, '')`, uuid.NewString(), f.enforcerID, f.users["contact-admin"].username, f.adminRole, f.orgSlug)
	objectReadRole := "v30-users-read-" + suffix
	f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', ?, ?, 'users', 'read')`, uuid.NewString(), f.enforcerID, objectReadRole, f.orgSlug)
	f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'g', ?, ?, ?, '')`, uuid.NewString(), f.enforcerID, f.users["object-reader"].username, objectReadRole, f.orgSlug)
	// The object PEP evaluates platform_admin with the wildcard-domain model;
	// an exact direct p grant avoids depending on a particular g-domain edge.
	f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
		VALUES (?, ?, 'p', ?, ?, 'users', 'read')`, uuid.NewString(), f.enforcerID, f.users["object-platform"].username, f.orgSlug)
	// Deliberately duplicate the phone after both profiles exist. The shared
	// contact policy rejects the account-level flow rather than changing data.
	shared := f.users["shared-a"]
	sharedB := f.users["shared-b"]
	f.exec(`UPDATE user_profiles SET phone = ? WHERE user_id = ?`, shared.phone, sharedB.id)
	for _, key := range []string{"mfa", "shared-a"} {
		u := f.users[key]
		mfaID := uuid.NewString()
		f.exec(`INSERT INTO user_mfa_methods (id, user_id, method_type, enabled, verified, display_name)
			VALUES (?, ?, 'email', true, true, 'V30 Email OTP')`, mfaID, u.id)
		if key == "shared-a" {
			// The shared account's second factor is SMS; its profile has no email.
			f.exec(`UPDATE user_mfa_methods SET method_type = 'phone' WHERE id = ?`, mfaID)
		}
		f.exec(`INSERT INTO user_mfa_config
			(user_id, preferred_mfa_type, recovery_code_hashes, mfa_radius_provider,
			 mfa_radius_username, mfa_push_receiver, mfa_push_provider, mfa_push_enabled)
			VALUES (?, ?, ?, '', '', '', '', ?)`, u.id, map[bool]string{true: "email", false: "phone"}[key == "mfa"], emptyTextArray(f.db.driver), false)
	}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("preserving failed V30 HTTP fixture org=%s users=%v", f.orgID, f.users)
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		ids := make([]string, 0, len(f.users))
		for _, u := range f.users {
			ids = append(ids, u.id)
		}
		for _, statement := range []struct {
			query string
			args  []any
		}{
			{`DELETE FROM resources WHERE organization_id IN (?, ?)`, []any{f.orgID, f.otherID}},
			{`DELETE FROM invitations WHERE organization_id = ?`, []any{f.orgID}},
			{`DELETE FROM application_provider_bindings WHERE organization_id = ?`, []any{f.orgID}},
			{`DELETE FROM provider_configs WHERE organization_id = ?`, []any{f.orgID}},
			{`DELETE FROM providers WHERE organization_id = ?`, []any{f.orgID}},
			{`DELETE FROM verifications WHERE organization_id = ?`, []any{f.orgID}},
			{`DELETE FROM idempotency_keys WHERE organization_id = ?`, []any{f.orgID}},
			{`DELETE FROM outbox WHERE organization_id = ?`, []any{f.orgID}},
			{`DELETE FROM authorization_audit_records WHERE source_tenant = ? OR target_tenant IN (?, ?)`, []any{f.orgID, f.orgID, f.otherID}},
			{`DELETE FROM platform_admin_scopes WHERE id = ?`, []any{objectPlatformScopeID}},
			{`DELETE FROM platform_admins WHERE id = ?`, []any{objectPlatformAdminID}},
			{`DELETE FROM casbin_rules WHERE enforcer_id = ?`, []any{f.enforcerID}},
			{`DELETE FROM enforcers WHERE id = ?`, []any{f.enforcerID}},
			{`DELETE FROM models WHERE id = ?`, []any{f.modelID}},
		} {
			_ = db.Exec(cleanupCtx, statement.query, statement.args...)
		}
		if otherObjectEnforcerID != "" {
			_ = db.Exec(cleanupCtx, `DELETE FROM casbin_rules WHERE enforcer_id = ?`, otherObjectEnforcerID)
			_ = db.Exec(cleanupCtx, `DELETE FROM enforcers WHERE id = ?`, otherObjectEnforcerID)
			_ = db.Exec(cleanupCtx, `DELETE FROM models WHERE id = ?`, otherObjectModelID)
		}
		for _, id := range ids {
			_ = db.Exec(cleanupCtx, `DELETE FROM user_mfa_methods WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM user_mfa_config WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM trusted_devices WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM access_tokens WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM refresh_tokens WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM sessions WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM user_credentials WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM user_profiles WHERE user_id = ?`, id)
			_ = db.Exec(cleanupCtx, `DELETE FROM users WHERE id = ?`, id)
		}
		_ = db.Exec(cleanupCtx, `DELETE FROM applications WHERE id IN (?, ?) OR organization_id = ?`, f.appID, f.otherAppID, f.otherID)
		_ = db.Exec(cleanupCtx, `DELETE FROM organizations WHERE id IN (?, ?)`, f.orgID, f.otherID)
	})

	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("AUTO_SEED", "false")
	// These isolated scenario databases contain only the fixture rows, not the
	// production seed/admin baseline. Keep the warning but allow the HTTP
	// harness to start; production and strict default remain unchanged.
	t.Setenv("BOOTSTRAP_INTEGRITY_STRICT", "false")
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("RATE_LIMIT_REDIS_ADDR", "")
	for key, value := range map[string]string{
		"RATE_LIMIT_AUTH_RATE":            "10000",
		"RATE_LIMIT_AUTH_BURST":           "10000",
		"RATE_LIMIT_GLOBAL_RATE":          "10000",
		"RATE_LIMIT_GLOBAL_BURST":         "10000",
		"RATE_LIMIT_PASSWORD_RESET_RATE":  "10000",
		"RATE_LIMIT_PASSWORD_RESET_BURST": "10000",
		"RATE_LIMIT_PER_IP_REQUESTS":      "10000",
	} {
		t.Setenv(key, value)
	}
	previousAuthLimit := httpmiddleware.AuthRateLimit
	previousSignupLimit := httpmiddleware.SignupRateLimit
	previousPasswordResetLimit := httpmiddleware.PasswordResetRateLimit
	previousGlobalLimit := httpmiddleware.DefaultAPIRateLimit
	httpmiddleware.InitRateLimitsFromEnv()
	t.Cleanup(func() {
		httpmiddleware.AuthRateLimit = previousAuthLimit
		httpmiddleware.SignupRateLimit = previousSignupLimit
		httpmiddleware.PasswordResetRateLimit = previousPasswordResetLimit
		httpmiddleware.DefaultAPIRateLimit = previousGlobalLimit
	})
	smtpSink := startV30CaptureSMTP(t)
	smtpHost, smtpPortText, splitErr := net.SplitHostPort(smtpSink.addr())
	require.NoError(t, splitErr)
	smtpPort, atoiErr := strconv.Atoi(smtpPortText)
	require.NoError(t, atoiErr)
	t.Setenv("SMTP_HOST", smtpHost)
	t.Setenv("SMTP_PORT", strconv.Itoa(smtpPort))
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("SMTP_FROM", "v30-verify@example.test")
	t.Setenv("EMAIL_PROVIDER", "smtp")
	t.Setenv("SMS_PROVIDER", "custom_http_sms")
	uploadDir := t.TempDir()
	t.Setenv("STORAGE_TYPE", "local")
	t.Setenv("STORAGE_LOCAL_BASE_DIR", uploadDir)
	captchaStore := captcha.NewMemoryStore(10 * time.Minute)
	previousCaptchaStoreOverride := captchaLocalStoreOverride
	captchaLocalStoreOverride = func() captcha.Store { return captchaStore }
	t.Cleanup(func() { captchaLocalStoreOverride = previousCaptchaStoreOverride })
	// Env-driven rate limits are applied by platform/middleware init before
	// tests can call t.Setenv. Raise the package-level buckets for this
	// process only, then restore them so other bootstrap tests keep defaults.
	originalLimits := []*httpmiddleware.RateLimiterConfig{
		&httpmiddleware.AuthRateLimit,
		&httpmiddleware.PasswordResetRateLimit,
		&httpmiddleware.DefaultAPIRateLimit,
	}
	savedRates := make([]rate.Limit, len(originalLimits))
	savedBursts := make([]int, len(originalLimits))
	for i, limit := range originalLimits {
		savedRates[i], savedBursts[i] = limit.Rate, limit.Burst
		limit.Rate, limit.Burst = 10000, 10000
	}
	t.Cleanup(func() {
		for i, limit := range originalLimits {
			limit.Rate, limit.Burst = savedRates[i], savedBursts[i]
		}
	})
	runtime, err := NewRuntimeFromEnv(ctx)
	require.NoError(t, err)
	t.Cleanup(runtime.Close)
	smsSink := &v30CaptureSMS{}
	// Exercise the real custom_http_sms adapter through the production
	// resolver/factory fallback. The loopback exception exists only in this
	// test HTTP client; production constructor defaults remain strict. The
	// endpoint also verifies the configured method, header and JSON template.
	smsEndpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.Header.Get("X-Provider-Key") != "synthetic-provider-key" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var payload struct {
			Phone string `json:"msisdn"`
			Code  string `json:"code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path != "/org-sms" && r.URL.Path != "/sms" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := smsSink.Send(r.Context(), payload.Phone, payload.Code); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(smsEndpoint.Close)
	builtSMS, err := (messaging.ProviderSenderBuilder{}).BuildSmsSender(ctx, &domainproviders.MessagingProviderConfig{
		Kind: "custom_http_sms",
		Values: map[string]string{
			"endpoint":     smsEndpoint.URL + "/sms",
			"method":       http.MethodPut,
			"headers":      `{"X-Provider-Key":"synthetic-provider-key"}`,
			"bodyTemplate": `{"msisdn":"{{phone}}","code":"{{code}}"}`,
			"contentType":  "application/json",
		},
	})
	require.NoError(t, err)
	customSMS, ok := builtSMS.(*messaging.CustomHttpSmsSender)
	require.True(t, ok)
	customSMS.WithHTTPClient(ssrf.SafeHTTPClientWithAllowlist(10*time.Second, []string{"127.0.0.0/8", "::1/128"}))
	runtime.Infra.SenderFactory.RegisterSmsSender("custom_http_sms", builtSMS)
	safeTestHTTPClient := ssrf.SafeHTTPClientWithAllowlist(10*time.Second, []string{"127.0.0.0/8", "::1/128"})
	verificationService := runtime.Handlers.VerificationHandler.Service
	switch resolver := verificationService.SenderResolver.(type) {
	case appproviders.MessagingResolver:
		resolver.Builder = loopbackSMSBuilder{base: resolver.Builder, client: safeTestHTTPClient}
		verificationService.SenderResolver = resolver
	case *appproviders.MessagingResolver:
		require.NotNil(t, resolver)
		resolver.Builder = loopbackSMSBuilder{base: resolver.Builder, client: safeTestHTTPClient}
	default:
		t.Fatalf("unexpected verification sender resolver %T", verificationService.SenderResolver)
	}
	runtime.Handlers.VerificationHandler.Service = verificationService
	runtime.Services.VerificationService = verificationService
	// User routes hold their own service/handler values and contact adapters
	// pointing at the pre-injection verification service. Keep every send path
	// on the same controlled SMS transport.
	userService := runtime.Handlers.UserHandler.Service
	userService.ContactVerification = newContactVerificationAdapter(&verificationService)
	userService.MfaSetupCodeSender = contactVerificationAdapter{service: &verificationService}
	runtime.Handlers.UserHandler.Service = userService
	runtime.Services.UserService = userService

	orgSMSProviderID := ""
	if db.driver == "pg" {
		orgSMSProviderID = uuid.NewString()
		f.exec(`INSERT INTO providers
			(id, organization_id, name, display_name, category, provider_type,
			 family, kind, enabled, custom_api, method, custom_header, custom_body,
			 content_type, client_secret, client_secret2, password, app_secret)
			VALUES (?, ?, 'v30-custom-sms', 'V30 Custom SMS', 'sms', 'custom_http_sms',
			 'identity', 'custom_http_sms', true, ?, ?, ?, ?, ?, '', '', '', '')`,
			orgSMSProviderID, f.orgID, smsEndpoint.URL+"/org-sms", http.MethodPut,
			`{"X-Provider-Key":"synthetic-provider-key"}`,
			`{"msisdn":"{{phone}}","code":"{{code}}"}`, "application/json")
	}
	server := httptest.NewServer(NewChiRouter(runtime))
	defer server.Close()
	f.baseURL = server.URL

	anon := f.newClient()
	t.Run("public purpose rejects code issued for another flow", func(t *testing.T) {
		u := f.users["purpose"]
		id := f.insertCode(u.id, f.orgID, u.email, "login", "654321")
		status, body := anon.post("/api/v1/auth/verification-code/verify", map[string]any{
			"organizationId": f.orgID, "type": "email", "recipient": u.email,
			"code": "654321", "purpose": "password_reset",
		})
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
	})

	t.Run("organization binding rejects code from another tenant", func(t *testing.T) {
		u := f.users["purpose"]
		id := f.insertCode(u.id, f.orgID, u.email, "login", "111111")
		status, body := anon.post("/api/v1/auth/verification-code/verify", map[string]any{
			"organizationId": f.otherID, "type": "email", "recipient": u.email,
			"code": "111111", "purpose": "login",
		})
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
	})

	t.Run("same recipient in another tenant cannot shadow local code", func(t *testing.T) {
		u := f.users["tenant-isolation"]
		localID := f.insertCode(u.id, f.orgID, u.email, "login", "888888")
		otherID := f.insertCode("", f.otherID, u.email, "login", "999999")
		if f.db.driver == "mysql" {
			f.exec(`UPDATE verifications SET created_at = DATE_ADD(NOW(6), INTERVAL 1 SECOND) WHERE id = ?`, otherID)
		} else {
			f.exec(`UPDATE verifications SET created_at = NOW() + INTERVAL '1' SECOND WHERE id = ?`, otherID)
		}
		status, body := anon.post("/api/v1/auth/verification-code/verify", map[string]any{
			"organizationId": f.orgID, "type": "email", "recipient": u.email,
			"code": "888888", "purpose": "login",
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(localID),
			"login preflight must preserve the proof for the login transaction")
		require.Equal(t, "pending", f.codeStatus(otherID))
	})

	t.Run("code issued for application A cannot verify in application B", func(t *testing.T) {
		u := f.users["app-scope"]
		id := f.insertCode(u.id, f.orgID, u.email, "login", "898989")
		f.exec(`UPDATE verifications SET application_id = ? WHERE id = ?`, f.appID, id)
		payload := map[string]any{
			"organizationId": f.orgID, "type": "email", "recipient": u.email,
			"code": "898989", "purpose": "login", "applicationId": f.otherAppID,
		}
		status, body := anon.post("/api/v1/auth/verification-code/verify", payload)
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
		payload["applicationId"] = f.appID
		status, body = anon.post("/api/v1/auth/verification-code/verify", payload)
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
	})

	t.Run("empty legacy purpose remains general-only", func(t *testing.T) {
		u := f.users["legacy"]
		generalID := f.insertCode(u.id, f.orgID, u.email, "", "222222")
		status, body := anon.post("/api/v1/auth/verification-code/verify", map[string]any{
			"organizationId": f.orgID, "type": "email", "recipient": u.email,
			"code": "222222", "purpose": "general",
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "verified", f.codeStatus(generalID))

		resetID := f.insertCode(u.id, f.orgID, u.email, "", "333333")
		status, body = anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.email, "333333", v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(resetID))
		f.requirePasswordLogin(u, v30InitialPassword, true)

		// Observe a historical pending row crossing its natural expiry boundary,
		// rather than inserting an already-expired timestamp.
		expiringID := f.insertCode(u.id, f.orgID, u.email, "", "333334")
		if f.db.driver == "mysql" {
			f.exec(`UPDATE verifications SET expires_at = DATE_ADD(NOW(6), INTERVAL 1 SECOND) WHERE id = ?`, expiringID)
		} else {
			f.exec(`UPDATE verifications SET expires_at = NOW() + INTERVAL '1' SECOND WHERE id = ?`, expiringID)
		}
		expiryWindow := `NOW() + INTERVAL '1 minute'`
		if f.db.driver == "mysql" {
			expiryWindow = `DATE_ADD(NOW(6), INTERVAL 1 MINUTE)`
		}
		updatedNearNow, windowErr := f.db.scanInt(f.ctx, f.db.normalize(`SELECT CASE WHEN expires_at <= `+expiryWindow+` THEN 1 ELSE 0 END FROM verifications WHERE id = ?`), expiringID)
		require.NoError(t, windowErr)
		require.Equal(t, 1, updatedNearNow, "test UPDATE must set the intended short expiry on row %s", expiringID)
		// Wait on the database clock rather than assuming host sleep duration
		// equals timestamp propagation. Read back the exact row's expiry first so
		// an UPDATE targeting the wrong row cannot masquerade as clock skew.
		deadline := time.Now().Add(5 * time.Second)
		expiredInDB := 0
		for time.Now().Before(deadline) {
			var expiryErr error
			expiredInDB, expiryErr = f.db.scanInt(f.ctx, f.db.normalize(`SELECT CASE WHEN expires_at <= NOW() THEN 1 ELSE 0 END FROM verifications WHERE id = ?`), expiringID)
			require.NoError(t, expiryErr)
			if expiredInDB == 1 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		require.Equal(t, 1, expiredInDB, "database clock must observe natural expiry before the HTTP replay; row=%s", expiringID)
		status, body = anon.post("/api/v1/auth/verification-code/verify", map[string]any{
			"organizationId": f.orgID, "type": "email", "recipient": u.email,
			"code": "333334", "purpose": "general",
		})
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(expiringID), "an expired rejected code must not be consumed")
	})

	t.Run("contact binding requires and enforces authenticated subject", func(t *testing.T) {
		u := f.users["subject-a"]
		id := f.insertCode(u.id, f.orgID, u.email, "contact_binding", "444444")
		payload := map[string]any{
			"organizationId": f.orgID, "type": "email", "recipient": u.email,
			"code": "444444", "purpose": "contact_binding",
		}
		status, body := anon.post("/api/v1/auth/verification-code/verify", payload)
		require.Equal(t, http.StatusUnauthorized, status, string(body))

		other := f.users["subject-b"]
		otherClient := f.login(other.username, v30InitialPassword)
		status, body = otherClient.post("/api/v1/auth/verification-code/verify", payload)
		require.NotEqual(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
	})

	t.Run("self-service contact binding rejects another subject code then accepts own", func(t *testing.T) {
		u := f.users["subject-a"]
		newEmail := "rebound-" + uuid.NewString()[:10] + "@example.test"
		payload := map[string]any{"email": newEmail, "verificationCode": "343434"}
		otherCode := f.insertCode(f.users["subject-b"].id, f.orgID, newEmail, "contact_binding", "343434")
		client := f.login(u.username, v30InitialPassword)
		status, body := client.patch("/api/v1/auth/account", payload)
		require.NotEqual(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(otherCode))
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM user_profiles WHERE user_id = ? AND email = ?`, u.id, newEmail))

		ownCode := f.insertCode(u.id, f.orgID, newEmail, "contact_binding", "454545")
		payload["verificationCode"] = "454545"
		status, body = client.patch("/api/v1/auth/account", payload)
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(ownCode))
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM user_profiles WHERE user_id = ? AND email = ? AND email_verified = ?`, u.id, newEmail, trueValue(f.db.driver)))
	})

	t.Run("unique contact reset consumes code and new password logs in", func(t *testing.T) {
		u := f.users["reset"]
		id := f.insertCode(u.id, f.orgID, u.email, "password_reset", "555555")
		status, body := anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.email, "555555", v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(id))
		f.requirePasswordLogin(u, v30ResetPassword, true)

		status, body = anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.email, "555555", v30OtherPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		f.requirePasswordLogin(u, v30OtherPassword, false)
		f.requirePasswordLogin(u, v30ResetPassword, true)
	})

	t.Run("real SMTP delivery completes reset and normal login", func(t *testing.T) {
		u := f.users["smtp"]
		captchaID, captchaAnswer := f.solveCaptcha(anon, captchaStore)
		status, body := anon.post("/api/v1/auth/verification-code/send", map[string]any{
			"organizationId": f.orgID,
			"applicationId":  f.appID,
			"type":           "email",
			"purpose":        "password_reset",
			"recipient":      u.email,
			"captchaId":      captchaID,
			"captchaToken":   captchaAnswer,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		code := smtpSink.waitCode(t)
		status, body = anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.email, code, v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		f.requirePasswordLogin(u, v30ResetPassword, true)
	})

	loginOTP := func(u v30HTTPUser, verificationType, recipient, code string, wantOK bool) {
		t.Helper()
		client := f.newClient()
		status, body := client.post("/api/v1/auth/login", map[string]any{
			"organizationSlug": f.orgSlug,
			"applicationId":    f.appID,
			"username":         recipient,
			"verificationType": verificationType,
			"verificationCode": code,
		})
		if wantOK {
			require.Equal(t, http.StatusOK, status, string(body))
			return
		}
		require.NotEqual(t, http.StatusOK, status, string(body))
	}

	t.Run("controlled SMS delivery completes phone reset and normal login", func(t *testing.T) {
		u := f.users["sms-reset"]
		captchaID, captchaAnswer := f.solveCaptcha(anon, captchaStore)
		status, body := anon.post("/api/v1/auth/verification-code/send", map[string]any{
			"organizationId": f.orgID,
			"applicationId":  f.appID,
			"type":           "phone",
			"purpose":        "password_reset",
			"recipient":      u.phone,
			"captchaId":      captchaID,
			"captchaToken":   captchaAnswer,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		phone, code := smsSink.wait(t)
		require.Equal(t, u.phone, phone)
		codeID := f.latestVerificationID(u.phone, "password_reset")
		if db.driver == "pg" {
			storedProviderID, scanErr := f.db.scanText(f.ctx,
				f.db.normalize(`SELECT COALESCE(provider_id::text, '') FROM verifications WHERE id = ?`), codeID)
			require.NoError(t, scanErr)
			require.Equal(t, orgSMSProviderID, storedProviderID,
				"PostgreSQL must resolve the enabled organization provider row and attribute the delivery")
		}
		status, body = anon.post("/api/v1/auth/password/reset", map[string]any{
			"organizationSlug": f.orgSlug,
			"username":         u.username,
			"verificationCode": code,
			"newPassword":      v30ResetPassword,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		f.requirePasswordLogin(u, v30ResetPassword, true)
	})

	t.Run("unique email OTP login succeeds", func(t *testing.T) {
		u := f.users["otp"]
		id := f.insertCode(u.id, f.orgID, u.email, "login", "232323")
		loginOTP(u, "email", u.email, "232323", true)
		require.Equal(t, "consumed", f.codeStatus(id))
	})

	t.Run("same OTP code concurrent logins create one session", func(t *testing.T) {
		u := f.users["otp"]
		id := f.insertCode(u.id, f.orgID, u.email, "login", "414141")
		beforeSessions := f.count(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, u.id)
		clients := []*v30HTTPClient{f.newClient(), f.newClient()}
		start := make(chan struct{})
		statuses := make([]int, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				status, body, err := clients[i].do(http.MethodPost, "/api/v1/auth/login", map[string]any{
					"organizationSlug": f.orgSlug,
					"applicationId":    f.appID,
					"username":         u.email,
					"verificationType": "email",
					"verificationCode": "414141",
				})
				if err != nil {
					errs[i] = err
					return
				}
				statuses[i] = status
				if status >= 500 {
					errs[i] = fmt.Errorf("status %d: %s", status, body)
				}
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range errs {
			require.NoError(t, errs[i])
		}
		successes := 0
		for _, status := range statuses {
			if status == http.StatusOK {
				successes++
			}
		}
		require.Equal(t, 1, successes, "exactly one concurrent OTP login must win; statuses=%v", statuses)
		require.Equal(t, "consumed", f.codeStatus(id))
		require.Equal(t, beforeSessions+1,
			f.count(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, u.id),
			"the losing OTP request must not establish a second session")
	})

	t.Run("shared phone OTP login is refused before consumption", func(t *testing.T) {
		u := f.users["shared-a"]
		id := f.insertCode(u.id, f.orgID, u.phone, "login", "242424")
		loginOTP(u, "sms", u.phone, "242424", false)
		require.Equal(t, "pending", f.codeStatus(id))
	})

	type mfaChallenge struct {
		ChallengeID string `json:"challengeId"`
		Status      string `json:"status"`
		NextMfa     string `json:"nextMfa"`
	}
	firstFactor := func(u v30HTTPUser) mfaChallenge {
		client := f.newClient()
		status, body := client.post("/api/v1/auth/login", map[string]any{
			"organizationSlug": f.orgSlug, "applicationId": f.appID,
			"username": u.username, "password": v30InitialPassword,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		var challenge mfaChallenge
		require.NoError(t, json.Unmarshal(body, &challenge), string(body))
		require.Equal(t, "mfa_required", challenge.Status, string(body))
		require.NotEmpty(t, challenge.ChallengeID, string(body))
		return challenge
	}
	secondFactor := func(challengeID, mfaType, code string) (int, []byte) {
		client := f.newClient()
		return client.post("/api/v1/auth/login", map[string]any{
			"challengeId": challengeID, "mfaType": mfaType, "passcode": code,
		})
	}

	t.Run("unique email MFA second factor succeeds", func(t *testing.T) {
		u := f.users["mfa"]
		challenge := firstFactor(u)
		id := f.insertCode(u.id, f.orgID, u.email, "mfa", "252525")
		status, body := secondFactor(challenge.ChallengeID, "email", "252525")
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(id))
	})

	t.Run("same MFA code concurrent second factors create one session", func(t *testing.T) {
		u := f.users["mfa"]
		beforeSessions := f.count(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, u.id)
		challenge := firstFactor(u)
		id := f.insertCode(u.id, f.orgID, u.email, "mfa", "424242")
		clients := []*v30HTTPClient{f.newClient(), f.newClient()}
		start := make(chan struct{})
		statuses := make([]int, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				status, body, err := clients[i].do(http.MethodPost, "/api/v1/auth/login", map[string]any{
					"challengeId": challenge.ChallengeID, "mfaType": "email", "passcode": "424242",
				})
				if err != nil {
					errs[i] = err
					return
				}
				statuses[i] = status
				if status >= 500 {
					errs[i] = fmt.Errorf("status %d: %s", status, body)
				}
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range errs {
			require.NoError(t, errs[i])
		}
		successes := 0
		for _, status := range statuses {
			if status == http.StatusOK {
				successes++
			}
		}
		require.Equal(t, 1, successes, "exactly one concurrent MFA second factor must win; statuses=%v", statuses)
		require.Equal(t, "consumed", f.codeStatus(id))
		require.Equal(t, beforeSessions+1,
			f.count(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, u.id),
			"the losing MFA request must not establish a second session")
	})

	t.Run("MFA and password reset codes cannot be exchanged across purposes", func(t *testing.T) {
		u := f.users["mfa-reset-cross"]
		f.exec(`INSERT INTO user_mfa_methods (id, user_id, method_type, enabled, verified, display_name)
			VALUES (?, ?, 'email', true, true, 'V30 Cross Purpose Email')`, uuid.NewString(), u.id)
		recoveryHashes := `'{}'`
		if f.db.driver == "mysql" {
			recoveryHashes = `JSON_ARRAY()`
		}
		f.exec(`INSERT INTO user_mfa_config
			(user_id, preferred_mfa_type, recovery_code_hashes, mfa_radius_provider,
			 mfa_radius_username, mfa_push_receiver, mfa_push_provider, mfa_push_enabled)
			VALUES (?, 'email', `+recoveryHashes+`, '', '', '', '', false)`, u.id)

		challenge := firstFactor(u)
		resetCodeID := f.insertCode(u.id, f.orgID, u.email, "password_reset", "313131")
		status, body := secondFactor(challenge.ChallengeID, "email", "313131")
		require.NotEqual(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(resetCodeID))

		mfaCodeID := f.insertCode(u.id, f.orgID, u.email, "mfa", "323232")
		status, body = anon.post("/api/v1/auth/password/reset",
			f.resetBody(u.username, u.email, "323232", v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body), "reset uses its generic anti-enumeration response")
		require.Equal(t, "pending", f.codeStatus(mfaCodeID))
		f.requirePasswordLogin(u, v30InitialPassword, true)

		// The legitimate reset proof remains usable after the cross-purpose
		// attempts; no failed attempt consumed or rotated it.
		status, body = anon.post("/api/v1/auth/password/reset",
			f.resetBody(u.username, u.email, "313131", v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(resetCodeID))
		f.requirePasswordLogin(u, v30ResetPassword, true)
	})

	t.Run("shared phone MFA second factor is refused before consumption", func(t *testing.T) {
		u := f.users["shared-a"]
		challenge := firstFactor(u)
		id := f.insertCode(u.id, f.orgID, u.phone, "mfa", "262626")
		status, body := secondFactor(challenge.ChallengeID, "phone", "262626")
		require.NotEqual(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
	})

	t.Run("signup accepts application slug against UUID-bound code and new user logs in", func(t *testing.T) {
		username := "v30-signup-" + uuid.NewString()[:10]
		email := username + "@example.test"
		codeID := f.insertCode("", f.orgID, email, "signup", "272727")
		f.exec(`UPDATE verifications SET application_id = ? WHERE id = ?`, f.appID, codeID)
		status, body := anon.post("/api/v1/auth/signup", map[string]any{
			"organizationSlug": f.orgSlug,
			"signupAppId":      "v30-verify-app",
			"username":         username,
			"password":         v30InitialPassword,
			"email":            email,
			"verificationCode": "272727",
		})
		require.Equal(t, http.StatusCreated, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(codeID))

		// A subject-less signup code is still single-use. Two distinct desired
		// accounts must not both consume it; the unique email is defense in
		// depth, not the one-time-code enforcement under test.
		concurrentEmail := "v30-signup-concurrent-" + uuid.NewString()[:10] + "@example.test"
		concurrentCodeID := f.insertCode("", f.orgID, concurrentEmail, "signup", "292928")
		f.exec(`UPDATE verifications SET application_id = ? WHERE id = ?`, f.appID, concurrentCodeID)
		concurrentUsernames := []string{
			"v30-signup-ca-" + uuid.NewString()[:10],
			"v30-signup-cb-" + uuid.NewString()[:10],
		}
		clients := []*v30HTTPClient{anon, f.newClient()}
		start := make(chan struct{})
		statuses := make([]int, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				status, body, err := clients[i].do(http.MethodPost, "/api/v1/auth/signup", map[string]any{
					"organizationSlug": f.orgSlug,
					"signupAppId":      "v30-verify-app",
					"username":         concurrentUsernames[i],
					"password":         v30InitialPassword,
					"email":            concurrentEmail,
					"verificationCode": "292928",
				})
				if err != nil {
					errs[i] = err
					return
				}
				statuses[i] = status
				if status >= 500 {
					errs[i] = fmt.Errorf("status %d: %s", status, body)
				}
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range errs {
			require.NoError(t, errs[i])
		}
		created := 0
		for _, status := range statuses {
			if status == http.StatusCreated {
				created++
			}
		}
		require.Equal(t, 1, created, "exactly one signup may use the code; statuses=%v", statuses)
		require.Equal(t, "consumed", f.codeStatus(concurrentCodeID))
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM user_profiles WHERE email = ?`, concurrentEmail),
			"losing signup must roll back its user/profile and code update")
		for _, username := range concurrentUsernames {
			var userID string
			var scanErr error
			if f.db.driver == "pg" {
				userID, scanErr = db.scanText(ctx, db.normalize(`SELECT id::text FROM users WHERE organization_id = ? AND username = ?`), f.orgID, username)
			} else {
				userID, scanErr = db.scanText(ctx, db.normalize(`SELECT id FROM users WHERE organization_id = ? AND username = ?`), f.orgID, username)
			}
			if scanErr == nil && userID != "" {
				f.users["signup-concurrent-"+username] = v30HTTPUser{id: userID, username: username, email: concurrentEmail}
			}
		}

		idExpression := "id"
		if f.db.driver == "pg" {
			idExpression = "id::text"
		}
		userID, err := f.db.scanText(f.ctx, f.db.normalize(`SELECT `+idExpression+` FROM users WHERE organization_id = ? AND username = ?`), f.orgID, username)
		require.NoError(t, err)
		u := v30HTTPUser{id: userID, username: username, email: email}
		f.users["signup"] = u
		f.requirePasswordLogin(u, v30InitialPassword, true)

		// Signup consumes the code and creates the user/profile in one
		// transaction. A case-folded duplicate must roll back both the user row
		// and code consumption, not merely fail after committing the account.
		dupUsername := "v30-signup-dup-" + uuid.NewString()[:10]
		dupCodeID := f.insertCode("", f.orgID, strings.ToUpper(email), "signup", "282828")
		f.exec(`UPDATE verifications SET application_id = ? WHERE id = ?`, f.appID, dupCodeID)
		status, body = anon.post("/api/v1/auth/signup", map[string]any{
			"organizationSlug": f.orgSlug,
			"signupAppId":      "v30-verify-app",
			"username":         dupUsername,
			"password":         v30InitialPassword,
			"email":            strings.ToUpper(email),
			"verificationCode": "282828",
		})
		require.Equal(t, http.StatusConflict, status, string(body))
		require.Contains(t, string(body), "email_conflict")
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, f.orgID, dupUsername))
		require.Equal(t, "pending", f.codeStatus(dupCodeID), "failed duplicate signup must not consume the verification code")
	})

	t.Run("invitation signup duplicate email rolls back user and keeps invitation pending", func(t *testing.T) {
		existing := f.users["otp"]
		invitationID := uuid.NewString()
		invitationCode := "invite-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
		invitedEmail := strings.ToUpper(existing.email)
		expiresAt := `NOW() + INTERVAL '1 day'`
		emptyUUIDs := `'{}'`
		if f.db.driver == "mysql" {
			expiresAt = `DATE_ADD(NOW(6), INTERVAL 1 DAY)`
			emptyUUIDs = `JSON_ARRAY()`
		}
		f.exec(`INSERT INTO invitations
			(id, organization_id, email, code, role_ids, group_ids, status, expires_at, revision)
			VALUES (?, ?, ?, ?, `+emptyUUIDs+`, `+emptyUUIDs+`, 'pending', `+expiresAt+`, 1)`,
			invitationID, f.orgID, invitedEmail, invitationCode)

		username := "v30-invite-dup-" + uuid.NewString()[:10]
		codeID := f.insertCode("", f.orgID, invitedEmail, "signup", "292929")
		f.exec(`UPDATE verifications SET application_id = ? WHERE id = ?`, f.appID, codeID)
		status, body := anon.post("/api/v1/auth/signup", map[string]any{
			"organizationSlug": f.orgSlug,
			"signupAppId":      "v30-verify-app",
			"username":         username,
			"password":         v30InitialPassword,
			"email":            invitedEmail,
			"verificationCode": "292929",
			"invitationCode":   invitationCode,
		})
		require.Equal(t, http.StatusConflict, status, string(body))
		require.Contains(t, string(body), "email_conflict")
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND username = ?`, f.orgID, username))
		require.Equal(t, "pending", f.codeStatus(codeID))
		invitationStatus, scanErr := f.db.scanText(f.ctx, f.db.normalize(`SELECT status FROM invitations WHERE id = ?`), invitationID)
		require.NoError(t, scanErr)
		require.Equal(t, "pending", invitationStatus)
	})

	t.Run("public preflight does not consume password reset proof", func(t *testing.T) {
		u := f.users["preflight-reset"]
		code := "515151"
		id := f.insertCode(u.id, f.orgID, u.email, "password_reset", code)
		payload := map[string]any{
			"organizationId": f.orgID, "type": "email", "recipient": u.email,
			"code": code, "purpose": "password_reset",
		}
		status, body := anon.post("/api/v1/auth/verification-code/verify", payload)
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id),
			"preflight must not move a business proof to a state its consumer cannot read")

		status, body = anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.email, code, v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(id))
		f.requirePasswordLogin(u, v30ResetPassword, true)
	})

	t.Run("shared phone reset is refused without consuming code or changing password", func(t *testing.T) {
		u := f.users["shared-a"]
		id := f.insertCode(u.id, f.orgID, u.phone, "password_reset", "666666")
		status, body := anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.phone, "666666", v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
		f.requirePasswordLogin(u, v30InitialPassword, true)
	})

	t.Run("management contact verification enforces users write and target subject", func(t *testing.T) {
		admin := f.login(f.users["contact-admin"].username, v30InitialPassword)
		unauthorized := f.login(f.users["contact-unauthorized"].username, v30InitialPassword)
		target := f.users["contact-target"]
		other := f.users["contact-other"]
		sendPath := "/api/v1/users/" + target.id + "/contact-verification/send?organizationId=" + f.orgID
		verifyPath := "/api/v1/users/" + target.id + "/contact-verification/verify?organizationId=" + f.orgID

		status, body := unauthorized.post(sendPath, map[string]any{"channel": "email"})
		require.Equal(t, http.StatusForbidden, status, string(body))

		f.exec(`UPDATE user_profiles SET email_verified = false WHERE user_id = ?`, target.id)
		captchaID, captchaAnswer := f.solveCaptcha(admin, captchaStore)
		status, body = admin.post(sendPath, map[string]any{
			"channel": "email", "captchaId": captchaID, "captchaToken": captchaAnswer,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		code := smtpSink.waitCode(t)
		status, body = admin.post(verifyPath, map[string]any{"channel": "email", "code": code})
		require.Equal(t, http.StatusOK, status, string(body))
		verified, err := f.db.scanInt(f.ctx, f.db.normalize(`SELECT CASE WHEN email_verified THEN 1 ELSE 0 END FROM user_profiles WHERE user_id = ?`), target.id)
		require.NoError(t, err)
		require.Equal(t, 1, verified)

		// Shared phone numbers make the recipient identical across accounts;
		// only the code's trusted user_id may decide which profile is marked.
		sharedPhone := "+86136" + digitsFromSuffix(suffix, 8)
		for _, id := range []string{target.id, other.id} {
			f.exec(`UPDATE user_profiles SET phone = ?, phone_verified = false WHERE user_id = ?`, sharedPhone, id)
		}
		codeID := f.insertCode(target.id, f.orgID, sharedPhone, "contact_verification", "464646")
		otherVerifyPath := "/api/v1/users/" + other.id + "/contact-verification/verify?organizationId=" + f.orgID
		status, body = admin.post(otherVerifyPath, map[string]any{"channel": "phone", "code": "464646"})
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(codeID))
		otherVerified, err := f.db.scanInt(f.ctx, f.db.normalize(`SELECT CASE WHEN phone_verified THEN 1 ELSE 0 END FROM user_profiles WHERE user_id = ?`), other.id)
		require.NoError(t, err)
		require.Equal(t, 0, otherVerified)

		status, body = admin.post(verifyPath, map[string]any{"channel": "phone", "code": "464646"})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(codeID))
		targetVerified, err := f.db.scanInt(f.ctx, f.db.normalize(`SELECT CASE WHEN phone_verified THEN 1 ELSE 0 END FROM user_profiles WHERE user_id = ?`), target.id)
		require.NoError(t, err)
		require.Equal(t, 1, targetVerified)
	})

	t.Run("management contact purposes cannot be exchanged and concurrent verification has one winner", func(t *testing.T) {
		admin := f.login(f.users["contact-admin"].username, v30InitialPassword)
		target := f.users["contact-target"]
		verifyPath := "/api/v1/users/" + target.id + "/contact-verification/verify?organizationId=" + f.orgID
		profilePath := "/api/v1/users/" + target.id + "/profile?organizationId=" + f.orgID
		f.exec(`UPDATE user_profiles SET email_verified = false WHERE user_id = ?`, target.id)

		bindingID := f.insertCode(target.id, f.orgID, target.email, "contact_binding", "474747")
		status, body := admin.post(verifyPath, map[string]any{"channel": "email", "code": "474747"})
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(bindingID))
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM user_profiles WHERE user_id = ? AND email_verified = `+fmt.Sprint(trueValue(f.db.driver)), target.id))

		verificationID := f.insertCode(target.id, f.orgID, target.email, "contact_verification", "484848")
		status, body = admin.put(profilePath, map[string]any{
			"email": target.email, "verificationCode": "484848",
		})
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(verificationID))

		// The correct purpose remains usable, proving the earlier rejections
		// were purpose isolation rather than a poisoned recipient/limiter.
		status, body = admin.post(verifyPath, map[string]any{"channel": "email", "code": "484848"})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(verificationID))

		f.exec(`UPDATE user_profiles SET email_verified = false WHERE user_id = ?`, target.id)
		concurrentID := f.insertCode(target.id, f.orgID, target.email, "contact_verification", "494949")
		start := make(chan struct{})
		statuses := make([]int, 2)
		concurrentBodies := make([]string, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				status, body, err := admin.do(http.MethodPost, verifyPath, map[string]any{"channel": "email", "code": "494949"})
				if err != nil {
					errs[i] = err
					return
				}
				concurrentBodies[i] = string(body)
				if status >= 500 {
					errs[i] = fmt.Errorf("status %d: %s", status, body)
				}
				statuses[i] = status
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range errs {
			require.NoError(t, errs[i])
		}
		successes := 0
		for _, status := range statuses {
			if status == http.StatusOK {
				successes++
			} else {
				require.GreaterOrEqual(t, status, 400)
				require.Less(t, status, 500)
			}
		}
		require.Equal(t, 1, successes, "statuses=%v bodies=%v", statuses, concurrentBodies)
		require.Equal(t, "consumed", f.codeStatus(concurrentID))
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM user_profiles WHERE user_id = ? AND email_verified = `+fmt.Sprint(trueValue(f.db.driver)), target.id))
	})

	t.Run("MFA setup code is bound to target user and destination proof cannot verify another email", func(t *testing.T) {
		a := f.users["mfa-setup-a"]
		b := f.users["mfa-setup-b"]
		// B starts with an unverified profile address. A code issued for A must
		// not enable B's factor nor mark B's own address verified.
		f.exec(`UPDATE user_profiles SET email_verified = false WHERE user_id = ?`, b.id)
		clientA := f.login(a.username, v30InitialPassword)
		clientB := f.login(b.username, v30InitialPassword)
		captchaID, captchaAnswer := f.solveCaptcha(clientA, captchaStore)
		status, body := clientA.post("/api/v1/auth/mfa-setup/send-code", map[string]any{
			"mfaType": "email", "dest": a.email, "captchaId": captchaID, "captchaToken": captchaAnswer,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		code := smtpSink.waitCode(t)
		idExpression := "id"
		if f.db.driver == "pg" {
			idExpression = "id::text"
		}
		codeID, scanErr := f.db.scanText(f.ctx, f.db.normalize(`SELECT `+idExpression+` FROM verifications
			WHERE organization_id = ? AND recipient = ? AND purpose = 'mfa_setup'
			ORDER BY created_at DESC LIMIT 1`), f.orgID, a.email)
		require.NoError(t, scanErr)
		status, body = clientB.post("/api/v1/auth/mfa-setup/verify", map[string]any{
			"mfaType": "email", "dest": a.email, "passcode": code,
		})
		require.Equal(t, http.StatusBadRequest, status, string(body))
		require.Equal(t, "pending", f.codeStatus(codeID))

		// A matching subject passes 验证 without consuming the row, and terminal
		// enable consumes it in the same transaction as the factor/profile write.
		status, body = clientA.post("/api/v1/auth/mfa-setup/verify", map[string]any{
			"mfaType": "email", "dest": a.email, "passcode": code,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(codeID))
		status, body = clientA.post("/api/v1/auth/mfa-setup/enable", map[string]any{
			"mfaType": "email", "dest": a.email, "passcode": code, "recoveryCodes": []string{"recovery-v30-a"},
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(codeID))

		// A separate code for a different destination must not set B's original
		// unverified profile email flag when B enables that MFA destination.
		otherEmail := "mfa-setup-other-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10] + "@example.test"
		codeB := f.insertCode(b.id, f.orgID, otherEmail, "mfa_setup", "353535")
		status, body = clientB.post("/api/v1/auth/mfa-setup/enable", map[string]any{
			"mfaType": "email", "dest": otherEmail, "passcode": "353535", "recoveryCodes": []string{"recovery-v30-b"},
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(codeB))
		verified, scanErr := f.db.scanInt(f.ctx, f.db.normalize(`SELECT CASE WHEN email_verified THEN 1 ELSE 0 END FROM user_profiles WHERE user_id = ?`), b.id)
		require.NoError(t, scanErr)
		require.Equal(t, 0, verified, "another destination's setup proof must not verify the stored profile email")
	})

	t.Run("admin contact binding proof follows target user and is consumed by profile write", func(t *testing.T) {
		target := f.users["contact-bind"]
		other := f.users["contact-other"]
		admin := f.login(f.users["contact-admin"].username, v30InitialPassword)
		newEmail := "admin-bound-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10] + "@example.test"
		sendPath := "/api/v1/users/" + target.id + "/contact-verification/send?organizationId=" + f.orgID
		profilePath := "/api/v1/users/" + target.id + "/profile?organizationId=" + f.orgID

		captchaID, captchaAnswer := f.solveCaptcha(admin, captchaStore)
		status, body := admin.post(sendPath, map[string]any{
			"channel": "email", "destination": newEmail,
			"captchaId": captchaID, "captchaToken": captchaAnswer,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		code := smtpSink.waitCode(t)
		codeID := f.latestVerificationID(newEmail, "contact_binding")

		// A proof issued for the target cannot be consumed by updating another
		// account even when that account has the same requested email.
		otherProfilePath := "/api/v1/users/" + other.id + "/profile?organizationId=" + f.orgID
		status, body = admin.put(otherProfilePath, map[string]any{
			"email": newEmail, "verificationCode": code,
		})
		require.NotEqual(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(codeID))

		status, body = admin.put(profilePath, map[string]any{
			"email": newEmail, "verificationCode": code,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(codeID))
		verified := f.count(`SELECT COUNT(*) FROM user_profiles WHERE user_id = ? AND email = ? AND email_verified = `+fmt.Sprint(trueValue(f.db.driver)), target.id, newEmail)
		require.Equal(t, 1, verified)

		status, body = admin.put(profilePath, map[string]any{
			"email": "replayed-" + newEmail, "verificationCode": code,
		})
		require.NotEqual(t, http.StatusOK, status, string(body))
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM user_profiles WHERE user_id = ? AND email = ?`, target.id, "replayed-"+newEmail))
	})

	t.Run("cross purpose rejection does not consume the original login proof", func(t *testing.T) {
		u := f.users["cross-purpose"]
		id := f.insertCode(u.id, f.orgID, u.email, "login", "767676")
		status, body := anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.email, "767676", v30ResetPassword))
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "pending", f.codeStatus(id))
		loginOTP(u, "email", u.email, "767676", true)
		require.Equal(t, "consumed", f.codeStatus(id))

		// A consumed login proof cannot be replayed as a profile binding even
		// for the same user, recipient and organization.
		admin := f.login(f.users["contact-admin"].username, v30InitialPassword)
		profilePath := "/api/v1/users/" + u.id + "/profile?organizationId=" + f.orgID
		status, body = admin.put(profilePath, map[string]any{
			"email": u.email, "verificationCode": "767676",
		})
		require.NotEqual(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(id))

		// Conversely, a pending contact_binding proof cannot authorize a
		// password reset and must remain pending for its intended profile flow.
		bindingID := f.insertCode(u.id, f.orgID, u.email, "contact_binding", "767677")
		status, body = anon.post("/api/v1/auth/password/reset", f.resetBody(u.username, u.email, "767677", v30OtherPassword))
		require.Equal(t, http.StatusOK, status, string(body), "reset API keeps its generic response for invalid proofs")
		require.Equal(t, "pending", f.codeStatus(bindingID))
		f.requirePasswordLogin(u, v30InitialPassword, true)
	})

	t.Run("same binding code concurrent profile writes have one winner", func(t *testing.T) {
		u := f.users["concurrent-profile"]
		admin := f.login(f.users["contact-admin"].username, v30InitialPassword)
		newEmail := "concurrent-binding-" + suffix + "@example.test"
		codeID := f.insertCode(u.id, f.orgID, newEmail, "contact_binding", "787878")
		path := "/api/v1/users/" + u.id + "/profile?organizationId=" + f.orgID
		displayNames := []string{"Concurrent A", "Concurrent B"}
		start := make(chan struct{})
		statuses := make([]int, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range displayNames {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				status, body, err := admin.do(http.MethodPut, path, map[string]any{
					"email": newEmail, "displayName": displayNames[i], "verificationCode": "787878",
				})
				if err != nil {
					errs[i] = err
					return
				}
				statuses[i] = status
				if status >= 500 {
					errs[i] = fmt.Errorf("status %d: %s", status, body)
				}
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range errs {
			require.NoError(t, errs[i])
		}
		require.Equal(t, "consumed", f.codeStatus(codeID))
		success := 0
		for i, status := range statuses {
			if status == http.StatusOK {
				success++
				continue
			}
			require.GreaterOrEqual(t, status, 400, "losing request %d must be a business rejection", i)
			require.Less(t, status, 500, "losing request %d must not be an internal error", i)
		}
		require.Equal(t, 1, success, "exactly one profile write may claim the code; statuses=%v", statuses)
		storedEmail, scanErr := f.db.scanText(f.ctx, f.db.normalize(`SELECT email FROM user_profiles WHERE user_id = ?`), u.id)
		require.NoError(t, scanErr)
		require.Equal(t, newEmail, storedEmail)
		storedName, scanErr := f.db.scanText(f.ctx, f.db.normalize(`SELECT display_name FROM user_profiles WHERE user_id = ?`), u.id)
		require.NoError(t, scanErr)
		require.Contains(t, displayNames, storedName)
		winnerName := storedName
		for i, status := range statuses {
			if status != http.StatusOK {
				require.NotEqual(t, displayNames[i], winnerName, "a rejected transaction must not leave its display-name write behind")
			}
		}
	})

	t.Run("admin phone binding normalizes ISO country selector and verifies target", func(t *testing.T) {
		u := f.users["contact-target"]
		admin := f.login(f.users["contact-admin"].username, v30InitialPassword)
		sendPath := "/api/v1/users/" + u.id + "/contact-verification/send?organizationId=" + f.orgID
		// Distinct from the shared phone assigned by the preceding management
		// contact-verification subtest for this same target user.
		phone := "135" + digitsFromSuffix(suffix, 8)
		e164Phone := "+86" + phone
		captchaID, captchaAnswer := f.solveCaptcha(admin, captchaStore)
		status, body := admin.post(sendPath, map[string]any{
			"channel": "phone", "destination": phone, "countryCode": "CN",
			"captchaId": captchaID, "captchaToken": captchaAnswer,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		_, code := smsSink.wait(t)
		codeID := f.latestVerificationID(e164Phone, "contact_binding")
		profilePath := "/api/v1/users/" + u.id + "/profile?organizationId=" + f.orgID
		status, body = admin.put(profilePath, map[string]any{
			"email": u.email, "phone": e164Phone, "countryCode": "CN",
			"verificationCode": code, "verificationChannel": "phone",
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(codeID))
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM user_profiles
			WHERE user_id = ? AND phone = ? AND phone_verified = `+fmt.Sprint(trueValue(f.db.driver)), u.id, e164Phone))
	})

	t.Run("uploaded object owner and business read matrix over real HTTP", func(t *testing.T) {
		owner := f.users["object-owner"]
		other := f.users["object-other"]
		reader := f.users["object-reader"]
		objectID := uuid.NewString()
		objectKey := "organizations/" + f.orgID + "/uploads/" + objectID + ".png"
		body := []byte("v30-private-object-" + suffix)
		f.exec(`INSERT INTO resources
			(id, organization_id, created_by, name, display_name, type, tag, file_path, file_size, mime_type)
			VALUES (?, ?, ?, ?, 'private.png', 'file', 'id-card-front', ?, ?, 'image/png')`,
			objectID, f.orgID, owner.id, objectKey, objectKey, len(body))
		absolute := filepath.Join(uploadDir, filepath.FromSlash(objectKey))
		require.NoError(t, os.MkdirAll(filepath.Dir(absolute), 0o755))
		require.NoError(t, os.WriteFile(absolute, body, 0o600))
		path := "/uploads/" + objectKey

		status, raw := anon.get(path)
		require.Equal(t, http.StatusNotFound, status, string(raw))

		ownerClient := f.login(owner.username, v30InitialPassword)
		status, raw = ownerClient.get(path)
		require.Equal(t, http.StatusOK, status, string(raw))
		require.Equal(t, body, raw)

		otherClient := f.login(other.username, v30InitialPassword)
		status, raw = otherClient.get(path)
		require.Equal(t, http.StatusForbidden, status, string(raw))
		require.NotContains(t, string(raw), string(body))

		readerClient := f.login(reader.username, v30InitialPassword)
		status, raw = readerClient.get(path)
		require.Equal(t, http.StatusOK, status, string(raw))
		require.Equal(t, body, raw)
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM records
			WHERE organization_id = ? AND action = 'resources.sensitive_read'
			  AND resource_id = ? AND actor_id = ?`, f.orgID, objectID, owner.id))
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM records
			WHERE organization_id = ? AND action = 'resources.sensitive_read'
			  AND resource_id = ? AND actor_id = ?`, f.orgID, objectID, reader.id))
		require.Equal(t, 0, f.count(`SELECT COUNT(*) FROM records
			WHERE organization_id = ? AND action = 'resources.sensitive_read'
			  AND resource_id = ? AND actor_id = ?`, f.orgID, objectID, other.id),
			"denied reads must not produce a success audit event")

		rangeReq, reqErr := http.NewRequest(http.MethodGet, server.URL+path, nil)
		require.NoError(t, reqErr)
		rangeReq.Header.Set("Range", "bytes=0-7")
		rangeResp, reqErr := ownerClient.client.Do(rangeReq)
		require.NoError(t, reqErr)
		rangeBody, readErr := io.ReadAll(rangeResp.Body)
		_ = rangeResp.Body.Close()
		require.NoError(t, readErr)
		require.Equal(t, http.StatusPartialContent, rangeResp.StatusCode, string(rangeBody))
		require.Equal(t, body[:8], rangeBody)
		require.Equal(t, "bytes 0-7/"+strconv.Itoa(len(body)), rangeResp.Header.Get("Content-Range"))
		require.Equal(t, "private, no-store", rangeResp.Header.Get("Cache-Control"))

		// A legacy row without uploader attribution cannot use the owner path;
		// the same ordinary user without users:read remains forbidden.
		legacyID := uuid.NewString()
		legacyKey := "organizations/" + f.orgID + "/uploads/" + legacyID + ".png"
		f.exec(`INSERT INTO resources
			(id, organization_id, created_by, name, display_name, type, tag, file_path, file_size, mime_type)
			VALUES (?, ?, NULL, ?, 'legacy.png', 'file', 'id-card-front', ?, ?, 'image/png')`,
			legacyID, f.orgID, legacyKey, legacyKey, len(body))
		legacyPath := "/uploads/" + legacyKey
		absolute = filepath.Join(uploadDir, filepath.FromSlash(legacyKey))
		require.NoError(t, os.MkdirAll(filepath.Dir(absolute), 0o755))
		require.NoError(t, os.WriteFile(absolute, body, 0o600))
		status, raw = ownerClient.get(legacyPath)
		require.Equal(t, http.StatusForbidden, status, string(raw))

		// A syntactically valid key from another organization must be rejected by
		// cross-tenant authorization before any resource/storage lookup.
		foreignID := uuid.NewString()
		foreignKey := "organizations/" + f.otherID + "/uploads/" + foreignID + ".png"
		status, raw = ownerClient.get("/uploads/" + foreignKey)
		require.Equal(t, http.StatusForbidden, status, string(raw))

		// A platform administrator follows the same ScopeAuthorizer boundary:
		// a targeted grant for the source tenant does not cover the target.
		platformClient := f.login(f.users["object-platform"].username, v30InitialPassword)
		status, raw = platformClient.get(path)
		require.Equal(t, http.StatusOK, status, string(raw), "source-targeted scope can read source object")
		status, raw = platformClient.get("/uploads/" + foreignKey)
		require.Equal(t, http.StatusForbidden, status, string(raw))

		// The other organization owns the foreign key but has no matching
		// resource row. Seed the exact target metadata and bytes, then expand
		// the platform scope to all. The historical NULL created_by row must
		// still be readable only through target-enforcer users/read + ReBAC.
		f.exec(`INSERT INTO resources
			(id, organization_id, created_by, name, display_name, type, tag, file_path, file_size, mime_type)
			VALUES (?, ?, NULL, ?, 'foreign.png', 'file', 'id-card-front', ?, ?, 'image/png')`,
			foreignID, f.otherID, foreignKey, foreignKey, len(body))
		absolute = filepath.Join(uploadDir, filepath.FromSlash(foreignKey))
		require.NoError(t, os.MkdirAll(filepath.Dir(absolute), 0o755))
		require.NoError(t, os.WriteFile(absolute, body, 0o600))
		f.exec(`UPDATE platform_admin_scopes SET scope_type = 'all', target_tenants = `+emptyTenants+` WHERE id = ?`, objectPlatformScopeID)
		// Create a distinct model/enforcer for f.otherID with the same role grant.
		otherObjectModelID, otherObjectEnforcerID = uuid.NewString(), uuid.NewString()
		otherSlug := "v30-other-" + suffix
		f.exec(`INSERT INTO models (id, organization_id, name, display_name, model_text)
			VALUES (?, ?, 'v30-object-other-model', 'Object Other Model', ?)`, otherObjectModelID, f.otherID, roleVerifyModel)
		f.exec(`INSERT INTO enforcers (id, organization_id, name, display_name, model_id, is_enabled)
			VALUES (?, ?, 'v30-object-other-enforcer', 'Object Other Enforcer', ?, true)`, otherObjectEnforcerID, f.otherID, otherObjectModelID)
		f.exec(`INSERT INTO casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3)
			VALUES (?, ?, 'p', ?, ?, 'users', 'read')`, uuid.NewString(), otherObjectEnforcerID, f.users["object-platform"].username, otherSlug)
		status, raw = platformClient.get("/uploads/" + foreignKey)
		require.Equal(t, http.StatusOK, status, string(raw))
		require.Equal(t, body, raw)
		require.Equal(t, 1, f.count(`SELECT COUNT(*) FROM records
			WHERE organization_id = ? AND action = 'resources.sensitive_read'
			  AND resource_id = ? AND actor_id = ?`, f.otherID, foreignID, f.users["object-platform"].id),
			"cross-tenant object audit must belong to the target organization and trusted actor")

		// Revoking the owner's session must be visible through the cached-session
		// activity check on the very next request. The unauthenticated private
		// object is deliberately indistinguishable from a missing object.
		sessionIDColumn := "id"
		if db.driver == "pg" {
			sessionIDColumn = "id::text"
		}
		ownerSessionID, scanErr := db.scanText(ctx, db.normalize(`SELECT `+sessionIDColumn+`
			FROM sessions WHERE user_id = ? AND revoked_at IS NULL ORDER BY created_at DESC LIMIT 1`), owner.id)
		require.NoError(t, scanErr)
		f.exec(`UPDATE sessions SET session_state = 'revoked', revoked_at = NOW() WHERE id = ?`, ownerSessionID)
		status, raw = ownerClient.get(path)
		require.Equal(t, http.StatusNotFound, status, string(raw))
		require.NotContains(t, string(raw), string(body))
	})

	t.Run("same email across tenants authenticates and resets only within trusted organization", func(t *testing.T) {
		a := f.users["cross-tenant-a"]
		sharedEmail := "Cross.Tenant-" + suffix + "@Example.test"
		f.exec(`UPDATE user_profiles SET email = ?, email_verified = true WHERE user_id = ?`, strings.ToLower(sharedEmail), a.id)
		b := v30HTTPUser{
			id: uuid.NewString(), username: "v30-cross-tenant-b-" + suffix, email: strings.ToUpper(sharedEmail),
		}
		f.users["cross-tenant-b"] = b
		f.exec(`INSERT INTO users (id, organization_id, username, user_type, status, is_admin, is_verified)
			VALUES (?, ?, ?, 'human', 'active', false, true)`, b.id, f.otherID, b.username)
		f.exec(`INSERT INTO user_credentials (user_id, password_hash, password_algo, password_updated_at, need_update_password)
			VALUES (?, ?, 'argon2id', NOW(), false)`, b.id, passwordHash)
		f.exec(`INSERT INTO user_profiles (user_id, organization_id, email, email_verified)
			VALUES (?, ?, ?, true)`, b.id, f.otherID, b.email)

		// Both organizations may hold the same email, including case variants,
		// but an email identifier resolves only inside the submitted trusted
		// organization scope. Passwords remain independent per account.
		loginWithEmail := func(orgSlug, password string) bool {
			client := f.newClient()
			status, body := client.post("/api/v1/auth/login", map[string]any{
				"organizationSlug": orgSlug, "applicationId": f.appID,
				"username": sharedEmail, "password": password,
			})
			if status == http.StatusOK {
				return true
			}
			require.Equal(t, http.StatusUnauthorized, status, string(body))
			return false
		}
		require.True(t, loginWithEmail(f.orgSlug, v30InitialPassword))
		otherAppID := uuid.NewString()
		f.exec(`INSERT INTO applications (id, organization_id, slug, display_name, category, app_type, status, client_id)
			VALUES (?, ?, 'v30-cross-tenant-app', 'V30 Cross Tenant App', 'identity', 'web', 'active', ?)`,
			otherAppID, f.otherID, "v30-cross-client-"+suffix)
		otherLogin := func(password string) (int, []byte) {
			client := f.newClient()
			return client.post("/api/v1/auth/login", map[string]any{
				"organizationSlug": "v30-other-" + suffix, "applicationId": otherAppID,
				"username": sharedEmail, "password": password,
			})
		}
		status, body := otherLogin(v30InitialPassword)
		require.Equal(t, http.StatusOK, status, string(body))

		codeID := f.insertCode(a.id, f.orgID, strings.ToLower(sharedEmail), "password_reset", "434343")
		status, body = anon.post("/api/v1/auth/password/reset", map[string]any{
			"organizationSlug": f.orgSlug, "username": a.username,
			"verificationCode": "434343", "newPassword": v30ResetPassword,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		require.Equal(t, "consumed", f.codeStatus(codeID))
		require.True(t, loginWithEmail(f.orgSlug, v30ResetPassword))
		require.False(t, loginWithEmail(f.orgSlug, v30InitialPassword))

		status, body = otherLogin(v30InitialPassword)
		require.Equal(t, http.StatusOK, status, "reset in organization A must not change organization B: %s", string(body))
		status, body = otherLogin(v30ResetPassword)
		require.Equal(t, http.StatusUnauthorized, status, string(body))

		// A's reset code cannot be replayed against B even when B supplies its
		// own username and organization. The code remains consumed in A.
		status, body = anon.post("/api/v1/auth/password/reset", map[string]any{
			"organizationSlug": "v30-other-" + suffix, "username": b.username,
			"verificationCode": "434343", "newPassword": v30OtherPassword,
		})
		require.Equal(t, http.StatusOK, status, string(body))
		status, body = otherLogin(v30InitialPassword)
		require.Equal(t, http.StatusOK, status, "cross-tenant replay must not change B: %s", string(body))
	})

	t.Run("same code concurrent resets cannot install two passwords", func(t *testing.T) {
		u := f.users["concurrent"]
		id := f.insertCode(u.id, f.orgID, u.email, "password_reset", "777777")
		clients := []*v30HTTPClient{f.newClient(), f.newClient()}
		passwords := []string{v30ResetPassword, v30OtherPassword}
		start := make(chan struct{})
		statuses := make([]int, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range clients {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				status, body, err := clients[i].do(http.MethodPost, "/api/v1/auth/password/reset",
					f.resetBody(u.username, u.email, "777777", passwords[i]))
				if err != nil {
					errs[i] = err
					return
				}
				statuses[i] = status
				if status >= 500 {
					errs[i] = fmt.Errorf("status %d: %s", status, body)
				}
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range errs {
			require.NoError(t, errs[i])
		}
		require.Equal(t, "consumed", f.codeStatus(id))
		firstOK := f.passwordLoginOK(u, v30ResetPassword)
		secondOK := f.passwordLoginOK(u, v30OtherPassword)
		require.NotEqual(t, firstOK, secondOK, "exactly one concurrent reset must win; statuses=%v", statuses)
		f.requirePasswordLogin(u, v30InitialPassword, false)
	})
}

func (f *v30HTTPFixture) exec(query string, args ...any) {
	f.t.Helper()
	require.NoError(f.t, f.db.Exec(f.ctx, query, args...))
}

func (f *v30HTTPFixture) insertCode(userID, orgID, recipient, purpose, code string) string {
	f.t.Helper()
	id := uuid.NewString()
	expires := `NOW() + INTERVAL '10' MINUTE`
	if f.db.driver == "mysql" {
		expires = `NOW(6) + INTERVAL 10 MINUTE`
	}
	verificationType := "email"
	if strings.HasPrefix(recipient, "+") {
		verificationType = "phone"
	}
	f.exec(`INSERT INTO verifications
		(id, organization_id, type, purpose, user_id, recipient, code, status, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', `+expires+`, NOW())`,
		id, orgID, verificationType, purpose, nullableContact(userID), recipient, code)
	return id
}

func (f *v30HTTPFixture) count(query string, args ...any) int {
	f.t.Helper()
	value, err := f.db.scanInt(f.ctx, f.db.normalize(query), args...)
	require.NoError(f.t, err)
	return value
}

func emptyTextArray(driver string) any {
	if driver == "mysql" {
		return "[]"
	}
	return "{}"
}

func trueValue(driver string) any {
	if driver == "mysql" {
		return 1
	}
	return true
}

func (f *v30HTTPFixture) latestVerificationID(recipient, purpose string) string {
	f.t.Helper()
	idExpression := "id"
	if f.db.driver == "pg" {
		idExpression = "id::text"
	}
	id, err := f.db.scanText(f.ctx, f.db.normalize(`SELECT `+idExpression+` FROM verifications
		WHERE organization_id = ? AND recipient = ? AND purpose = ?
		ORDER BY created_at DESC LIMIT 1`), f.orgID, recipient, purpose)
	require.NoError(f.t, err)
	return id
}

func (f *v30HTTPFixture) codeStatus(id string) string {
	f.t.Helper()
	require.NotNil(f.t, f.db.scanText, "driver text query reader is required")
	status, err := f.db.scanText(f.ctx, f.db.normalize(`SELECT status FROM verifications WHERE id = ?`), id)
	require.NoError(f.t, err)
	return status
}

func (f *v30HTTPFixture) resetBody(username, recipient, code, password string) map[string]any {
	return map[string]any{
		"organizationSlug": f.orgSlug,
		"username":         username,
		"verificationCode": code,
		"newPassword":      password,
	}
}

func (f *v30HTTPFixture) solveCaptcha(client *v30HTTPClient, store captcha.Store) (string, string) {
	f.t.Helper()
	status, body := client.get("/api/v1/auth/captcha?organizationId=" + f.orgID)
	require.Equal(f.t, http.StatusOK, status, string(body))
	var challenge struct {
		CaptchaID string `json:"captchaId"`
		ID        string `json:"id"`
	}
	require.NoError(f.t, json.Unmarshal(body, &challenge), string(body))
	id := challenge.CaptchaID
	if id == "" {
		id = challenge.ID
	}
	require.NotEmpty(f.t, id, string(body))
	answer, err := store.Get(f.ctx, id)
	require.NoError(f.t, err)
	return id, answer
}

func (c *v30HTTPClient) get(path string) (int, []byte) {
	if strings.HasPrefix(path, "/") {
		path = c.baseURL + path
	}
	resp, err := c.client.Get(path)
	if err != nil {
		return 0, []byte(err.Error())
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return resp.StatusCode, []byte(readErr.Error())
	}
	return resp.StatusCode, raw
}

func (f *v30HTTPFixture) newClient() *v30HTTPClient {
	f.t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(f.t, err)
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	csrf := primeCSRFCookie(f.t, client, f.baseURL)
	return &v30HTTPClient{t: f.t, client: client, csrf: csrf, baseURL: f.baseURL}
}

func (f *v30HTTPFixture) login(username, password string) *v30HTTPClient {
	f.t.Helper()
	c := f.newClient()
	status, body := c.post("/api/v1/auth/login", map[string]any{
		"organizationSlug": f.orgSlug,
		"applicationId":    f.appID,
		"username":         username,
		"password":         password,
	})
	require.Equal(f.t, http.StatusOK, status, string(body))
	return c
}

func (f *v30HTTPFixture) passwordLoginOK(u v30HTTPUser, password string) bool {
	c := f.newClient()
	status, _ := c.post("/api/v1/auth/login", map[string]any{
		"organizationSlug": f.orgSlug,
		"applicationId":    f.appID,
		"username":         u.username,
		"password":         password,
	})
	return status == http.StatusOK
}

func (f *v30HTTPFixture) requirePasswordLogin(u v30HTTPUser, password string, want bool) {
	f.t.Helper()
	got := f.passwordLoginOK(u, password)
	require.Equal(f.t, want, got, "password login result for %s", u.username)
}

func (c *v30HTTPClient) put(path string, body any) (int, []byte) {
	status, raw, err := c.do(http.MethodPut, path, body)
	if err != nil {
		return 0, []byte(err.Error())
	}
	return status, raw
}

func (c *v30HTTPClient) patch(path string, body any) (int, []byte) {
	status, raw, err := c.do(http.MethodPatch, path, body)
	if err != nil {
		return 0, []byte(err.Error())
	}
	return status, raw
}

func (c *v30HTTPClient) post(path string, body any) (int, []byte) {
	status, raw, err := c.do(http.MethodPost, path, body)
	if err != nil {
		return 0, []byte(err.Error())
	}
	return status, raw
}

func (c *v30HTTPClient) do(method, path string, body any) (int, []byte, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	if strings.HasPrefix(path, "/") {
		path = c.baseURL + path
	}
	req, err := http.NewRequest(method, path, bytes.NewReader(encoded))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
		id, idErr := uuid.NewV7()
		require.NoError(c.t, idErr)
		req.Header.Set("Idempotency-Key", id.String())
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, raw, err
}

func nullableContact(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func digitsFromSuffix(suffix string, n int) string {
	var b strings.Builder
	for _, r := range suffix {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
		if b.Len() == n {
			return b.String()
		}
	}
	for b.Len() < n {
		b.WriteByte('7')
	}
	return b.String()
}
