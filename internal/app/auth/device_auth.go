package auth

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	deviceauthdomain "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const deviceCodeGrantType = "urn:ietf:params:oauth:grant-type:device_code"

const (
	deviceCodeLength         = 32
	userCodeCharset          = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	userCodeRawLength        = 8
	deviceCodeTTL            = 15 * time.Minute
	deviceCodePollInterval   = 5 * time.Second
	deviceCodeAccessTokenTTL = 1 * time.Hour
)

// DeviceAuthorizeCommand contains parameters for the device authorization endpoint.
type DeviceAuthorizeCommand struct {
	ClientID     string
	ClientSecret string
	Scope        string
	// IssuerURL resolves the absolute verification URI (RFC 8628 §3.3.1).
	IssuerURL string

	ClientAuthMethod    string
	ClientAssertion     string
	ClientAssertionType string
	PeerCertificates    []*x509.Certificate
	TokenEndpointURL    string
}

// DeviceAuthorizeResult contains the device_code and user_code.
type DeviceAuthorizeResult struct {
	DeviceCode              string `json:"deviceCode"`
	UserCode                string `json:"userCode"`
	VerificationURI         string `json:"verificationUri"`
	VerificationURIComplete string `json:"verificationUriComplete,omitempty"`
	ExpiresIn               int64  `json:"expiresIn"`
	Interval                int64  `json:"interval"`
}

// DeviceTokenCommand contains parameters for the device token endpoint.
type DeviceTokenCommand struct {
	ClientID     string
	ClientSecret string
	DeviceCode   string

	ClientAuthMethod    string
	ClientAssertion     string
	ClientAssertionType string
	PeerCertificates    []*x509.Certificate
	TokenEndpointURL    string
}

// DeviceVerifyCommand contains parameters for user verification of a device code.
type DeviceVerifyCommand struct {
	UserCode       string
	OrganizationID string
	UserID         string
	Username       string
}

// DeviceCancelCommand contains parameters for cancelling a device authorization.
type DeviceCancelCommand struct {
	DeviceCode     string
	ClientID       string
	OrganizationID string
}

// DeviceAuthorize handles the device authorization request (RFC 8628 §3.1).
func (s *Service) DeviceAuthorize(ctx context.Context, command DeviceAuthorizeCommand) (*DeviceAuthorizeResult, error) {
	if strings.TrimSpace(command.ClientID) == "" {
		return nil, apperrors.NewInvalidArgument("client_id is required")
	}
	application, authErr := s.authenticateDeviceClient(ctx, command.ClientID, clientAuthMaterial{
		ClientSecret: command.ClientSecret, ClientAssertion: command.ClientAssertion,
		ClientAssertionType: command.ClientAssertionType, ClientAuthMethod: command.ClientAuthMethod,
		PeerCertificates: command.PeerCertificates,
	}, command.TokenEndpointURL)
	if authErr != nil {
		s.persistClientAuthMismatchAudit(ctx, authErr)
		return nil, authErr
	}
	if !application.SigninAllowed() {
		return nil, newDeviceProtocolError(deviceErrorAccessDenied, "application sign-in is disabled")
	}
	if !containsString(application.GrantTypes, deviceCodeGrantType) {
		return nil, newDeviceProtocolError(deviceErrorAccessDenied, "device_code grant is not enabled for this client")
	}
	ctx = applicationTenantScope(ctx, application)

	deviceCode, err := generateDeviceCode()
	if err != nil {
		return nil, apperrors.NewInternal("generate device code")
	}

	userCode, err := generateUserCode()
	if err != nil {
		return nil, apperrors.NewInternal("generate user code")
	}

	now := s.Clock.Now()
	codeID, err := s.UUIDGenerator.NewString()
	if err != nil {
		return nil, apperrors.NewInternal("generate device auth code id")
	}

	entry := &deviceauthdomain.DeviceAuthCode{
		ID:              codeID,
		DeviceCode:      deviceCode,
		UserCode:        userCode,
		ClientID:        application.ClientID,
		Scope:           strings.TrimSpace(command.Scope),
		ExpiresAt:       now.Add(deviceCodeTTL),
		PollIntervalSec: int(deviceCodePollInterval / time.Second),
		// Bind at authorization time: the table's PG RLS policy requires a
		// non-NULL organization_id for the non-superuser application role.
		// The user remains unbound until the session-backed verification step.
		OrganizationID: application.OrganizationID,
		CreatedAt:      now,
		UpdatedAt:      now,
		Revision:       1,
	}

	if err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		return tx.DeviceAuthCodes().Create(ctx, entry)
	}); err != nil {
		return nil, apperrors.WrapInternal(err, "create device authorization code")
	}

	return &DeviceAuthorizeResult{
		DeviceCode: deviceCode,
		UserCode:   userCode,
		// RFC 8628 §3.3.1 requires an absolute URL the user can type into a
		// browser they are already using. A relative "/device" was not usable
		// and left the client to guess the host.
		VerificationURI:         verificationURI(s.resolveIssuer(command.IssuerURL)),
		VerificationURIComplete: verificationURIComplete(s.resolveIssuer(command.IssuerURL), userCode),
		ExpiresIn:               int64(deviceCodeTTL / time.Second),
		Interval:                int64(deviceCodePollInterval / time.Second),
	}, nil
}

