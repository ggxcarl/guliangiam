package auth

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	audit "github.com/guliangiam/guliangiam/internal/platform/outbox/providers/audit"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// RevokeTokenCommand represents an RFC 7009 Token Revocation request.
type RevokeTokenCommand struct {
	Token         string
	TokenTypeHint string // "access_token" or oauthRefreshToken
	ClientID      string
	ClientSecret  string
	// Client authentication material (RFC 7009 endpoint authenticates the
	// client like the token endpoint: secret, private_key_jwt or mTLS).
	ClientAuthMethod    string
	ClientAssertion     string
	ClientAssertionType string
	PeerCertificates    []*x509.Certificate
	TokenEndpointURL    string
}

// RevokeToken revokes a token per RFC 7009.
// Per Section 2.2, the endpoint always returns 200 OK even if the token
// does not exist or belongs to another client, to prevent information leakage.
func (s *Service) RevokeToken(ctx context.Context, command RevokeTokenCommand) error {
	if strings.TrimSpace(command.Token) == "" {
		return nil // Per RFC 7009, return success even for empty tokens.
	}

	// Authenticate the client with the same decision tree as the token
	// endpoint (secret / private_key_jwt / mTLS / public none).
	clientID := strings.TrimSpace(command.ClientID)
	if clientID == "" {
		// RFC 7009 §2.2.1: client authentication failures are 401 invalid_client.
		// The same message is used for every failure mode so an unknown client is
		// indistinguishable from a wrong secret (no enumeration oracle).
		return NewInvalidClientError("client authentication failed")
	}
	material := clientAuthMaterial{
		ClientSecret:        command.ClientSecret,
		ClientAssertion:     command.ClientAssertion,
		ClientAssertionType: command.ClientAssertionType,
		ClientAuthMethod:    command.ClientAuthMethod,
		PeerCertificates:    command.PeerCertificates,
	}
	var app *applicationdomain.Application
	err := s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		application, lookupErr := tx.Applications().GetByClientID(ctx, clientID)
		if lookupErr != nil || application == nil {
			// Equalise timing with the wrong-secret path.
			platformcrypto.BurnClientSecretVerification(command.ClientSecret)
			if lookupErr != nil && !tokenLookupNotFound(lookupErr) {
				// Only an absent client is an authentication failure. A database
				// or RLS outage must not be reported as bad client credentials.
				return revocationStoreError(lookupErr, "look up client for token revocation")
			}
			slog.DebugContext(ctx, "token revocation client lookup failed", "error", lookupErr)
			return NewInvalidClientError("client authentication failed")
		}
		if authErr := s.authenticateProtocolClient(ctx, tx, material, application, command.TokenEndpointURL); authErr != nil {
			return authErr
		}
		app = application
		return nil
	})
	if err != nil {
		return err
	}

	tokenHash := hashTokenValueForRevocation(command.Token)
	tokenTypeHint := strings.TrimSpace(command.TokenTypeHint)

	// Token rows live in the client's tenant, so the lookup and the revoke run
	// under a strict tenant scope. RLS hides other tenants; the organization
	// comparison below is the explicit invariant that does not rely on it.
	err = s.UOW.WithinTransaction(applicationTenantScope(ctx, app), func(ctx context.Context, tx appuow.UnitOfWork) error {
		now := s.Clock.Now()
		// RFC 7009 §2.1: the hint only optimizes the search. If the hinted type
		// is absent, and for an unrecognized hint, the server MUST search the
		// other supported token types as well.
		for _, tokenType := range oauthTokenSearchOrder(tokenTypeHint) {
			switch tokenType {
			case "access_token":
				token, lookupErr := tx.Tokens().GetByTokenHash(ctx, tokenHash)
				if lookupErr != nil {
					if tokenLookupNotFound(lookupErr) {
						continue
					}
					// A database/RLS failure is not proof that the token is absent.
					// Returning success here would falsely claim revocation completed.
					return revocationStoreError(lookupErr, "look up access token for revocation")
				}
				// Verify the token belongs to this client's application.
				if token.OrganizationID == app.OrganizationID && token.ApplicationID == app.ID {
					alreadyRevoked := token.RevokedAt != nil
					if revokeErr := tx.Tokens().Revoke(ctx, token.ID, now); revokeErr != nil {
						if tokenLookupNotFound(revokeErr) {
							return nil
						}
						return revocationStoreError(revokeErr, "revoke access token")
					}
					if !alreadyRevoked {
						return s.embedTokenRevocationAudit(ctx, tx, app, token.ID, token.UserID, "access_token")
					}
					return nil
				}
				return nil
			case oauthRefreshToken:
				refreshToken, lookupErr := tx.Tokens().GetRefreshByTokenHash(ctx, tokenHash)
				if lookupErr != nil {
					if tokenLookupNotFound(lookupErr) {
						continue
					}
					return revocationStoreError(lookupErr, "look up refresh token for revocation")
				}
				if refreshToken.OrganizationID == app.OrganizationID && refreshToken.ApplicationID == app.ID {
					alreadyRevoked := refreshToken.RevokedAt != nil
					if revokeErr := tx.Tokens().RevokeRefresh(ctx, refreshToken.ID, now); revokeErr != nil {
						// RevokeRefresh also serves rotation, where losing the race
						// means reuse. At this endpoint the row is already revoked,
						// so repeating RFC 7009 revocation is idempotent success.
						if errors.Is(revokeErr, tokendomain.ErrRefreshAlreadyRevoked) || tokenLookupNotFound(revokeErr) {
							return nil
						}
						return revocationStoreError(revokeErr, "revoke refresh token")
					}
					if !alreadyRevoked {
						return s.embedTokenRevocationAudit(ctx, tx, app, refreshToken.ID, refreshToken.UserID, oauthRefreshToken)
					}
				}
				return nil
			}
		}

		return nil
	})
	if err != nil {
		// RFC 7009's uniform success applies to unknown or foreign tokens, not
		// to a failed server-side lookup/write. Returning 200 here would tell
		// the client that a possibly live token was revoked.
		return err
	}
	return nil
}

// oauthTokenSearchOrder applies to RFC 7009 and RFC 7662. A recognized hint
// changes only lookup order; an empty or unknown hint uses the default order.
func oauthTokenSearchOrder(tokenTypeHint string) []string {
	if tokenTypeHint == oauthRefreshToken {
		return []string{oauthRefreshToken, "access_token"}
	}
	return []string{"access_token", oauthRefreshToken}
}

func tokenLookupNotFound(err error) bool {
	var appErr *apperrors.Error
	return errors.As(err, &appErr) && appErr != nil && appErr.Code == apperrors.CodeNotFound
}

func revocationStoreError(err error, operation string) error {
	var appErr *apperrors.Error
	if errors.As(err, &appErr) && appErr != nil && appErr.Code != apperrors.CodeInternal {
		return err
	}
	return apperrors.WrapInternal(err, operation)
}

func (s *Service) embedTokenRevocationAudit(
	ctx context.Context,
	tx appuow.UnitOfWork,
	app *applicationdomain.Application,
	tokenID, userID, tokenType string,
) error {
	return s.embedAuditEvent(
		tx, ctx,
		"", "", "protocol", "", "",
		app.OrganizationID, "",
		"protocol.token.revoked", "token", tokenID,
		"token", audit.EventProtocolTokenRevoked,
		map[string]any{
			"orgId":         app.OrganizationID,
			"applicationId": app.ID,
			"clientId":      app.ClientID,
			"userId":        userID,
			"tokenId":       tokenID,
			"tokenType":     tokenType,
		},
	)
}

func hashTokenValueForRevocation(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
