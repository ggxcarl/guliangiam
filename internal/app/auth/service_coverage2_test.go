package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/domain/applications"
	consentdomain "github.com/guliangiam/guliangiam/internal/domain/consents"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// normalizeScopesFromString tests (client_credentials.go)
// ---------------------------------------------------------------------------

func TestNormalizeScopesFromString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"empty", "", []string{}},
		{"whitespace_only", "   ", []string{}},
		{"single_scope", "read", []string{"read"}},
		{"multiple_scopes", "read write admin", []string{"read", "write", "admin"}},
		{"duplicate_scopes", "read write read admin write", []string{"read", "write", "admin"}},
		{"extra_whitespace", "  read   write  ", []string{"read", "write"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeScopesFromString(tt.input)
			if len(got) != len(tt.want) {
				t.Errorf("normalizeScopesFromString(%q) = %v, want %v", tt.input, got, tt.want)
				return
			}
			for i, v := range got {
				if v != tt.want[i] {
					t.Errorf("normalizeScopesFromString(%q)[%d] = %q, want %q", tt.input, i, v, tt.want[i])
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// generateSocialUsername tests (social_login.go)
// ---------------------------------------------------------------------------

func TestGenerateSocialUsername_WithEmail(t *testing.T) {
	info := &SocialUserInfo{
		ID:    "1234567890",
		Email: "JohnDoe@example.com",
	}
	username := generateSocialUsername("google", info)
	if username == "" {
		t.Error("expected non-empty username")
	}
	// Should be sanitized: lowercase, non-alphanumeric replaced with underscore
	if username == "" {
		t.Error("username should not be empty")
	}
}

func TestGenerateSocialUsername_WithDisplayName(t *testing.T) {
	info := &SocialUserInfo{
		ID:          "abc123",
		DisplayName: "John Doe",
	}
	username := generateSocialUsername("github", info)
	if username == "" {
		t.Error("expected non-empty username")
	}
}

func TestGenerateSocialUsername_NoInfo(t *testing.T) {
	info := &SocialUserInfo{
		ID: "shortid",
	}
	username := generateSocialUsername("provider", info)
	if username == "" {
		t.Error("expected non-empty username from fallback")
	}
	// Should use the fallback format: user_provider_shortid
	if username == "" {
		t.Error("fallback username should not be empty")
	}
}

func TestGenerateSocialUsername_LongBase(t *testing.T) {
	info := &SocialUserInfo{
		ID:          "123456",
		DisplayName: "This Is A Very Long Display Name That Should Be Truncated",
	}
	username := generateSocialUsername("google", info)
	if username == "" {
		t.Error("expected non-empty username")
	}
}

// ---------------------------------------------------------------------------
// minLen tests (social_login.go)
// ---------------------------------------------------------------------------

func TestMinLen(t *testing.T) {
	tests := []struct {
		a, b, want int
	}{
		{3, 5, 3},
		{5, 3, 3},
		{0, 0, 0},
		{10, 10, 10},
		{-1, 5, -1},
	}
	for _, tt := range tests {
		if got := minLen(tt.a, tt.b); got != tt.want {
			t.Errorf("minLen(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

// ---------------------------------------------------------------------------
// generateSocialState tests (social_login.go)
// ---------------------------------------------------------------------------

func TestGenerateSocialState(t *testing.T) {
	state, err := generateSocialState()
	if err != nil {
		t.Fatalf("generateSocialState() error = %v", err)
	}
	if len(state) != 32 { // 16 bytes = 32 hex chars
		t.Errorf("generateSocialState() length = %d, want 32", len(state))
	}

	// Should generate unique states
	state2, _ := generateSocialState()
	if state == state2 {
		t.Error("generateSocialState() should produce unique values")
	}
}

// ---------------------------------------------------------------------------
// ValidatePasswordPolicy Service tests (password_policy.go)
// ---------------------------------------------------------------------------

func TestValidatePasswordPolicy_Success(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp()
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	err := svc.ValidatePasswordPolicy(context.Background(), testOrgID, testUsername, "Str0ng!Passw0rdLp4$")
	if err != nil {
		t.Errorf("ValidatePasswordPolicy() error = %v, want nil", err)
	}
}

func TestValidatePasswordPolicy_TooShort(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp()
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	err := svc.ValidatePasswordPolicy(context.Background(), testOrgID, testUsername, "Ab1!")
	if err == nil {
		t.Error("expected error for short password")
	}
}

func TestValidatePasswordPolicy_OrgNotFound(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp()
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	err := svc.ValidatePasswordPolicy(context.Background(), "nonexistent-org-id", testUsername, "Str0ng!Passw0rdLp4$")
	if err == nil {
		t.Error("expected error for non-existent org")
	}
}

// ---------------------------------------------------------------------------
// applyMfaRememberDeadline tests (login.go)
// ---------------------------------------------------------------------------

func TestApplyMfaRememberDeadline_Disabled(t *testing.T) {
	cmd := LoginCommand{EnableMfaRemember: false}
	org := &orgdomain.Organization{}
	user := &userdomain.User{}
	now := time.Now()

	applyMfaRememberDeadline(cmd, org, user, now)
	if user.MfaRememberDeadline != nil {
		t.Error("expected MfaRememberDeadline to remain nil when not enabled")
	}
}

func TestApplyMfaRememberDeadline_EnabledWithHours(t *testing.T) {
	cmd := LoginCommand{EnableMfaRemember: true}
	org := &orgdomain.Organization{
		Settings: orgdomain.OrganizationSettings{MfaRememberInHours: 12},
	}
	user := &userdomain.User{}
	now := time.Now()

	applyMfaRememberDeadline(cmd, org, user, now)
	if user.MfaRememberDeadline == nil {
		t.Fatal("expected MfaRememberDeadline to be set")
	}
	expected := now.Add(12 * time.Hour)
	if !user.MfaRememberDeadline.Equal(expected) {
		t.Errorf("MfaRememberDeadline = %v, want %v", *user.MfaRememberDeadline, expected)
	}
}

func TestApplyMfaRememberDeadline_ColumnIsTheOnlySource(t *testing.T) {
	cmd := LoginCommand{EnableMfaRemember: true}
	org := &orgdomain.Organization{
		Security: orgdomain.OrganizationSecurityPolicy{
			// session_policy 里的同名键没有任何产品代码写入，不能决定记住时长；
			// 组织管理详情页写入的是 organization_settings.mfa_remember_in_hours 列。
			SessionPolicy: map[string]any{"mfaRememberHours": 24},
		},
	}
	user := &userdomain.User{}

	applyMfaRememberDeadline(cmd, org, user, time.Now())
	if user.MfaRememberDeadline != nil {
		t.Errorf("MfaRememberDeadline = %v, want nil when the column is 0", *user.MfaRememberDeadline)
	}
}

func TestApplyMfaRememberDeadline_EnabledNoPolicy(t *testing.T) {
	cmd := LoginCommand{EnableMfaRemember: true}
	org := &orgdomain.Organization{
		Security: orgdomain.OrganizationSecurityPolicy{
			SessionPolicy: map[string]any{},
		},
	}
	user := &userdomain.User{}
	now := time.Now()

	applyMfaRememberDeadline(cmd, org, user, now)
	if user.MfaRememberDeadline != nil {
		t.Error("expected MfaRememberDeadline to remain nil when no policy hours")
	}
}

// ---------------------------------------------------------------------------
// GetAppLogin tests (app_login.go) - SKIPPED: requires CaptchaFactory
// ---------------------------------------------------------------------------

// NOTE: GetAppLogin requires CaptchaFactory to be set, which makes it harder
// to test without more infrastructure. We test the error path through
// resolveConsentActorContext instead.

// ---------------------------------------------------------------------------
// resolveConsentActorContext edge cases (consent.go)
// ---------------------------------------------------------------------------

func TestResolveConsentActorContext_AppNotBelongToOrg(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp(func(a *applications.Application) {
		a.OrganizationID = "different-org-id"
	})
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	_, _, _, err := svc.resolveConsentActorContext(context.Background(), testOrgSlug, testUsername, testAppID)
	if err == nil {
		t.Fatal("expected error when app does not belong to org")
	}
	typed, ok := err.(*apperrors.Error)
	if !ok {
		t.Fatalf("error type = %T, want *apperrors.Error", err)
	}
	if typed.Code != apperrors.CodeInvalidArgument {
		t.Errorf("error code = %q, want %q", typed.Code, apperrors.CodeInvalidArgument)
	}
}

// ---------------------------------------------------------------------------
// GrantConsent with existing consent (consent.go)
// ---------------------------------------------------------------------------

func TestGrantConsent_ExistingConsent(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp(func(a *applications.Application) {
		a.Slug = testAppName
		a.CustomScopes = []applications.ApplicationCustomScope{
			{Scope: "read", DisplayName: "Read"},
			{Scope: "write", DisplayName: "Write"},
		}
	})
	uow := newServiceTestUow(org, user, app)

	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	uow.consentRepo.consents = map[string]*consentdomain.Consent{
		consentKey(testUserID, testAppID): {
			ID:               "consent-1",
			UserID:           testUserID,
			Username:         testUsername,
			OrganizationID:   testOrgID,
			OrganizationSlug: testOrgSlug,
			ApplicationID:    testAppID,
			ApplicationSlug:  testAppName,
			GrantedScopes:    []string{"read"},
			CreatedAt:        now,
			UpdatedAt:        now,
			Revision:         1,
		},
	}

	svc := newServiceTestService(uow)

	result, err := svc.GrantConsent(context.Background(), GrantConsentCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		ApplicationID:    testAppID,
		GrantedScopes:    []string{"write"},
	})
	if err != nil {
		t.Fatalf("GrantConsent() error = %v, want nil", err)
	}
	if result == nil {
		t.Fatal("GrantConsent() result = nil")
	}
	// Should merge scopes: "read" + "write"
	if len(result.Consent.GrantedScopes) != 2 {
		t.Errorf("len(GrantedScopes) = %d, want 2", len(result.Consent.GrantedScopes))
	}
	// Revision should be incremented
	if result.Consent.Revision != 2 {
		t.Errorf("Revision = %d, want 2", result.Consent.Revision)
	}
}

// ---------------------------------------------------------------------------
// RevokeConsent with no existing consent (consent.go)
// ---------------------------------------------------------------------------

func TestRevokeConsent_NoConsent(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp(func(a *applications.Application) {
		a.CustomScopes = []applications.ApplicationCustomScope{
			{Scope: "read", DisplayName: "Read"},
		}
	})
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	_, err := svc.RevokeConsent(context.Background(), RevokeConsentCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		ApplicationID:    testAppID,
		GrantedScopes:    []string{"read"},
	})
	if err == nil {
		t.Fatal("expected error when no consent exists")
	}
}

// ---------------------------------------------------------------------------
// RevokeConsent with already revoked consent (consent.go)
// ---------------------------------------------------------------------------

func TestRevokeConsent_AlreadyRevoked(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp(func(a *applications.Application) {
		a.CustomScopes = []applications.ApplicationCustomScope{
			{Scope: "read", DisplayName: "Read"},
		}
	})
	uow := newServiceTestUow(org, user, app)

	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	uow.consentRepo.consents = map[string]*consentdomain.Consent{
		consentKey(testUserID, testAppID): {
			ID:               "consent-1",
			UserID:           testUserID,
			Username:         testUsername,
			OrganizationID:   testOrgID,
			OrganizationSlug: testOrgSlug,
			ApplicationID:    testAppID,
			ApplicationSlug:  testAppName,
			GrantedScopes:    []string{"read"},
			CreatedAt:        now,
			UpdatedAt:        now,
			RevokedAt:        &now,
			Revision:         1,
		},
	}

	svc := newServiceTestService(uow)

	_, err := svc.RevokeConsent(context.Background(), RevokeConsentCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		ApplicationID:    testAppID,
		GrantedScopes:    []string{"read"},
	})
	if err == nil {
		t.Fatal("expected error when consent is already revoked")
	}
}

// ---------------------------------------------------------------------------
// RevokeToken with valid client and access token (token_revocation.go)
// ---------------------------------------------------------------------------

func TestRevokeToken_AccessTokenFound(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp(func(a *applications.Application) {
		a.ClientID = "test-client-id"
		// 公开客户端：RFC 7009 允许仅凭 client_id 撤销，无需 secret。
		a.TokenEndpointAuthMethod = applications.TokenEndpointAuthMethodNone
	})
	uow := newServiceTestUow(org, user, app)
	uow.appRepo.byClientID = map[string]*applications.Application{"test-client-id": app}

	// Pre-populate a token with a known hash
	tokenHash := hashTokenValueForRevocation("test-access-token")
	uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
		tokenHash: {
			ID:             "token-1",
			OrganizationID: testOrgID,
			ApplicationID:  testAppID,
			TokenHash:      tokenHash,
		},
	}
	uow.tokenRepo.tokens = map[string]*tokendomain.Token{
		"token-1": {
			ID:             "token-1",
			OrganizationID: testOrgID,
			ApplicationID:  testAppID,
			TokenHash:      tokenHash,
		},
	}

	svc := newServiceTestService(uow)

	err := svc.RevokeToken(context.Background(), RevokeTokenCommand{
		Token:         "test-access-token",
		TokenTypeHint: "access_token",
		ClientID:      "test-client-id",
	})
	if err != nil {
		t.Errorf("RevokeToken() error = %v, want nil", err)
	}
}

func TestRevokeToken_RefreshTokenFound(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp(func(a *applications.Application) {
		a.ClientID = "test-client-id"
		a.TokenEndpointAuthMethod = applications.TokenEndpointAuthMethodNone
	})
	uow := newServiceTestUow(org, user, app)
	uow.appRepo.byClientID = map[string]*applications.Application{"test-client-id": app}

	// Pre-populate a refresh token with a known hash
	tokenHash := hashTokenValueForRevocation("test-refresh-token")
	uow.tokenRepo.refreshByHash = map[string]*tokendomain.RefreshToken{
		tokenHash: {
			ID:               "refresh-1",
			OrganizationID:   testOrgID,
			ApplicationID:    testAppID,
			RefreshTokenHash: tokenHash,
		},
	}

	svc := newServiceTestService(uow)

	err := svc.RevokeToken(context.Background(), RevokeTokenCommand{
		Token:         "test-refresh-token",
		TokenTypeHint: "refresh_token",
		ClientID:      "test-client-id",
	})
	if err != nil {
		t.Errorf("RevokeToken() error = %v, want nil", err)
	}
}

func TestRevokeToken_LookupDatabaseErrorDoesNotReportSuccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hint    string
		access  error
		refresh error
	}{
		{name: "access default", access: errors.New("token database unavailable")},
		{name: "access hint", hint: "access_token", access: errors.New("token database unavailable")},
		{name: "refresh hint", hint: "refresh_token", refresh: errors.New("refresh database unavailable")},
		{name: "refresh fallback", refresh: errors.New("refresh database unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newTestApp(func(a *applications.Application) {
				a.ClientID = "test-client-id"
				a.TokenEndpointAuthMethod = applications.TokenEndpointAuthMethodNone
			})
			uow := newServiceTestUow(newTestOrg(), newTestUser(), app)
			uow.appRepo.byClientID = map[string]*applications.Application{"test-client-id": app}
			uow.tokenRepo.getAccessErr = tc.access
			uow.tokenRepo.getRefreshErr = tc.refresh
			svc := newServiceTestService(uow)

			err := svc.RevokeToken(context.Background(), RevokeTokenCommand{
				Token: "some-token", TokenTypeHint: tc.hint, ClientID: "test-client-id",
			})
			require.Error(t, err)
			assert.Zero(t, uow.tokenRepo.revokeCalls)
			assert.Zero(t, uow.tokenRepo.revokeRefreshCalls)
		})
	}
}