// DeviceToken handles the device token request (RFC 8628 §3.4).
func (s *Service) DeviceToken(ctx context.Context, command DeviceTokenCommand) (*ExchangeAuthorizationCodeResponse, error) {
	if strings.TrimSpace(command.DeviceCode) == "" {
		return nil, apperrors.NewInvalidArgument("device_code is required")
	}
	if strings.TrimSpace(command.ClientID) == "" {
		return nil, invalidClientCredentials()
	}
	application, authErr := s.authenticateDeviceClient(ctx, command.ClientID, clientAuthMaterial{
		ClientSecret: command.ClientSecret, ClientAssertion: command.ClientAssertion,
		ClientAssertionType: command.ClientAssertionType, ClientAuthMethod: command.ClientAuthMethod,
		PeerCertificates: command.PeerCertificates,
	}, command.TokenEndpointURL)
	if authErr != nil {
		s.persistClientAuthMismatchAudit(ctx, authErr)
		return nil, authErr
	}
	if !containsString(application.GrantTypes, deviceCodeGrantType) {
		return nil, newDeviceProtocolError(deviceErrorAccessDenied, "device_code grant is not enabled for this client")
	}
	ctx = applicationTenantScope(ctx, application)

	now := s.Clock.Now()
	var entry *deviceauthdomain.DeviceAuthCode
	var pollErr error
	err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		loaded, getErr := tx.DeviceAuthCodes().GetByDeviceCode(ctx, command.DeviceCode)
		if getErr != nil {
			// RFC 8628 §3.5: an unknown device_code is expired_token.
			pollErr = newDeviceProtocolError(deviceErrorExpiredToken, "device code is invalid or expired")
			return nil
		}
		entry = loaded
		if entry.OrganizationID != application.OrganizationID || entry.ClientID != application.ClientID {
			pollErr = newDeviceProtocolError(deviceErrorExpiredToken, "device code is invalid or expired")
			return nil
		}
		if now.After(entry.ExpiresAt) {
			_ = tx.DeviceAuthCodes().DeleteByDeviceCode(ctx, entry.DeviceCode)
			pollErr = newDeviceProtocolError(deviceErrorExpiredToken, "device code has expired")
			return nil
		}

		// RFC 8628 §3.5 throttle; counters and termination share this tenant
		// transaction so PG RLS sees the same organization GUC as the read.
		if throttleErr := s.enforceDevicePollInterval(ctx, tx, entry, now); throttleErr != nil {
			pollErr = throttleErr
			return nil
		}
		if !entry.Verified {
			pollErr = newDeviceProtocolError(deviceErrorAuthorizationPending, "authorization is pending")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if pollErr != nil {
		return nil, pollErr
	}

	var response *ExchangeAuthorizationCodeResponse
	// 协议错误必须穿透外层 WrapInternal，避免 access_denied/expired_token
	// 被统一映射成 500。
	var protocolErr error
	err = s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		if entry.ClientID != application.ClientID || entry.OrganizationID != application.OrganizationID {
			protocolErr = newDeviceProtocolError(deviceErrorAccessDenied, "device code is not bound to this client")
			return protocolErr
		}
		user, err := tx.Users().GetByIDForOrganization(ctx, entry.UserID, application.OrganizationID)
		if err != nil {
			if appErr := apperrors.FromError(err); appErr.Code == apperrors.CodeNotFound {
				protocolErr = newDeviceProtocolError(deviceErrorAccessDenied, "user is unavailable")
				return protocolErr
			}
			return err
		}
		organization, err := tx.Organizations().GetByID(ctx, application.OrganizationID)
		if err != nil {
			return err
		}
		if err := checkLoginAdmission(ctx, tx, organization, application, user, now); err != nil {
			protocolErr = newDeviceProtocolError(deviceErrorAccessDenied, "user cannot sign in")
			return protocolErr
		}

		// ── Risk engine evaluation (device_flow channel) ──────────────
		// device code is already verified (user passed the browser grant page),
		// but the token mint must still be gated by risk — the device_code could
		// have been stolen between verification and polling, or the user's
		// environment changed. Device flow has no step-up path, so challenge
		// is treated as deny.
		uid := user.ID
		evalErr := s.evaluateLoginRisk(ctx, tx, "device_flow", organization.ID, &uid,
			"", "", "", map[string]any{"device_code": entry.DeviceCode})
		switch evalErr.(type) {
		case nil: // allow
		case *RiskDeniedError, *RiskChallengeError:
			return apperrors.NewUnauthorized("access denied by risk assessment")
		default:
			return evalErr // engine unavailable → fail-closed
		}

		// ADR-029 pre_login (device_flow channel): device code verified,
		// fail-closed policy gate before any token is minted.
		if gateErr := s.enforceActionsPreLogin(ctx, "device_flow", organization.ID, user.ID, user.Username,
			application.ID, "", ""); gateErr != nil {
			protocolErr = gateErr
			return gateErr
		}

		accessTokenValue, accessTokenPrefix, accessTokenHash, err := s.newAccessTokenSecret()
		if err != nil {
			return err
		}
		accessTokenID, err := s.UUIDGenerator.NewString()
		if err != nil {
			return apperrors.NewInternal("generate access token id")
		}

		scopes := strings.Fields(entry.Scope)
		if len(scopes) == 0 {
			scopes = []string{"openid", "profile", contactEmail}
		}

		// ADR-029 pre_token: fail-closed gate immediately before issuance.
		// RFC 8628 §3.5 style: deny renders access_denied.
		if gateErr := s.enforceActionsPreToken(ctx, organization.ID, user.ID, user.Username, application.ID,
			"urn:ietf:params:oauth:grant-type:device_code", scopes,
			newDeviceProtocolError(deviceErrorAccessDenied, "token issuance denied by policy")); gateErr != nil {
			protocolErr = gateErr
			return gateErr
		}

		// Atomically consume the verified code inside the issuance transaction.
		// The early read is only an authorization-pending filter; this predicated
		// delete is the one-shot ownership fence against concurrent polls and
		// delayed verification/expiry changes. A failed token insert or audit
		// write rolls the deletion back, so a transient failure does not strand
		// an already verified authorization.
		consumed, consumeErr := tx.DeviceAuthCodes().ConsumeVerifiedByDeviceCode(ctx, entry.DeviceCode, entry.ClientID, now)
		if consumeErr != nil {
			return consumeErr
		}
		if !consumed {
			protocolErr = newDeviceProtocolError(deviceErrorExpiredToken, "device code is no longer valid")
			return protocolErr
		}

		accessToken := &tokendomain.Token{
			ID:               accessTokenID,
			UserID:           user.ID,
			Username:         user.Username,
			OrganizationID:   organization.ID,
			OrganizationSlug: organization.Slug,
			ApplicationID:    application.ID,
			ApplicationSlug:  application.Slug,
			TokenPrefix:      accessTokenPrefix,
			TokenHash:        accessTokenHash,
			Scopes:           scopes,
			Audience:         []string{},
			Metadata:         map[string]any{paramGrantType: "urn:ietf:params:oauth:grant-type:device_code"},
			ExpiresAt:        now.Add(deviceCodeAccessTokenTTL),
			CreatedAt:        now,
			UpdatedAt:        now,
			Revision:         1,
		}
		if err := tx.Tokens().Create(ctx, accessToken); err != nil {
			return err
		}

		if err := s.embedAuditOutboxPlain(
			tx,
			ctx,
			"",
			"",
			"",
			accessToken.OrganizationID,
			accessToken.UserID,
			"token.created",
			"token",
			accessToken.ID,
			"token",
			"token.created",
			map[string]any{},
		); err != nil {
			return err
		}
		response = &ExchangeAuthorizationCodeResponse{
			Status:      paramIssued,
			AccessToken: accessTokenValue,
			TokenType:   tokenTypeBearer,
			ExpiresIn:   int64(deviceCodeAccessTokenTTL / time.Second),
			Scope:       strings.Join(scopes, " "),
		}
		return nil
	})
	if protocolErr != nil {
		return nil, protocolErr
	}
	if err != nil {
		return nil, apperrors.WrapInternal(err, "device token transaction")
	}

	return response, nil
}

