package bootstrap

import (
	"context"
	"errors"
	"strings"

	"github.com/go-ldap/ldap/v3"
	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	appldaps "github.com/guliangiam/guliangiam/internal/app/ldaps"
	apporders "github.com/guliangiam/guliangiam/internal/app/orders"
	apppayments "github.com/guliangiam/guliangiam/internal/app/payments"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	commerceuow "github.com/guliangiam/guliangiam/internal/app/uow/commerce"
	"github.com/guliangiam/guliangiam/internal/domain/providers"
	infrafaceid "github.com/guliangiam/guliangiam/internal/infra/faceid"
	"github.com/guliangiam/guliangiam/internal/infra/idp"
	infraldap "github.com/guliangiam/guliangiam/internal/infra/ldap"
	infrapayment "github.com/guliangiam/guliangiam/internal/infra/payment"
	postgresuow "github.com/guliangiam/guliangiam/internal/infra/postgres/uow"
	"github.com/guliangiam/guliangiam/internal/infra/saml"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// exchangeSocialCodeWithIDP returns the adapter that wires the app layer's
// social login to the actual IDP infrastructure. This function satisfies the
// appauth.ExchangeSocialCodeFunc signature and is set via
// appauth.SetSocialLoginAdapters during bootstrap. replayStore carries the
// process/shared SAML Response-ID consumption state.
func exchangeSocialCodeWithIDP(replayStore saml.ReplayStore) appauth.ExchangeSocialCodeFunc {
	return func(ctx context.Context, config appauth.SocialProviderConfig, code string) (*appauth.SocialUserInfo, error) {
		factory := idp.NewFactory()
		domainProvider := socialDomainProvider(config)

		idpProvider, err := factory.GetProviderWithOptions(domainProvider, idp.ProviderOptions{
			CodeVerifier:         config.CodeVerifier,
			SAMLState:            config.State,
			SAMLReplayStore:      replayStore,
			SAMLReplayOrgID:      config.OrganizationID,
			SAMLReplayProviderID: config.ProviderID,
		})
		if err != nil {
			return nil, apperrors.WrapInternalf(err, "create idp provider")
		}
		if binder, ok := idpProvider.(idp.NonceBinder); ok && strings.TrimSpace(config.Nonce) != "" {
			binder.SetExpectedNonce(config.Nonce)
		}

		oauthToken, err := idpProvider.ExchangeCode(ctx, code)
		if err != nil {
			return nil, err
		}

		userInfo, err := idpProvider.GetUserInfo(ctx, oauthToken)
		if err != nil {
			// A rejected nonce is an authentication failure, not an internal
			// error; keep its 401 semantics so the app layer reports it.
			var appErr *apperrors.Error
			if errors.As(err, &appErr) && appErr.Code == apperrors.CodeUnauthorized {
				return nil, err
			}
			return nil, apperrors.WrapInternalf(err, "get user info")
		}

		return &appauth.SocialUserInfo{
			ID:            userInfo.ID,
			Username:      userInfo.Username,
			DisplayName:   userInfo.DisplayName,
			Email:         userInfo.Email,
			EmailVerified: userInfo.EmailVerified,
			Phone:         userInfo.Phone,
			PhoneVerified: userInfo.PhoneVerified,
			AvatarURL:     userInfo.AvatarURL,
			AuthnContext:  userInfo.AuthnContext,
			AccessToken:   oauthToken.AccessToken,
		}, nil
	}
}

// getSocialRedirectURLWithIDP is the adapter that generates the redirect URL
// for a social login provider using the IDP infrastructure.
func getSocialRedirectURLWithIDP(ctx context.Context, config appauth.SocialProviderConfig, state string) (string, error) {
	factory := idp.NewFactory()
	domainProvider := socialDomainProvider(config)

	idpProvider, err := factory.GetProvider(domainProvider)
	if err != nil {
		return "", apperrors.WrapInternalf(err, "create idp provider")
	}

	options := idp.AuthorizationRequestOptions{
		Nonce:               config.Nonce,
		CodeChallenge:       config.CodeChallenge,
		CodeChallengeMethod: config.CodeChallengeMethod,
	}
	if requestProvider, ok := idpProvider.(idp.AuthorizationRequestProvider); ok && (options.Nonce != "" || options.CodeChallenge != "") {
		return requestProvider.GetRedirectURLWithOptions(state, options)
	}
	return idpProvider.GetRedirectURL(state)
}

// socialDomainProvider maps the app-layer config back to the domain row shape
// the IDP factory reads. Without the auth/token/user-info/issuer fields,
// host-based adapters (Okta/Auth0/Casdoor) built relative URLs. The SAML
// columns (SP entity ID, SSO URL, certificate, metadata) must survive the
// round-trip or the SP adapter cannot enforce audience/recipient/signature.
func socialDomainProvider(config appauth.SocialProviderConfig) *providers.Provider {
	return &providers.Provider{
		Category:     providers.ProviderCategory(config.Category),
		ProviderType: providers.ProviderType(config.ProviderType),
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		ProviderURL:  config.RedirectURI,
		CallbackUrl:  config.RedirectURI,
		IssuerUrl:    config.IssuerURL,
		AuthUrl:      config.AuthURL,
		TokenUrl:     config.TokenURL,
		UserInfoUrl:  config.UserInfoURL,
		Host:         config.Host,
		Scopes:       append([]string{}, config.Scopes...),
		EnablePkce:   config.EnablePkce,
		EnableProxy:  config.EnableProxy,
		HttpHeaders:  config.HTTPHeaders,
		IdPEntityId:  config.IdPEntityID,
		SsoUrl:       config.SsoURL,
		Cert:         config.SAMLCert,
		Metadata:     config.SAMLMetadata,
	}
}

// buildLDAPLoginFilter keeps the three trust boundaries separate: the login
// username is an assertion value and is escaped, attributeName is validated as
// bare filter structure, and the administrator filter is preserved verbatim as
// one complete child of the final AND expression.
func buildLDAPLoginFilter(username, attributeName, filter string) (string, error) {
	if attributeName == "" {
		attributeName = "uid"
	}
	if err := appldaps.ValidateLDAPAttributeName(attributeName); err != nil {
		return "", err
	}
	if err := appldaps.ValidateLDAPFilter(filter); err != nil {
		return "", err
	}

	userFilter := "(" + attributeName + "=" + ldap.EscapeFilter(username) + ")"
	if filter == "" {
		return userFilter, nil
	}
	return "(&" + filter + userFilter + ")", nil
}

// ldapBindAndSearch is the adapter that connects the app layer's LDAP login
// to the actual LDAP client infrastructure. It performs a user bind + search
// to authenticate and retrieve user info from an external LDAP directory.
func ldapBindAndSearch(ctx context.Context, host string, port int, bindDN, bindPassword, baseDN string, useTLS bool, username, password, filter, attributeName string) (*appauth.LdapUserInfo, error) {
	// Validate and compose the filter before opening a directory connection.
	// This also protects login from unsafe historical configuration rows that
	// predate create/patch validation.
	searchFilter, err := buildLDAPLoginFilter(username, attributeName, filter)
	if err != nil {
		return nil, err
	}

	client := infraldap.NewClient()

	// Step 1: Connect with the service account (bindDN) to search for the user.
	conn, err := client.Connect(host, port, bindDN, bindPassword, useTLS)
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "LDAP service bind failed")
	}
	defer conn.Close()

	// Step 2: Search for the user entry.
	users, err := client.SearchUsers(conn, baseDN, searchFilter, nil)
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "LDAP user search failed")
	}
	if len(users) == 0 {
		return nil, apperrors.NewNotFoundf("LDAP user not found: %s", username)
	}

	ldapUser := users[0]

	// Step 4: Re-bind as the user to verify their password.
	userConn, err := client.Connect(host, port, ldapUser.DN, password, useTLS)
	if err != nil {
		return nil, apperrors.NewInvalidArgument("LDAP user bind failed: invalid credentials")
	}
	userConn.Close()

	// Step 5: Return the user info.
	return &appauth.LdapUserInfo{
		UID:         ldapUser.UID,
		CommonName:  ldapUser.CommonName,
		Email:       ldapUser.Email,
		Phone:       ldapUser.Telephone,
		Mobile:      ldapUser.Mobile,
		Department:  ldapUser.Department,
		Title:       ldapUser.Title,
		EmployeeNum: ldapUser.EmployeeNumber,
		DN:          ldapUser.DN,
	}, nil
}