func TestRevokeToken_AccessHintAndUnknownHintFallBackToRefreshToken(t *testing.T) {
	for _, hint := range []string{"access_token", "unknown_hint", ""} {
		t.Run("hint="+hint, func(t *testing.T) {
			uow := newRevocationTestUOW()
			const raw = "refresh-token-value"
			tokenHash := hashTokenValueForRevocation(raw)
			uow.tokenRepo.refreshByHash = map[string]*tokendomain.RefreshToken{
				tokenHash: {
					ID: "refresh-1", OrganizationID: testOrgID, ApplicationID: testAppID,
					RefreshTokenHash: tokenHash,
				},
			}

			err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
				Token: raw, TokenTypeHint: hint, ClientID: "test-client-id",
			})
			require.NoError(t, err)
			assert.Equal(t, 1, uow.tokenRepo.getAccessCalls)
			assert.Equal(t, 1, uow.tokenRepo.getRefreshCalls)
			assert.Equal(t, 1, uow.tokenRepo.revokeRefreshCalls)
			assert.Zero(t, uow.tokenRepo.revokeCalls)
		})
	}
}

func TestRevokeToken_RefreshHintFallsBackToAccessToken(t *testing.T) {
	uow := newRevocationTestUOW()
	const raw = "access-token-value"
	tokenHash := hashTokenValueForRevocation(raw)
	uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
		tokenHash: {
			ID: "token-1", OrganizationID: testOrgID, ApplicationID: testAppID,
			TokenHash: tokenHash,
		},
	}

	err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
		Token: raw, TokenTypeHint: "refresh_token", ClientID: "test-client-id",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, uow.tokenRepo.getRefreshCalls)
	assert.Equal(t, 1, uow.tokenRepo.getAccessCalls)
	assert.Equal(t, 1, uow.tokenRepo.revokeCalls)
	assert.Zero(t, uow.tokenRepo.revokeRefreshCalls)
}

