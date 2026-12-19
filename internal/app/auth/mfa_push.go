package auth

import (
	"context"
	"strings"
	"time"

	appmfa "github.com/guliangiam/guliangiam/internal/app/mfa"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	sessionsdomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	audit "github.com/guliangiam/guliangiam/internal/platform/outbox/providers/audit"
)

// InitiatePushMfaCommand represents the command to initiate a push MFA request.
type InitiatePushMfaCommand struct {
	OrganizationID string
	// UserID is the authenticated session user. Transport binds it to
	// SessionContext.UserID and rejects an explicit body mismatch (403); the
	// service never accepts a caller-chosen foreign target.
	UserID        string
	ApplicationID string
	IPAddress     string
}

// InitiatePushMfaResult represents the result of initiating a push MFA request.
type InitiatePushMfaResult struct {
	ChallengeID    string
	ChallengeState string
	ExpiresAt      time.Time
}

// InitiatePushMfa creates a challenge and enqueues its push notification in the
// same transaction. The Outbox handler delivers the notification after commit.
func (s *Service) InitiatePushMfa(ctx context.Context, command InitiatePushMfaCommand) (*InitiatePushMfaResult, error) {
	// The target always comes from the verified session. An empty subject is
	// rejected before any lookup, and a session principal without a local row
	// is reported as unauthenticated rather than as a distinguishable 404.
	sessionUserID := strings.TrimSpace(command.UserID)
	if sessionUserID == "" {
		return nil, apperrors.NewUnauthorized("authentication required")
	}
	command.UserID = sessionUserID

	var result *InitiatePushMfaResult
	err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		now := s.Clock.Now()

		user, err := tx.Users().GetByID(ctx, command.UserID)
		if err != nil {
			if appErr := apperrors.FromError(err); appErr.Code == apperrors.CodeNotFound {
				return apperrors.NewUnauthorized("authentication required")
			}
			return err
		}

		requestedOrganizationID := strings.TrimSpace(command.OrganizationID)
		if requestedOrganizationID != "" && requestedOrganizationID != user.OrganizationID {
			return apperrors.NewForbidden("organization does not belong to the authenticated user")
		}
		organization, err := tx.Organizations().GetByID(ctx, user.OrganizationID)
		if err != nil {
			return err
		}
		applicationReference := strings.TrimSpace(command.ApplicationID)
		if applicationReference == "" {
			applicationReference = organization.Slug
		}
		application, err := resolveApplicationReference(ctx, tx.Applications(), organization, applicationReference)
		if err != nil {
			return err
		}
		if application.OrganizationID != user.OrganizationID {
			return apperrors.NewInvalidArgument("application does not belong to organization")
		}

		receiver := strings.TrimSpace(user.MfaPushReceiver)
		if receiver == "" {
			return apperrors.NewUnauthorized("push mfa receiver is not configured for the user")
		}
		providerID := strings.TrimSpace(user.MfaPushProvider)
		if providerID == "" {
			return apperrors.NewUnauthorized("push mfa provider is not configured for the user")
		}

		if _, err := resolvePushProvider(ctx, tx, providerID, user.OrganizationID); err != nil {
			return err
		}

		// Create the challenge before enqueueing its notification. Both writes
		// share this transaction; a rollback therefore cannot leak a push.
		challengeID, err := s.UUIDGenerator.NewString()
		if err != nil {
			return apperrors.NewInternal("generate challenge id")
		}

		challenge := &mfachallengedomain.Challenge{
			ID:             challengeID,
			OrganizationID: user.OrganizationID,
			UserID:         command.UserID,
			ApplicationID:  application.ID,
			State:          mfachallengedomain.StatePushPending,
			MethodType:     mfaTypePush,
			ExpiresAt:      now.Add(mfaChallengeTTL),
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}
		if err := tx.MfaChallenges().Create(ctx, challenge); err != nil {
			return err
		}
		if err := s.embedAuditOutboxPlain(
			tx,
			ctx,
			command.IPAddress,
			"",
			"",
			challenge.OrganizationID,
			challenge.UserID,
			"mfa.challenge.created",
			loginMethodMFA,
			challenge.ID,
			loginMethodMFA,
			"mfa.challenge.created",
			map[string]any{},
		); err != nil {
			return err
		}
		if err := enqueuePushMfaNotification(ctx, tx, challenge, user, now, command.IPAddress); err != nil {
			return err
		}

		result = &InitiatePushMfaResult{
			ChallengeID:    challenge.ID,
			ChallengeState: challenge.State,
			ExpiresAt:      challenge.ExpiresAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

// VerifyPushMfaCommand represents the command to verify a push MFA approval.
type VerifyPushMfaCommand struct {
	ChallengeID string
	// UserID is the authenticated session user; transport binds it. The
	// challenge must belong to this user before its state can be observed.
	UserID             string
	SessionID          string
	SessionAccessToken string
}

// VerifyPushMfaResult represents the result of verifying a push MFA approval.
type VerifyPushMfaResult struct {
	Approved bool
}

// VerifyPushMfa only polls challenge state. Login is the sole successful
// consumption point, so approval polling cannot race the conditional delete.
func (s *Service) VerifyPushMfa(ctx context.Context, command VerifyPushMfaCommand) (*VerifyPushMfaResult, error) {
	challengeID := strings.TrimSpace(command.ChallengeID)
	if challengeID == "" {
		return nil, apperrors.NewInvalidArgument("challengeId is required")
	}
	// The caller can only observe a challenge minted for its own session. A
	// foreign challenge shares the login-challenge module's invalid/expired
	// rejection shape with a missing one, so verify is not an existence oracle.
	sessionUserID := strings.TrimSpace(command.UserID)
	if sessionUserID == "" {
		return nil, invalidChallengeError()
	}

	var result *VerifyPushMfaResult
	err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		now := s.Clock.Now()

		user, err := tx.Users().GetByID(ctx, sessionUserID)
		if err != nil {
			if apperrors.FromError(err).Code == apperrors.CodeNotFound {
				return invalidChallengeError()
			}
			return err
		}
		if user == nil || user.OrganizationID == "" {
			return invalidChallengeError()
		}
		sessionApplicationID, err := pushChallengeApplicationID(ctx, tx, command.SessionID, command.SessionAccessToken, sessionUserID, user.OrganizationID, now)
		if err != nil {
			return err
		}

		challenge, err := tx.MfaChallenges().GetByID(ctx, challengeID)
		if err != nil {
			if appErr := apperrors.FromError(err); appErr.Code == apperrors.CodeNotFound {
				auditPushMfaRejection(ctx, challengeID, sessionUserID, "challenge_missing_or_consumed")
				return invalidChallengeError()
			}
			return err
		}
		if challenge.UserID != sessionUserID {
			auditPushMfaRejection(ctx, challenge.ID, sessionUserID, "challenge_not_owned")
			return invalidChallengeError()
		}
		if challenge.OrganizationID != user.OrganizationID {
			auditPushMfaRejection(ctx, challenge.ID, sessionUserID, "challenge_organization_mismatch")
			return invalidChallengeError()
		}
		if challenge.MethodType != mfaTypePush || challenge.ApplicationID != sessionApplicationID {
			auditPushMfaRejection(ctx, challenge.ID, sessionUserID, "challenge_method_or_application_mismatch")
			return invalidChallengeError()
		}

		if !challenge.ExpiresAt.After(now) {
			auditPushMfaRejection(ctx, challenge.ID, sessionUserID, "challenge_expired")
			return apperrors.NewUnauthorized("push mfa challenge has expired")
		}

		switch challenge.State {
		case mfachallengedomain.StateApproved:
			result = &VerifyPushMfaResult{Approved: true}
			return nil
		case mfachallengedomain.StateRejected:
			auditPushMfaRejection(ctx, challenge.ID, sessionUserID, "challenge_rejected")
			return apperrors.NewUnauthorized("push approval rejected")
		case mfachallengedomain.StatePushPending:
			result = &VerifyPushMfaResult{Approved: false}
			return nil
		default:
			return apperrors.NewInvalidArgumentf("unexpected push challenge state: %q", challenge.State)
		}
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

// auditPushMfaRejection records a refused push-MFA verification on the platform
// audit stream. It reuses the auth login-failure category because this endpoint
// is the second-factor step of the same authentication flow.
func auditPushMfaRejection(ctx context.Context, challengeID, actorID, reason string) {
	audit.SlogAudit(ctx, audit.EventAuthLoginFailed,
		"mfa.challenge_id", challengeID,
		"mfa.actor_id", actorID,
		"mfa.reason", reason,
	)
}

// EnablePushMfaCommand represents the command to enable push MFA for a user.
type EnablePushMfaCommand struct {
	// UserID is the authenticated session user. Transport binds it to
	// SessionContext.UserID and rejects an explicit body mismatch (403); the
	// service itself must never receive a caller-chosen foreign target.
	UserID            string
	MfaPushReceiver   string
	MfaPushProvider   string
	PreviousSessionID string // S9-sensitive
}

// EnablePushMfa enables Push MFA for the user, storing the receiver and provider
// configuration and adding a push method to the user's MFA methods.
func (s *Service) EnablePushMfa(ctx context.Context, command EnablePushMfaCommand) (string, string, error) {
	newSessionID := ""
	sessionCredential := ""
	err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		user, err := tx.Users().GetByID(ctx, command.UserID)
		if err != nil {
			return err
		}
		if err := appmfa.EnsureMethodEnabled(ctx, tx.Organizations(), s.PolicyInheritance, user.OrganizationID, mfaTypePush); err != nil {
			return err
		}

		receiver := strings.TrimSpace(command.MfaPushReceiver)
		if receiver == "" {
			return apperrors.NewInvalidArgument("mfaPushReceiver is required")
		}
		providerID := strings.TrimSpace(command.MfaPushProvider)
		if providerID == "" {
			return apperrors.NewInvalidArgument("mfaPushProvider is required")
		}

		if _, err := resolvePushProvider(ctx, tx, providerID, user.OrganizationID); err != nil {
			return err
		}

		// Update user push MFA fields.
		user.MfaPushEnabled = true
		user.MfaPushReceiver = receiver
		user.MfaPushProvider = providerID

		// Add or update the push MFA method in the user's MFA methods.
		found := false
		for i := range user.MfaMethods {
			if user.MfaMethods[i].MethodType != mfaTypePush {
				continue
			}
			user.MfaMethods[i].Enabled = true
			user.MfaMethods[i].Verified = true
			user.MfaMethods[i].DisplayName = "Push Notification"
			found = true
			break
		}
		if !found {
			methodID, err := s.UUIDGenerator.NewString()
			if err != nil {
				return apperrors.NewInternal("generate mfa method id")
			}
			user.MfaMethods = append(user.MfaMethods, userdomain.UserMfaMethod{
				ID:          methodID,
				UserID:      user.ID,
				MethodType:  mfaTypePush,
				Enabled:     true,
				Verified:    true,
				DisplayName: "Push Notification",
			})
		}

		user.Revision++
		if err := tx.Users().Update(ctx, user); err != nil {
			return err
		}

		if err := tx.Users().ReplaceMfaMethods(ctx, user.ID, user.MfaMethods); err != nil {
			return err
		}

		if err := s.embedAuditOutboxPlain(
			tx,
			ctx,
			"",
			"",
			"",
			user.OrganizationID,
			user.ID,
			"user.updated",
			"user",
			user.ID,
			"user",
			"user.updated",
			map[string]any{},
		); err != nil {
			return err
		}
		// S9-sensitive: enabling a second factor elevates the account's assurance level.
		// Revoke the old session and issue a fresh opaque ID — any pre-planted cookie
		// is now dead, preventing session fixation on the just-hardened account.
		if strings.TrimSpace(command.PreviousSessionID) != "" {
			now := s.Clock.Now().UTC()
			oldSess, getErr := tx.Sessions().GetByID(ctx, command.PreviousSessionID)
			if getErr != nil {
				code := apperrors.FromError(getErr).Code
				if code != apperrors.CodeNotFound && code != apperrors.CodeUnauthorized {
					return apperrors.WrapInternal(getErr, "read previous session for push MFA rotation")
				}
			} else if oldSess != nil {
				if err := s.embedAuditOutboxPlain(
					tx,
					ctx,
					"",
					"",
					"",
					"",
					"",
					"session.revoked",
					"session",
					command.PreviousSessionID,
					"session",
					"session.revoked",
					map[string]any{},
				); err != nil {
					return err
				}
				// Not best-effort: a failed revoke rolls the whole rotation back
				// instead of leaving the old session alive next to the new one.
				if err := revokePreviousSessionForRotation(ctx, tx.Sessions(), command.PreviousSessionID, now); err != nil {
					return err
				}
				fresh, credential, issErr := rotateSessionIssuance(s, oldSess, now, now.Add(30*24*time.Hour))
				if issErr != nil {
					return issErr
				}
				if cErr := createRotatedSession(ctx, tx, fresh); cErr != nil {
					return cErr
				}
				sessionCredential = credential
				newSessionID = fresh.ID
			}
		}
		return nil
	})
	return newSessionID, sessionCredential, err
}

// DisablePushMfaCommand represents the command to disable push MFA for a user.
type DisablePushMfaCommand struct {
	// UserID is the authenticated session user; transport rejects an explicit
	// body mismatch before this command is built.
	UserID            string
	PreviousSessionID string // S9-sensitive
}

// DisablePushMfa disables Push MFA for the user, clearing the receiver and provider
// configuration and removing the push method from the user's MFA methods.
func (s *Service) DisablePushMfa(ctx context.Context, command DisablePushMfaCommand) (string, string, error) {
	newSessionID := ""
	sessionCredential := ""
	err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		user, err := tx.Users().GetByID(ctx, command.UserID)
		if err != nil {
			return err
		}

		// Clear user push MFA fields.
		user.MfaPushEnabled = false
		user.MfaPushReceiver = ""
		user.MfaPushProvider = ""

		// Remove the push MFA method from the user's MFA methods.
		methods := make([]userdomain.UserMfaMethod, 0, len(user.MfaMethods))
		for _, method := range user.MfaMethods {
			if method.MethodType != mfaTypePush {
				methods = append(methods, method)
			}
		}
		user.MfaMethods = methods

		user.Revision++
		if err := tx.Users().Update(ctx, user); err != nil {
			return err
		}

		if err := tx.Users().ReplaceMfaMethods(ctx, user.ID, user.MfaMethods); err != nil {
			return err
		}

		if err := s.embedAuditOutboxPlain(
			tx,
			ctx,
			"",
			"",
			"",
			user.OrganizationID,
			user.ID,
			"user.updated",
			"user",
			user.ID,
			"user",
			"user.updated",
			map[string]any{},
		); err != nil {
			return err
		}
		// AC-AUTH-009: removing MFA is a credential-downgrade. Cascade revoke
		// the user's ENTIRE active session set + refresh family + access tokens.
		// Capture caller session context BEFORE RevokeByUser kills it.
		var oldSess *sessionsdomain.Session
		if strings.TrimSpace(command.PreviousSessionID) != "" {
			sess, getErr := tx.Sessions().GetByID(ctx, command.PreviousSessionID)
			if getErr != nil {
				code := apperrors.FromError(getErr).Code
				if code != apperrors.CodeNotFound && code != apperrors.CodeUnauthorized {
					return apperrors.WrapInternal(getErr, "read caller session before push MFA disable")
				}
			} else if sess != nil {
				oldSess = sess
			}
		}

		now := s.Clock.Now().UTC()
		if _, err := tx.Sessions().RevokeByUser(ctx, user.ID, now); err != nil {
			return err
		}
		if _, err := tx.Tokens().RevokeRefreshByUser(ctx, user.ID, now); err != nil {
			return err
		}
		if _, err := tx.Tokens().RevokeByQuery(ctx, tokendomain.RevokeQuery{UserID: user.ID}, now); err != nil {
			return err
		}

		// Issue fresh session for caller so they stay logged in after the downgrade.
		if oldSess != nil {
			fresh, credential, issErr := rotateSessionIssuance(s, oldSess, now, now.Add(30*24*time.Hour))
			if issErr != nil {
				return issErr
			}
			if cErr := createRotatedSession(ctx, tx, fresh); cErr != nil {
				return cErr
			}
			sessionCredential = credential
			newSessionID = fresh.ID
		}
		return nil
	})
	return newSessionID, sessionCredential, err
}
