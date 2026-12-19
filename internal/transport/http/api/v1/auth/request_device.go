package auth

import (
	"net/http"
	"strings"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	platformconfig "github.com/guliangiam/guliangiam/internal/platform/config"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformmtls "github.com/guliangiam/guliangiam/internal/platform/mtls"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

type DeviceAuthorizeRequest struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret,omitempty"`
	Scope        string `json:"scope,omitempty"`

	ClientAssertion     string `json:"clientAssertion,omitempty"`
	ClientAssertionType string `json:"clientAssertionType,omitempty"`
	ClientAuthMethod    string `json:"-"`
}

type DeviceTokenRequest struct {
	GrantType    string `json:"grantType,omitempty"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret,omitempty"`
	DeviceCode   string `json:"deviceCode"`

	ClientAssertion     string `json:"clientAssertion,omitempty"`
	ClientAssertionType string `json:"clientAssertionType,omitempty"`
	ClientAuthMethod    string `json:"-"`
}

type DeviceVerifyRequest struct {
	UserCode string `json:"userCode"`
}

type DeviceCancelRequest struct {
	DeviceCode string `json:"deviceCode"`
	ClientID   string `json:"clientId"`
}

func (r DeviceAuthorizeRequest) toCommand(httpRequest *http.Request) appauth.DeviceAuthorizeCommand {
	return appauth.DeviceAuthorizeCommand{
		ClientID: r.ClientID, ClientSecret: r.ClientSecret, Scope: r.Scope,
		IssuerURL:        platformconfig.IssuerURL(httpRequest),
		ClientAuthMethod: r.ClientAuthMethod, ClientAssertion: r.ClientAssertion,
		ClientAssertionType: r.ClientAssertionType,
		PeerCertificates:    platformmtls.PeerCertificatesFromRequest(httpRequest),
		TokenEndpointURL:    platformconfig.AbsoluteRequestURL(httpRequest),
	}
}

func (r DeviceTokenRequest) toCommand(httpRequest *http.Request) appauth.DeviceTokenCommand {
	return appauth.DeviceTokenCommand{
		ClientID: r.ClientID, ClientSecret: r.ClientSecret, DeviceCode: r.DeviceCode,
		ClientAuthMethod: r.ClientAuthMethod, ClientAssertion: r.ClientAssertion,
		ClientAssertionType: r.ClientAssertionType,
		PeerCertificates:    platformmtls.PeerCertificatesFromRequest(httpRequest),
		TokenEndpointURL:    platformconfig.AbsoluteRequestURL(httpRequest),
	}
}