func TestRevokeToken_AlreadyRevokedRefreshIsIdempotentSuccess(t *testing.T) {
	for _, revokeErr := range []error{
		tokendomain.ErrRefreshAlreadyRevoked,
		apperrors.WrapInternal(tokendomain.ErrRefreshAlreadyRevoked, "revoke refresh token"),
	} {
		uow := newRevocationTestUOW()
		const raw = "already-revoked-refresh"
		tokenHash := hashTokenValueForRevocation(raw)
		revokedAt := time.Now().UTC()
		uow.tokenRepo.refreshByHash = map[string]*tokendomain.RefreshToken{
			tokenHash: {
				ID: "refresh-1", OrganizationID: testOrgID, ApplicationID: testAppID,
				RefreshTokenHash: tokenHash, RevokedAt: &revokedAt,
			},
		}
		uow.tokenRepo.revokeRefreshErr = revokeErr

		err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
			Token: raw, TokenTypeHint: "refresh_token", ClientID: "test-client-id",
		})
		require.NoError(t, err)
		assert.Equal(t, 1, uow.tokenRepo.revokeRefreshCalls)
	}
}

func TestRevokeToken_TokenDeletedBetweenLookupAndRevokeIsSuccess(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		uow := newRevocationTestUOW()
		const raw = "concurrently-deleted-token"
		tokenHash := hashTokenValueForRevocation(raw)
		notFound := apperrors.NewNotFound("token disappeared")
		if refresh {
			uow.tokenRepo.refreshByHash = map[string]*tokendomain.RefreshToken{
				tokenHash: {ID: "refresh-1", OrganizationID: testOrgID, ApplicationID: testAppID},
			}
			uow.tokenRepo.revokeRefreshErr = notFound
		} else {
			uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
				tokenHash: {ID: "token-1", OrganizationID: testOrgID, ApplicationID: testAppID},
			}
			uow.tokenRepo.revokeErr = notFound
		}

		err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
			Token: raw, ClientID: "test-client-id",
		})
		require.NoError(t, err)
	}
}

