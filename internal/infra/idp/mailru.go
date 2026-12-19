package idp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	mailruAuthURL     = "https://oauth.mail.ru/login"
	mailruTokenURL    = "https://oauth.mail.ru/token"
	mailruUserInfoURL = "https://oauth.mail.ru/userinfo"
)

// MailruProvider keeps the existing mailru provider_type while using the
// repository's SSRF-guarded OAuth base. Goth's Mailru provider has no public
// HTTP-client injection point and otherwise falls back to http.DefaultClient.
type MailruProvider struct {
	BaseOAuthProvider
}

func NewMailruProvider(config *OAuthConfig) *MailruProvider {
	return &MailruProvider{BaseOAuthProvider: newBaseOAuth(config, mailruAuthURL, mailruTokenURL, mailruUserInfoURL)}
}

func (p *MailruProvider) GetUserInfo(ctx context.Context, token *OAuthToken) (*UserInfo, error) {
	if token == nil || token.AccessToken == "" {
		return nil, apperrors.NewUnauthorized("mailru access token is required")
	}
	endpoint, err := url.Parse(p.userURL)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "parse mailru userinfo URL")
	}
	query := endpoint.Query()
	query.Set("access_token", token.AccessToken)
	endpoint.RawQuery = query.Encode()
	body, status, err := p.requestJSON(ctx, http.MethodGet, endpoint.String(), nil, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apperrors.NewUnauthorizedf("get mailru user info failed (status %d)", status)
	}
	var raw struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Nickname  string `json:"nickname"`
		Image     string `json:"image"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, apperrors.WrapInvalidArgument(err, "parse mailru user info")
	}
	displayName := strings.TrimSpace(raw.FirstName + " " + raw.LastName)
	username := raw.Nickname
	if username == "" {
		username = raw.Email
	}
	return &UserInfo{
		ID:          raw.ID,
		Username:    username,
		Email:       raw.Email,
		DisplayName: displayName,
		AvatarURL:   raw.Image,
	}, nil
}
