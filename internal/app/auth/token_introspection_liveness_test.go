package auth

import (
	"context"
	"testing"
	"time"

	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	authorizationcodedomain "github.com/guliangiam/guliangiam/internal/domain/authorizationcodes"
	deviceauthcodesdomain "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntrospectionUserActive(t *testing.T) {
	for _, tc := range []struct {
		name   string
		user   *userdomain.User
		userID string
		active bool
	}{
		{name: "active user", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", Status: "active"}, userID: "user-1", active: true},
		{name: "disabled user", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", Status: "disabled"}, userID: "user-1", active: false},
		{name: "forbidden user", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", IsForbidden: true}, userID: "user-1", active: false},
		{name: "deleted user", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", IsDeleted: true}, userID: "user-1", active: false},
		{name: "missing user", userID: "missing", active: false},
		{name: "client grant has no user", userID: "", active: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			users := &loginTestUserRepository{users: map[string]*userdomain.User{}}
			if tc.user != nil {
				users.users[tc.user.ID] = tc.user
			}
			uow := &loginTestUnitOfWork{userRepo: users}
			svc := &Service{}
			assert.Equal(t, tc.active, svc.introspectionUserActive(context.Background(), uow, "org-1", tc.userID))
		})
	}
}

func TestTokenExchange_RefusesInactiveSubjectAndActorUsers(t *testing.T) {
	newService := func(t *testing.T, status string) (Service, *testTokenRepository, *userdomain.User) {
		t.Helper()
		svc, tokens := exchangeTestService(t)
		uow := svc.UOW.(*serviceTestUnitOfWork)
		user := uow.loginTestUnitOfWork.userRepo.users["user-1"]
		user.Status = status
		for _, token := range tokens.tokensByHash {
			token.ExpiresAt = svc.Clock.Now().Add(time.Hour)
			token.ApplicationID = "app-caller"
		}
		return svc, tokens, user
	}

	t.Run("inactive subject", func(t *testing.T) {
		svc, _, user := newService(t, "disabled")
		_, err := svc.GetTokenExchangeToken(context.Background(), exchangeCommand(nil))
		assertErrorCode(t, err, apperrors.CodeUnauthorized)
		assert.Contains(t, apperrors.FromError(err).Message, "subject token user is inactive")

		user.Status = "active"
		response, err := svc.GetTokenExchangeToken(context.Background(), exchangeCommand(nil))
		require.NoError(t, err)
		assert.NotEmpty(t, response.AccessToken)
	})

	t.Run("inactive actor", func(t *testing.T) {
		svc, tokens, _ := newService(t, "active")
		const actorToken = "gl_pat_actor-inactive"
		now := svc.Clock.Now()
		tokens.tokensByHash[platformcrypto.HashTokenValue(actorToken)] = &tokendomain.Token{
			ID: "token-actor", UserID: "user-2", OrganizationID: "org-1",
			ApplicationID: "app-caller", ApplicationSlug: "caller",
			Scopes: []string{"openid"}, ExpiresAt: now.Add(time.Hour),
		}
		uow := svc.UOW.(*serviceTestUnitOfWork)
		uow.loginTestUnitOfWork.userRepo.users["user-2"] = &userdomain.User{
			ID: "user-2", OrganizationID: "org-1", Status: "locked",
		}
		_, err := svc.GetTokenExchangeToken(context.Background(), exchangeCommand(func(c *GetTokenExchangeCommand) {
			c.ActorToken = actorToken
			c.ActorTokenType = SubjectTokenTypeAccessToken
		}))
		assertErrorCode(t, err, apperrors.CodeUnauthorized)
		assert.Contains(t, apperrors.FromError(err).Message, "actor token user is inactive")
	})
}

func TestNativeSso_RefusesInvalidTokenStateAndInactiveUser(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	revokedAt := now.Add(-time.Minute)
	for _, tc := range []struct {
		name    string
		status  string
		subject *tokendomain.Token
		device  *tokendomain.Token
		wantErr string
	}{
		{
			name: "active same user succeeds", status: "active",
			subject: &tokendomain.Token{ID: "subject", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour), Scopes: []string{"openid", DeviceSsoScope}},
			device:  &tokendomain.Token{ID: "device", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
		},
		{
			name: "disabled user rejected", status: "disabled",
			subject: &tokendomain.Token{ID: "subject", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			device:  &tokendomain.Token{ID: "device", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			wantErr: "subject token user is inactive",
		},
		{
			name: "revoked subject rejected before issuance", status: "active",
			subject: &tokendomain.Token{ID: "subject", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt},
			device:  &tokendomain.Token{ID: "device", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			wantErr: "subject token is expired or revoked",
		},
		{
			name: "expired subject rejected", status: "active",
			subject: &tokendomain.Token{ID: "subject", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(-time.Minute)},
			device:  &tokendomain.Token{ID: "device", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			wantErr: "subject token is expired or revoked",
		},
		{
			name: "revoked device secret rejected", status: "active",
			subject: &tokendomain.Token{ID: "subject", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			device:  &tokendomain.Token{ID: "device", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt},
			wantErr: "device secret has expired or been revoked",
		},
		{
			name: "different users rejected", status: "active",
			subject: &tokendomain.Token{ID: "subject", UserID: "user-1", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			device:  &tokendomain.Token{ID: "device", UserID: "user-2", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			wantErr: "must belong to the same user",
		},
		{
			name: "missing local user fails closed", status: "",
			subject: &tokendomain.Token{ID: "subject", UserID: "missing", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			device:  &tokendomain.Token{ID: "device", UserID: "missing", OrganizationID: "org-1", ExpiresAt: now.Add(time.Hour)},
			wantErr: "subject token user is inactive",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			users := map[string]*userdomain.User{}
			if tc.status != "" || tc.subject.UserID == "user-1" {
				users["user-1"] = &userdomain.User{ID: "user-1", OrganizationID: "org-1", Status: tc.status}
			}
			tokens := &testTokenRepository{
				tokensByHash: map[string]*tokendomain.Token{
					platformcrypto.HashTokenValue("subject"): tc.subject,
				},
				deviceSecretHash: map[string]*tokendomain.Token{
					platformcrypto.HashTokenValue("device"): tc.device,
				},
			}
			uow := &loginTestUnitOfWork{userRepo: &loginTestUserRepository{users: users}, tokenRepo: tokens}
			svc := &Service{Clock: fakeClock{fixedTime: now}, UOW: uow}

			result, err := svc.ExchangeNativeSsoToken(context.Background(), "subject", SubjectTokenTypeAccessToken,
				"device", ActorTokenTypeDeviceSecret, "", "client-1", "secret")
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
				assert.Contains(t, err.Error(), tc.wantErr)
				assert.Nil(t, result)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "subject", result.AccessToken)
		})
	}
}

func TestCompleteNativeSso_RevokedExpiredAndInactiveUserRejected(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	revokedAt := now.Add(-time.Minute)
	for _, tc := range []struct {
		name    string
		status  string
		token   *tokendomain.Token
		wantErr string
	}{
		{name: "active succeeds", status: "active", token: &tokendomain.Token{ID: "token", UserID: "user-1", OrganizationID: "org-1", ApplicationID: "app-1", DeviceSecretHash: "device-hash", ExpiresAt: now.Add(time.Hour)}},
		{name: "revoked rejected", status: "active", token: &tokendomain.Token{ID: "token", UserID: "user-1", OrganizationID: "org-1", ApplicationID: "app-1", DeviceSecretHash: "device-hash", ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt}, wantErr: "expired or revoked"},
		{name: "expired rejected", status: "active", token: &tokendomain.Token{ID: "token", UserID: "user-1", OrganizationID: "org-1", ApplicationID: "app-1", DeviceSecretHash: "device-hash", ExpiresAt: now.Add(-time.Minute)}, wantErr: "expired or revoked"},
		{name: "disabled rejected", status: "disabled", token: &tokendomain.Token{ID: "token", UserID: "user-1", OrganizationID: "org-1", ApplicationID: "app-1", DeviceSecretHash: "device-hash", ExpiresAt: now.Add(time.Hour)}, wantErr: "token user is inactive"},
		{name: "wrong application rejected", status: "active", token: &tokendomain.Token{ID: "token", UserID: "user-1", OrganizationID: "org-1", ApplicationID: "app-2", DeviceSecretHash: "device-hash", ExpiresAt: now.Add(time.Hour)}, wantErr: "application mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tokens := &testTokenRepository{tokensByHash: map[string]*tokendomain.Token{
				platformcrypto.HashTokenValue("access"): tc.token,
			}}
			uow := &loginTestUnitOfWork{
				userRepo:  &loginTestUserRepository{users: map[string]*userdomain.User{"user-1": {ID: "user-1", OrganizationID: "org-1", Status: tc.status}}},
				tokenRepo: tokens,
			}
			svc := &Service{Clock: fakeClock{fixedTime: now}, UOW: uow}
			err := svc.CompleteNativeSso(context.Background(), "access", "app-1")
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestAuthorizationCodeExchange_RechecksUserAdmissionAtRedemption(t *testing.T) {
	for _, tc := range []struct {
		name             string
		user             *userdomain.User
		wantInvalidGrant bool
	}{
		{name: "active user succeeds", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "jane", Status: "active"}},
		{name: "disabled user rejected", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "jane", Status: "disabled"}, wantInvalidGrant: true},
		{name: "deleted user rejected", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "jane", Status: "active", IsDeleted: true}, wantInvalidGrant: true},
		{name: "foreign user rejected", user: &userdomain.User{ID: "user-1", OrganizationID: "org-2", Username: "jane", Status: "active"}, wantInvalidGrant: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
			verifier := "admission-test-code-verifier-0123456789-0123456789"
			app := &applicationdomain.Application{
				ID: "app-family", OrganizationID: "org-1", Slug: "family-app", ClientID: "family-client",
				TokenEndpointAuthMethod: applicationdomain.TokenEndpointAuthMethodNone,
				GrantTypes:              []string{grantAuthorizationCode, oauthRefreshToken},
			}
			codeRepo := &familyAuthCodeRepository{code: &authorizationcodedomain.AuthorizationCode{
				ID: "code-1", Code: "plain-code", UserID: "user-1", OrganizationID: "org-1",
				ApplicationID: app.ID, RedirectURI: "https://portal.example.com/callback",
				Scopes: []string{scopeOfflineAccess}, CodeChallenge: buildPKCEChallenge(verifier),
				ChallengeMethod: pkceChallengeMethodS256, ExpiresAt: now.Add(5 * time.Minute),
			}}
			tokens := &testTokenRepository{}
			uow := &familyExchangeUnitOfWork{serviceTestUnitOfWork: &serviceTestUnitOfWork{
				loginTestUnitOfWork: &loginTestUnitOfWork{
					appRepo:  &loginTestAppRepository{apps: map[string]*applicationdomain.Application{app.ID: app}, byClientID: map[string]*applicationdomain.Application{app.ClientID: app}},
					orgRepo:  &loginTestOrgRepository{orgs: map[string]*orgdomain.Organization{"org-1": {ID: "org-1", Slug: "org-1"}}},
					userRepo: &loginTestUserRepository{users: map[string]*userdomain.User{"user-1": tc.user}},
				},
				tokenRepo: tokens,
			}, codeRepo: codeRepo}
			svc := Service{Clock: fakeClock{fixedTime: now}, UUIDGenerator: &familySeqUUIDGenerator{}, UOW: uow}
			response, err := svc.ExchangeAuthorizationCode(context.Background(), ExchangeAuthorizationCodeCommand{
				GrantType: grantAuthorizationCode, ClientID: app.ClientID, Code: "plain-code",
				RedirectURI: "https://portal.example.com/callback", CodeVerifier: verifier,
			})
			if tc.wantInvalidGrant {
				require.Error(t, err)
				assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
				assert.Contains(t, err.Error(), "authorization code is invalid or expired")
				assert.Empty(t, tokens.tokens)
				assert.Empty(t, tokens.createdRefresh)
				assert.Empty(t, codeRepo.usedIDs, "rejected redemption must not consume the code")
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, response.AccessToken)
			assert.Len(t, tokens.tokens, 1)
			assert.Len(t, codeRepo.usedIDs, 1)
		})
	}
}

func TestDeviceToken_RechecksUserAdmissionAndConsumesCode(t *testing.T) {
	verifiedEntry := func() *deviceauthcodesdomain.DeviceAuthCode {
		entry := deviceTestEntry(nil)
		entry.Verified = true
		entry.UserID = "user-1"
		entry.Username = "jane"
		entry.OrganizationID = "org-1"
		return entry
	}
	newService := func(t *testing.T, entry *deviceauthcodesdomain.DeviceAuthCode, user *userdomain.User) (Service, *testDeviceAuthCodeRepository, *testTokenRepository) {
		t.Helper()
		svc, devices := newDeviceTestService(t, entry)
		tokens := &testTokenRepository{}
		uow := svc.UOW.(*serviceTestUnitOfWork)
		uow.loginTestUnitOfWork.orgRepo = &loginTestOrgRepository{orgs: map[string]*orgdomain.Organization{"org-1": {ID: "org-1", Slug: "org-1"}}}
		uow.loginTestUnitOfWork.userRepo = &loginTestUserRepository{users: map[string]*userdomain.User{}}
		if user != nil {
			uow.loginTestUnitOfWork.userRepo.users[user.ID] = user
		}
		app := &applicationdomain.Application{
			ID: "app-device", OrganizationID: "org-1", Slug: "device", ClientID: "device-client",
			TokenEndpointAuthMethod: applicationdomain.TokenEndpointAuthMethodNone,
			GrantTypes:              []string{deviceCodeGrantType},
		}
		uow.loginTestUnitOfWork.appRepo = &loginTestAppRepository{
			apps:       map[string]*applicationdomain.Application{app.ID: app},
			byClientID: map[string]*applicationdomain.Application{app.ClientID: app},
		}
		uow.loginTestUnitOfWork.lockoutAttempt = &loginTestLockoutAttemptRepository{}
		uow.tokenRepo = tokens
		return svc, devices, tokens
	}

	for _, tc := range []struct {
		name     string
		user     *userdomain.User
		wantCode string
	}{
		{name: "disabled", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", Status: "disabled"}, wantCode: deviceErrorAccessDenied},
		{name: "locked", user: &userdomain.User{ID: "user-1", OrganizationID: "org-1", Status: "locked"}, wantCode: deviceErrorAccessDenied},
		{name: "missing", wantCode: deviceErrorAccessDenied},
		{name: "foreign organization", user: &userdomain.User{ID: "user-1", OrganizationID: "org-2", Status: "active"}, wantCode: deviceErrorAccessDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, devices, tokens := newService(t, verifiedEntry(), tc.user)
			_, err := svc.DeviceToken(context.Background(), DeviceTokenCommand{DeviceCode: "device-code-1", ClientID: "device-client"})
			require.Error(t, err)
			assert.Equal(t, tc.wantCode, deviceProtocolCode(t, err))
			assert.Zero(t, devices.consumeCalls, "user admission must precede code consumption")
			assert.Empty(t, tokens.tokens)
		})
	}

	t.Run("successful issuance consumes once", func(t *testing.T) {
		svc, devices, tokens := newService(t, verifiedEntry(), &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "jane", Status: "active"})
		response, err := svc.DeviceToken(context.Background(), DeviceTokenCommand{DeviceCode: "device-code-1", ClientID: "device-client"})
		require.NoError(t, err)
		assert.NotEmpty(t, response.AccessToken)
		assert.Equal(t, 1, devices.consumeCalls)
		assert.Len(t, tokens.tokens, 1)
	})

	t.Run("lost consume race does not issue", func(t *testing.T) {
		svc, devices, tokens := newService(t, verifiedEntry(), &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "jane", Status: "active"})
		changed := false
		devices.consumeResult = &changed
		_, err := svc.DeviceToken(context.Background(), DeviceTokenCommand{DeviceCode: "device-code-1", ClientID: "device-client"})
		require.Error(t, err)
		assert.Equal(t, deviceErrorExpiredToken, deviceProtocolCode(t, err))
		assert.Equal(t, 1, devices.consumeCalls)
		assert.Empty(t, tokens.tokens)
	})

	t.Run("consume storage error does not issue", func(t *testing.T) {
		svc, devices, tokens := newService(t, verifiedEntry(), &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "jane", Status: "active"})
		devices.consumeErr = assert.AnError
		_, err := svc.DeviceToken(context.Background(), DeviceTokenCommand{DeviceCode: "device-code-1", ClientID: "device-client"})
		require.Error(t, err)
		assert.Empty(t, tokens.tokens)
	})
}

func TestIntrospectTokenRFC_InactiveUserMakesBothTokenTypesInactive(t *testing.T) {
	now := time.Now().UTC()
	users := &loginTestUserRepository{users: map[string]*userdomain.User{
		"user-1": {ID: "user-1", OrganizationID: "org-1", Status: "locked"},
	}}
	tokens := &testTokenRepository{
		tokensByHash: map[string]*tokendomain.Token{
			"access-hash": {
				ID: "access-1", OrganizationID: "org-1", UserID: "user-1",
				ExpiresAt: now.Add(time.Hour), CreatedAt: now,
			},
		},
		refreshByHash: map[string]*tokendomain.RefreshToken{
			"refresh-hash": {
				ID: "refresh-1", OrganizationID: "org-1", UserID: "user-1",
				ExpiresAt: now.Add(time.Hour), CreatedAt: now,
			},
		},
	}
	uow := &loginTestUnitOfWork{userRepo: users, tokenRepo: tokens}
	svc := &Service{Clock: fakeClock{fixedTime: now}, UOW: uow}

	response := svc.introspectTokenWithinApplication(context.Background(), uow, "org-1", "client-1", IntrospectTokenRFCCommand{}, "access-hash", "access_token")
	assert.False(t, response.Active)
	response = svc.introspectTokenWithinApplication(context.Background(), uow, "org-1", "client-1", IntrospectTokenRFCCommand{}, "refresh-hash", "refresh_token")
	assert.False(t, response.Active)

	const rawToken = "legacy-access-token"
	tokens.tokensByHash[platformcrypto.HashTokenValue(rawToken)] = &tokendomain.Token{
		ID: "access-legacy", OrganizationID: "org-1", UserID: "user-1",
		ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	legacy, err := svc.IntrospectToken(context.Background(), IntrospectTokenCommand{Token: rawToken})
	require.NoError(t, err)
	assert.False(t, legacy.Active)

	users.users["user-1"].Status = "active"
	response = svc.introspectTokenWithinApplication(context.Background(), uow, "org-1", "client-1", IntrospectTokenRFCCommand{}, "access-hash", "access_token")
	assert.True(t, response.Active)
	response = svc.introspectTokenWithinApplication(context.Background(), uow, "org-1", "client-1", IntrospectTokenRFCCommand{}, "refresh-hash", "refresh_token")
	assert.True(t, response.Active)
	legacy, err = svc.IntrospectToken(context.Background(), IntrospectTokenCommand{Token: rawToken})
	require.NoError(t, err)
	assert.True(t, legacy.Active)
}

func TestIntrospectTokenRFC_HintOnlyOrdersTypeSearch(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		name     string
		token    string
		hint     string
		refresh  bool
		wantType string
	}{
		{name: "refresh despite access hint", token: "refresh-hash", hint: "access_token", refresh: true, wantType: oauthRefreshToken},
		{name: "access despite refresh hint", token: "access-hash", hint: "refresh_token", wantType: tokenTypeBearer},
		{name: "refresh with unknown hint", token: "refresh-hash", hint: "device_code", refresh: true, wantType: oauthRefreshToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tokens := &testTokenRepository{}
			if tc.refresh {
				tokens.refreshByHash = map[string]*tokendomain.RefreshToken{
					tc.token: {
						ID: "refresh-1", OrganizationID: "org-1", UserID: "",
						ExpiresAt: now.Add(time.Hour), CreatedAt: now,
					},
				}
			} else {
				tokens.tokensByHash = map[string]*tokendomain.Token{
					tc.token: {
						ID: "access-1", OrganizationID: "org-1", UserID: "",
						ExpiresAt: now.Add(time.Hour), CreatedAt: now,
					},
				}
			}
			uow := &loginTestUnitOfWork{tokenRepo: tokens}
			svc := &Service{Clock: fakeClock{fixedTime: now}, UOW: uow}

			response := svc.introspectTokenWithinApplication(
				context.Background(), uow, "org-1", "client-1",
				IntrospectTokenRFCCommand{}, tc.token, tc.hint,
			)
			require.True(t, response.Active)
			assert.Equal(t, tc.wantType, response.TokenType)
			assert.Equal(t, 2, tokens.getAccessCalls+tokens.getRefreshCalls, "a missed hint must not stop the other type lookup")
		})
	}
}

func TestIntrospectTokenRFC_LookupDatabaseErrorFailsClosed(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		name    string
		hint    string
		access  error
		refresh error
	}{
		{name: "access", access: apperrors.NewInternal("access store unavailable")},
		{name: "refresh hinted first", hint: "refresh_token", refresh: apperrors.NewInternal("refresh store unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tokens := &testTokenRepository{
				getAccessErr: tc.access, getRefreshErr: tc.refresh,
				tokensByHash: map[string]*tokendomain.Token{
					"shared-hash": {
						ID: "access-1", OrganizationID: "org-1",
						ExpiresAt: now.Add(time.Hour), CreatedAt: now,
					},
				},
				refreshByHash: map[string]*tokendomain.RefreshToken{
					"shared-hash": {
						ID: "refresh-1", OrganizationID: "org-1",
						ExpiresAt: now.Add(time.Hour), CreatedAt: now,
					},
				},
			}
			uow := &loginTestUnitOfWork{tokenRepo: tokens}
			svc := &Service{Clock: fakeClock{fixedTime: now}, UOW: uow}

			response := svc.introspectTokenWithinApplication(
				context.Background(), uow, "org-1", "client-1",
				IntrospectTokenRFCCommand{}, "shared-hash", tc.hint,
			)
			assert.False(t, response.Active)
			if tc.access != nil {
				assert.Zero(t, tokens.getRefreshCalls, "must not fallback after an access-store outage")
			} else {
				assert.Zero(t, tokens.getAccessCalls, "must not fallback after a refresh-store outage")
			}
		})
	}
}