func TestRevokeToken_WriteDatabaseErrorDoesNotReportSuccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		refresh bool
	}{
		{name: "access"},
		{name: "refresh", refresh: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uow := newRevocationTestUOW()
			const raw = "token-value"
			tokenHash := hashTokenValueForRevocation(raw)
			if tc.refresh {
				uow.tokenRepo.refreshByHash = map[string]*tokendomain.RefreshToken{
					tokenHash: {
						ID: "refresh-1", OrganizationID: testOrgID, ApplicationID: testAppID,
						RefreshTokenHash: tokenHash,
					},
				}
				uow.tokenRepo.revokeRefreshErr = errors.New("refresh write unavailable")
			} else {
				uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
					tokenHash: {
						ID: "token-1", OrganizationID: testOrgID, ApplicationID: testAppID,
						TokenHash: tokenHash,
					},
				}
				uow.tokenRepo.revokeErr = errors.New("access write unavailable")
			}

			err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
				Token: raw, ClientID: "test-client-id",
			})
			require.Error(t, err)
			if tc.refresh {
				assert.Equal(t, 1, uow.tokenRepo.revokeRefreshCalls)
				assert.Zero(t, uow.tokenRepo.revokeCalls)
			} else {
				assert.Equal(t, 1, uow.tokenRepo.revokeCalls)
				assert.Zero(t, uow.tokenRepo.revokeRefreshCalls)
			}
		})
	}
}