// authenticateDeviceClient applies the same registered client-auth policy as
// the token/introspection endpoints. Public clients registered with `none`
// need no secret; confidential, assertion and mTLS clients must prove their
// registered credential before a device code is created or redeemed.
func (s *Service) authenticateDeviceClient(ctx context.Context, clientID string, material clientAuthMaterial, tokenEndpointURL string) (*applicationdomain.Application, error) {
	var application *applicationdomain.Application
	err := s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		loaded, err := tx.Applications().GetByClientID(ctx, strings.TrimSpace(clientID))
		if err != nil {
			platformcrypto.BurnClientSecretVerification(material.ClientSecret)
			return invalidClientCredentials()
		}
		if authErr := s.authenticateProtocolClient(ctx, tx, material, loaded, tokenEndpointURL); authErr != nil {
			return authErr
		}
		application = loaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	if application == nil {
		return nil, invalidClientCredentials()
	}
	if !application.TokensAllowed() {
		return nil, newDeviceProtocolError(deviceErrorAccessDenied, "application is inactive")
	}
	return application, nil
}

// DeviceVerify handles user verification of a device code (RFC 8628 §3.3).
func (s *Service) DeviceVerify(ctx context.Context, command DeviceVerifyCommand) error {
	if strings.TrimSpace(command.UserCode) == "" {
		return apperrors.NewInvalidArgument("user_code is required")
	}
	// Verification is a session-bound operation. Empty trusted IDs would
	// otherwise produce a verified code that cannot be bound to a user/tenant,
	// or be interpreted as a system-scoped authorization downstream.
	if strings.TrimSpace(command.UserID) == "" || strings.TrimSpace(command.OrganizationID) == "" {
		return apperrors.NewUnauthorized("authenticated user and organization are required")
	}

	ctx = tenantctx.WithTenantScope(ctx, command.OrganizationID, "", tenantctx.TenantFilterStrict)
	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		entry, err := tx.DeviceAuthCodes().GetByUserCode(ctx, command.UserCode)
		if err != nil {
			return apperrors.NewInvalidArgument("invalid user_code")
		}
		if entry.OrganizationID != command.OrganizationID {
			return apperrors.NewInvalidArgument("invalid user_code")
		}

		now := s.Clock.Now()
		if now.After(entry.ExpiresAt) {
			return apperrors.NewInvalidArgument("user_code has expired")
		}
		if entry.Verified {
			return apperrors.NewConflict("user_code already verified")
		}

		entry.Verified = true
		entry.VerifiedAt = &now
		entry.UserID = command.UserID
		entry.Username = command.Username
		entry.UpdatedAt = now
		if err := tx.DeviceAuthCodes().UpdateVerification(ctx, entry); err != nil {
			return apperrors.WrapInternal(err, "update device auth verification")
		}
		return nil
	})
}