// decodeDeviceOAuthRequest accepts both the console's historical camelCase
// JSON and RFC 8628 snake_case form/JSON. Client auth comes only from Basic,
// body credentials or an assertion, and mixed credentials are rejected.
func decodeDeviceOAuthRequest(r *http.Request, target any) error {
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(contentType, "application/x-www-form-urlencoded") ||
		strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseForm(); err != nil {
			return apperrors.NewInvalidArgument(err.Error())
		}
		switch request := target.(type) {
		case *DeviceAuthorizeRequest:
			*request = DeviceAuthorizeRequest{
				ClientID: strings.TrimSpace(r.Form.Get("client_id")), ClientSecret: strings.TrimSpace(r.Form.Get("client_secret")),
				Scope: strings.TrimSpace(r.Form.Get("scope")), ClientAssertion: strings.TrimSpace(r.Form.Get("client_assertion")),
				ClientAssertionType: strings.TrimSpace(r.Form.Get("client_assertion_type")),
			}
		case *DeviceTokenRequest:
			*request = DeviceTokenRequest{
				GrantType: strings.TrimSpace(r.Form.Get("grant_type")), ClientID: strings.TrimSpace(r.Form.Get("client_id")),
				ClientSecret: strings.TrimSpace(r.Form.Get("client_secret")), DeviceCode: strings.TrimSpace(r.Form.Get("device_code")),
				ClientAssertion: strings.TrimSpace(r.Form.Get("client_assertion")), ClientAssertionType: strings.TrimSpace(r.Form.Get("client_assertion_type")),
			}
		default:
			return apperrors.NewInvalidArgument("unsupported device request")
		}
	} else if err := decodeDeviceJSON(r, target); err != nil {
		return err
	}

	basicID, basicSecret, hasBasic, basicErr := parseBasicClientCredentials(r)
	if basicErr != nil {
		return basicErr
	}
	var clientID, clientSecret, assertion string
	switch request := target.(type) {
	case *DeviceAuthorizeRequest:
		clientID, clientSecret, assertion = request.ClientID, request.ClientSecret, request.ClientAssertion
	case *DeviceTokenRequest:
		clientID, clientSecret, assertion = request.ClientID, request.ClientSecret, request.ClientAssertion
	}
	if hasBasic && strings.TrimSpace(clientSecret) != "" {
		return appauth.NewInvalidClientError("a client must not use more than one client authentication method")
	}
	if strings.TrimSpace(assertion) != "" && (hasBasic || strings.TrimSpace(clientSecret) != "") {
		return appauth.NewInvalidClientError("a client assertion cannot be combined with another client authentication method")
	}
	method := ""
	if hasBasic {
		if strings.TrimSpace(clientID) != "" && clientID != basicID {
			return appauth.NewInvalidClientError("client_id does not match the Authorization header")
		}
		clientID, clientSecret = basicID, basicSecret
		method = "client_secret_basic"
	} else if strings.TrimSpace(clientSecret) != "" {
		method = "client_secret_post"
	} else if strings.TrimSpace(assertion) != "" {
		method = "private_key_jwt"
	}
	switch request := target.(type) {
	case *DeviceAuthorizeRequest:
		request.ClientID, request.ClientSecret, request.ClientAuthMethod = clientID, clientSecret, method
	case *DeviceTokenRequest:
		request.ClientID, request.ClientSecret, request.ClientAuthMethod = clientID, clientSecret, method
	}
	return nil
}

type deviceAuthorizeRequestWire struct {
	ClientID                 string `json:"clientId"`
	SnakeClientID            string `json:"client_id"`
	ClientSecret             string `json:"clientSecret"`
	SnakeClientSecret        string `json:"client_secret"`
	Scope                    string `json:"scope"`
	ClientAssertion          string `json:"clientAssertion"`
	SnakeClientAssertion     string `json:"client_assertion"`
	ClientAssertionType      string `json:"clientAssertionType"`
	SnakeClientAssertionType string `json:"client_assertion_type"`
}

type deviceTokenRequestWire struct {
	GrantType                string `json:"grantType"`
	SnakeGrantType           string `json:"grant_type"`
	ClientID                 string `json:"clientId"`
	SnakeClientID            string `json:"client_id"`
	ClientSecret             string `json:"clientSecret"`
	SnakeClientSecret        string `json:"client_secret"`
	DeviceCode               string `json:"deviceCode"`
	SnakeDeviceCode          string `json:"device_code"`
	ClientAssertion          string `json:"clientAssertion"`
	SnakeClientAssertion     string `json:"client_assertion"`
	ClientAssertionType      string `json:"clientAssertionType"`
	SnakeClientAssertionType string `json:"client_assertion_type"`
}