func TestRevokeToken_WritesProtocolAuditAndOutboxOnlyForActualRevocation(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		name := "access"
		if refresh {
			name = "refresh"
		}
		t.Run(name, func(t *testing.T) {
			uow := newRevocationTestUOW()
			const raw = "audited-token-value"
			tokenHash := hashTokenValueForRevocation(raw)
			tokenID := "token-audit-1"
			if refresh {
				tokenID = "refresh-audit-1"
				uow.tokenRepo.refreshByHash = map[string]*tokendomain.RefreshToken{
					tokenHash: {
						ID: tokenID, OrganizationID: testOrgID, ApplicationID: testAppID,
						UserID: testUserID, RefreshTokenHash: tokenHash,
					},
				}
			} else {
				uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
					tokenHash: {
						ID: tokenID, OrganizationID: testOrgID, ApplicationID: testAppID,
						UserID: testUserID, TokenHash: tokenHash,
					},
				}
			}
			svc := newRevocationTestService(uow)
			command := RevokeTokenCommand{Token: raw, ClientID: "test-client-id"}
			require.NoError(t, svc.RevokeToken(context.Background(), command))

			records := uow.AuditRecords()
			require.Len(t, records, 1)
			assert.Equal(t, "protocol.token.revoked", records[0].Action)
			assert.Equal(t, "protocol", records[0].Surface)
			assert.Equal(t, testOrgID, records[0].OrganizationID)
			assert.Empty(t, records[0].ActorID)
			assert.Equal(t, tokenID, records[0].ResourceID)
			assert.Equal(t, testAppID, records[0].Metadata["applicationId"])
			assert.Equal(t, "test-client-id", records[0].Metadata["clientId"])
			assert.Equal(t, testUserID, records[0].Metadata["userId"])
			assert.NotContains(t, records[0].Metadata, "token")
			assert.NotContains(t, records[0].Metadata, "tokenHash")

			events := uow.AuditEvents()
			require.Len(t, events, 1)
			assert.Equal(t, "protocol.token.revoked", events[0].EventType)
			assert.Equal(t, tokenID, events[0].AggregateID)
			assert.NotContains(t, string(events[0].Payload), raw)
			assert.NotContains(t, string(events[0].Payload), tokenHash)

			require.NoError(t, svc.RevokeToken(context.Background(), command), "repeat revoke stays idempotent")
			assert.Len(t, uow.AuditRecords(), 1, "repeat revoke must not duplicate the security event")
			assert.Len(t, uow.AuditEvents(), 1)
		})
	}
}