// createPaymentWithGateway is the adapter that wires the app layer's order service
// to the actual payment gateway infrastructure. It creates a payment request with
// the payment provider and returns the payment URL and trade number.
func createPaymentWithGateway(ctx context.Context, orderID string, amount float64, currency, subject, notifyURL, returnUrl string) (paymentURL, tradeNo string, err error) {
	providerType := envOrEmpty("PAYMENT_PROVIDER")
	if providerType == "" {
		return "", "", apperrors.NewUnavailable("payment gateway not configured: PAYMENT_PROVIDER env var not set")
	}

	config := map[string]string{
		"appId":                envOrEmpty("PAYMENT_APP_ID"),
		"privateKey":           envOrEmpty("PAYMENT_PRIVATE_KEY"),
		"publicKey":            envOrEmpty("PAYMENT_PUBLIC_KEY"),
		"mchId":                envOrEmpty("PAYMENT_MCH_ID"),
		paymentConfigAPIKey:    envOrEmpty("PAYMENT_API_KEY"),
		paymentConfigIsSandbox: envOrEmpty("PAYMENT_IS_SANDBOX"),
	}

	gateway, err := infrapayment.NewGateway(providerType, config)
	if err != nil {
		return "", "", apperrors.WrapInternalf(err, "create payment gateway")
	}

	result, err := gateway.CreatePayment(ctx, orderID, amount, currency, subject, notifyURL, returnUrl)
	if err != nil {
		return "", "", apperrors.WrapInternalf(err, "create payment")
	}

	return result.PaymentURL, result.TradeNo, nil
}