func decodeDeviceJSON(r *http.Request, target any) error {
	switch request := target.(type) {
	case *DeviceAuthorizeRequest:
		var wire deviceAuthorizeRequestWire
		if err := route.DecodeJSON(r, &wire); err != nil {
			return err
		}
		clientID, err := deviceAlias("client_id", wire.ClientID, wire.SnakeClientID)
		if err != nil {
			return err
		}
		secret, err := deviceAlias("client_secret", wire.ClientSecret, wire.SnakeClientSecret)
		if err != nil {
			return err
		}
		assertion, err := deviceAlias("client_assertion", wire.ClientAssertion, wire.SnakeClientAssertion)
		if err != nil {
			return err
		}
		assertionType, err := deviceAlias("client_assertion_type", wire.ClientAssertionType, wire.SnakeClientAssertionType)
		if err != nil {
			return err
		}
		*request = DeviceAuthorizeRequest{ClientID: clientID, ClientSecret: secret, Scope: wire.Scope, ClientAssertion: assertion, ClientAssertionType: assertionType}
	case *DeviceTokenRequest:
		var wire deviceTokenRequestWire
		if err := route.DecodeJSON(r, &wire); err != nil {
			return err
		}
		grantType, err := deviceAlias("grant_type", wire.GrantType, wire.SnakeGrantType)
		if err != nil {
			return err
		}
		clientID, err := deviceAlias("client_id", wire.ClientID, wire.SnakeClientID)
		if err != nil {
			return err
		}
		secret, err := deviceAlias("client_secret", wire.ClientSecret, wire.SnakeClientSecret)
		if err != nil {
			return err
		}
		deviceCode, err := deviceAlias("device_code", wire.DeviceCode, wire.SnakeDeviceCode)
		if err != nil {
			return err
		}
		assertion, err := deviceAlias("client_assertion", wire.ClientAssertion, wire.SnakeClientAssertion)
		if err != nil {
			return err
		}
		assertionType, err := deviceAlias("client_assertion_type", wire.ClientAssertionType, wire.SnakeClientAssertionType)
		if err != nil {
			return err
		}
		*request = DeviceTokenRequest{GrantType: grantType, ClientID: clientID, ClientSecret: secret, DeviceCode: deviceCode, ClientAssertion: assertion, ClientAssertionType: assertionType}
	default:
		return apperrors.NewInvalidArgument("unsupported device request")
	}
	return nil
}

func deviceAlias(field, camel, snake string) (string, error) {
	camel, snake = strings.TrimSpace(camel), strings.TrimSpace(snake)
	if camel != "" && snake != "" && camel != snake {
		return "", apperrors.NewInvalidArgumentf("conflicting values for %s", field)
	}
	if camel != "" {
		return camel, nil
	}
	return snake, nil
}

func (r DeviceVerifyRequest) toCommand(httpRequest *http.Request) appauth.DeviceVerifyCommand {
	// The verified user/tenant must come from the authenticated session. The
	// previous DTO only copied the username, so the device row had empty IDs and
	// token redemption could not bind the authorization to a real account.
	session, _ := SessionContextFromContext(httpRequest.Context())
	return appauth.DeviceVerifyCommand{
		UserCode:       r.UserCode,
		OrganizationID: session.OrganizationID,
		UserID:         session.UserID,
		Username:       session.Username,
	}
}

func (r DeviceCancelRequest) toCommand(httpRequest *http.Request) appauth.DeviceCancelCommand {
	session, _ := SessionContextFromContext(httpRequest.Context())
	return appauth.DeviceCancelCommand{
		DeviceCode: r.DeviceCode, ClientID: r.ClientID,
		OrganizationID: session.OrganizationID,
	}
}

type ClientCredentialsRequest struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Scope        string `json:"scope,omitempty"`
}

func (r ClientCredentialsRequest) Validate() error {
	if err := validateOptionalString("clientId", r.ClientID); err != nil {
		return err
	}
	if err := validateOptionalString("clientSecret", r.ClientSecret); err != nil {
		return err
	}
	return validateOptionalString("scope", r.Scope)
}

func (r ClientCredentialsRequest) toCommand(httpRequest *http.Request) appauth.ExchangeClientCredentialsCommand {
	return appauth.ExchangeClientCredentialsCommand{
		ClientID:         r.ClientID,
		ClientSecret:     r.ClientSecret,
		Scope:            r.Scope,
		PeerCertificates: platformmtls.PeerCertificatesFromRequest(httpRequest),
	}
}