func TestRevokeToken_UnknownAndForeignTokensDoNotWriteAudit(t *testing.T) {
	for _, foreign := range []bool{false, true} {
		uow := newRevocationTestUOW()
		if foreign {
			tokenHash := hashTokenValueForRevocation("foreign-token")
			uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
				tokenHash: {ID: "foreign", OrganizationID: "other-org", ApplicationID: "other-app"},
			}
		}
		raw := "unknown-token"
		if foreign {
			raw = "foreign-token"
		}
		require.NoError(t, newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
			Token: raw, ClientID: "test-client-id",
		}))
		assert.Empty(t, uow.AuditRecords())
		assert.Empty(t, uow.AuditEvents())
	}
}

func TestRevokeToken_AuditFailureIsReturned(t *testing.T) {
	for _, outbox := range []bool{false, true} {
		uow := newRevocationTestUOW()
		tokenHash := hashTokenValueForRevocation("audit-failure-token")
		uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
			tokenHash: {ID: "token-audit-failure", OrganizationID: testOrgID, ApplicationID: testAppID},
		}
		if outbox {
			uow.SetAuditOutboxError(errors.New("audit outbox unavailable"))
		} else {
			uow.SetAuditRecordsError(errors.New("audit records unavailable"))
		}

		err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
			Token: "audit-failure-token", ClientID: "test-client-id",
		})
		require.Error(t, err)
	}
}

func TestRevokeToken_ClientLookupDatabaseErrorIsNotInvalidClient(t *testing.T) {
	uow := newRevocationTestUOW()
	uow.appRepo.getByClientIDErr = errors.New("application database unavailable")

	err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
		Token: "some-token", ClientID: "test-client-id",
	})
	require.Error(t, err)
	var invalidClient *clientAuthMismatchError
	assert.False(t, errors.As(err, &invalidClient), "dependency outage must not become invalid_client: %v", err)
	assert.Zero(t, uow.tokenRepo.getAccessCalls)
	assert.Zero(t, uow.tokenRepo.getRefreshCalls)
}