// queryPaymentWithGateway is the adapter that wires the app layer's order service
// to the actual payment gateway infrastructure for querying payment status.
func queryPaymentWithGateway(ctx context.Context, outTradeNo string) (apporders.PaymentOutcome, error) {
	providerType := envOrEmpty("PAYMENT_PROVIDER")
	if providerType == "" {
		return apporders.PaymentOutcomeUnknown, apperrors.NewUnavailable("payment gateway not configured: PAYMENT_PROVIDER env var not set")
	}

	config := map[string]string{
		"appId":                envOrEmpty("PAYMENT_APP_ID"),
		"privateKey":           envOrEmpty("PAYMENT_PRIVATE_KEY"),
		"publicKey":            envOrEmpty("PAYMENT_PUBLIC_KEY"),
		"mchId":                envOrEmpty("PAYMENT_MCH_ID"),
		paymentConfigAPIKey:    envOrEmpty("PAYMENT_API_KEY"),
		paymentConfigIsSandbox: envOrEmpty("PAYMENT_IS_SANDBOX"),
	}

	gateway, err := infrapayment.NewGateway(providerType, config)
	if err != nil {
		return apporders.PaymentOutcomeUnknown, apperrors.WrapInternalf(err, "create payment gateway")
	}

	result, err := gateway.QueryPayment(ctx, outTradeNo)
	if err != nil {
		return apporders.PaymentOutcomeUnknown, apperrors.WrapInternalf(err, "query payment")
	}

	// The channel speaks its own status vocabulary; the payment port is the
	// only translator, so orders receives an already-resolved outcome.
	return apppayments.OrderPaymentPort{}.TranslateTradeStatus(providerType, result.Status), nil
}