// CancelDeviceAuthorization cancels a pending device authorization (RFC 8628 extension).
func (s *Service) CancelDeviceAuthorization(ctx context.Context, command DeviceCancelCommand) error {
	if strings.TrimSpace(command.DeviceCode) == "" {
		return apperrors.NewInvalidArgument("device_code is required")
	}
	if strings.TrimSpace(command.OrganizationID) == "" {
		return apperrors.NewUnauthorized("authenticated organization is required")
	}

	ctx = tenantctx.WithTenantScope(ctx, command.OrganizationID, "", tenantctx.TenantFilterStrict)
	return s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		entry, err := tx.DeviceAuthCodes().GetByDeviceCode(ctx, command.DeviceCode)
		if err != nil {
			return apperrors.NewNotFound("device_code not found")
		}
		if entry.OrganizationID != command.OrganizationID || entry.ClientID != strings.TrimSpace(command.ClientID) {
			return apperrors.NewUnauthorized("invalid_client")
		}
		if entry.Verified {
			return apperrors.NewConflict("device_code already verified, cannot cancel")
		}
		if err := tx.DeviceAuthCodes().DeleteByDeviceCode(ctx, command.DeviceCode); err != nil {
			return apperrors.WrapInternal(err, "cancel device authorization")
		}
		return nil
	})
}

func generateDeviceCode() (string, error) {
	b := make([]byte, deviceCodeLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func generateUserCode() (string, error) {
	b := make([]byte, userCodeRawLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = userCodeCharset[b[i]%byte(len(userCodeCharset))]
	}
	code := string(b)
	return code[:4] + "-" + code[4:], nil
}