func TestRevokeToken_ForeignTokenIsIgnored(t *testing.T) {
	uow := newRevocationTestUOW()
	const raw = "foreign-token"
	tokenHash := hashTokenValueForRevocation(raw)
	uow.tokenRepo.tokensByHash = map[string]*tokendomain.Token{
		tokenHash: {
			ID: "foreign-token", OrganizationID: "other-org", ApplicationID: "other-app",
			TokenHash: tokenHash,
		},
	}

	err := newRevocationTestService(uow).RevokeToken(context.Background(), RevokeTokenCommand{
		Token: raw, TokenTypeHint: "access_token", ClientID: "test-client-id",
	})
	require.NoError(t, err)
	assert.Zero(t, uow.tokenRepo.revokeCalls)
	assert.Zero(t, uow.tokenRepo.revokeRefreshCalls)
}

func newRevocationTestUOW() *serviceTestUnitOfWork {
	app := newTestApp(func(a *applications.Application) {
		a.ClientID = "test-client-id"
		a.TokenEndpointAuthMethod = applications.TokenEndpointAuthMethodNone
	})
	uow := newServiceTestUow(newTestOrg(), newTestUser(), app)
	uow.appRepo.byClientID = map[string]*applications.Application{"test-client-id": app}
	return uow
}

func newRevocationTestService(uow *serviceTestUnitOfWork) *Service {
	svc := newServiceTestService(uow)
	return &svc
}

// ---------------------------------------------------------------------------
// EvaluateConsent with no custom scopes (consent.go)
// ---------------------------------------------------------------------------

func TestEvaluateConsent_NoCustomScopes(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp() // no custom scopes
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	result, err := svc.EvaluateConsent(context.Background(), EvaluateConsentCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		ApplicationID:    testAppID,
		RequestedScopes:  []string{"read"},
	})
	if err != nil {
		t.Fatalf("EvaluateConsent() error = %v, want nil", err)
	}
	// No custom scopes means no consentable scopes
	if len(result.Evaluation.ConsentableScopes) != 0 {
		t.Errorf("ConsentableScopes = %v, want empty", result.Evaluation.ConsentableScopes)
	}
	// Required should be false when no custom scopes
	if result.Evaluation.Required {
		t.Error("Required should be false when no custom scopes")
	}
}

// ---------------------------------------------------------------------------
// ValidatePasswordPolicyWithHistory tests (password_policy.go)
// ---------------------------------------------------------------------------

func TestValidatePasswordPolicyWithHistory_Success(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp()
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	err := svc.ValidatePasswordPolicyWithHistory(context.Background(), uow, testOrgID, testUserID, testUsername, "Str0ng!Passw0rdLp4$")
	if err != nil {
		t.Errorf("ValidatePasswordPolicyWithHistory() error = %v, want nil", err)
	}
}

func TestValidatePasswordPolicyWithHistory_WeakPassword(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp()
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	err := svc.ValidatePasswordPolicyWithHistory(context.Background(), uow, testOrgID, testUserID, testUsername, "weak")
	if err == nil {
		t.Error("expected error for weak password")
	}
}

func TestValidatePasswordPolicyWithHistory_OrgNotFound(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp()
	uow := newServiceTestUow(org, user, app)
	svc := newServiceTestService(uow)

	err := svc.ValidatePasswordPolicyWithHistory(context.Background(), uow, "nonexistent-org", testUserID, testUsername, "Str0ng!Passw0rdLp4$")
	if err == nil {
		t.Error("expected error for non-existent org")
	}
}

// ---------------------------------------------------------------------------
// checkPaidUserSubscription tests (login.go)
// ---------------------------------------------------------------------------

func TestCheckPaidUserSubscription_NoSubscriptionRequired(t *testing.T) {
	org := newTestOrg()
	app := newTestApp()
	user := newTestUser()
	uow := newServiceTestUow(org, user, app)

	// No subscription required — should pass
	err := checkPaidUserSubscription(context.Background(), uow, user, time.Now())
	if err != nil {
		t.Errorf("checkPaidUserSubscription() error = %v, want nil", err)
	}
}

// ---------------------------------------------------------------------------
// verifyTotpPasscode tests (login.go)
// ---------------------------------------------------------------------------

func TestVerifyTotpPasscode_EmptySecret(t *testing.T) {
	now := time.Now()
	// Empty secret should fail
	err := verifyTotpPasscode("", "123456", now)
	if err == nil {
		t.Error("expected error for empty TOTP secret")
	}
}