// newFaceVerifier selects the FaceVerifier for a provider row. Unknown, empty
// and unadapted provider types fail closed; there is no Aliyun compatibility
// fallback.
func newFaceVerifier(providerType, accessKeyID, accessKeySecret, endpoint string) (infrafaceid.FaceVerifier, error) {
	normalized := strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(providerType))
	switch normalized {
	case "localuniface", "uniface":
		return infrafaceid.NewLocalUniFaceVerifier(endpoint, accessKeySecret), nil
	case "aliyun", "aliyunfacebody":
		return infrafaceid.NewAliyunVerifier(accessKeyID, accessKeySecret, endpoint), nil
	default:
		return nil, apperrors.NewUnimplemented("unsupported face id provider type")
	}
}

// verifyFaceIdLiveness is the adapter that wires the app layer's Face ID login
// to the actual FaceVerifier infrastructure.
func verifyFaceIdLiveness(ctx context.Context, providerType, accessKeyID, accessKeySecret, endpoint, sessionID, challenge, imageData, deviceInfo string) (isLive bool, score float64, scoreScale, providerSessionID string, challengeBound bool, err error) {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(challenge) == "" {
		return false, 0, "", "", false, apperrors.NewUnauthorized("face id session or challenge is missing")
	}
	verifier, err := newFaceVerifier(providerType, accessKeyID, accessKeySecret, endpoint)
	if err != nil {
		return false, 0, "", "", false, err
	}
	result, err := verifier.VerifyLiveness(ctx, imageData, deviceInfo)
	if err != nil {
		return false, 0, "", "", false, err
	}
	return result.IsLive, result.Score, result.ScoreScale, result.SessionID, false, nil
}

// compareFaceIdWithTemplate is the adapter that wires the app layer's Face ID
// login to the actual FaceVerifier infrastructure.
func compareFaceIdWithTemplate(ctx context.Context, providerType, accessKeyID, accessKeySecret, endpoint, sessionID, challenge, imageData, storedTemplate string) (matched bool, score float64, scoreScale string, challengeBound bool, err error) {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(challenge) == "" {
		return false, 0, "", false, apperrors.NewUnauthorized("face id session or challenge is missing")
	}
	verifier, err := newFaceVerifier(providerType, accessKeyID, accessKeySecret, endpoint)
	if err != nil {
		return false, 0, "", false, err
	}
	result, err := verifier.CompareFace(ctx, imageData, storedTemplate)
	if err != nil {
		return false, 0, "", false, err
	}
	return result.IsMatch, result.Confidence, result.ScoreScale, false, nil
}

var (
	_ appuow.UnitOfWork             = (*postgresuow.UnitOfWork)(nil)
	_ appuow.IdentityUoW            = (*postgresuow.UnitOfWork)(nil)
	_ appuow.AuthUoW                = (*postgresuow.UnitOfWork)(nil)
	_ appuow.AuthnUoW               = (*postgresuow.UnitOfWork)(nil)
	_ appuow.AuditUoW               = (*postgresuow.UnitOfWork)(nil)
	_ commerceuow.CommerceAccessors = (*postgresuow.UnitOfWork)(nil)
	_ appuow.InfraUoW               = (*postgresuow.UnitOfWork)(nil)
	_ appuow.UnitOfWork             = postgresuow.UnitOfWork{}
	_ appuow.IdentityUoW            = postgresuow.UnitOfWork{}
	_ appuow.AuthUoW                = postgresuow.UnitOfWork{}
	_ appuow.AuthnUoW               = postgresuow.UnitOfWork{}
	_ appuow.AuditUoW               = postgresuow.UnitOfWork{}
	_ commerceuow.CommerceAccessors = postgresuow.UnitOfWork{}
	_ appuow.InfraUoW               = postgresuow.UnitOfWork{}
)
