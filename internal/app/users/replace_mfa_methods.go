package users

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	remembermedomain "github.com/guliangiam/guliangiam/internal/domain/rememberme"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	trusteddevicesdomain "github.com/guliangiam/guliangiam/internal/domain/trusteddevices"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type ReplaceUserMfaMethodCommand struct {
	ID          string
	MethodType  string
	Enabled     bool
	Verified    bool
	DisplayName string
}

// ReplaceUserMfaMethods replaces the complete factor set for a user.
//
// revision is the users.revision returned by the read API and is mandatory:
// two admin tabs (or two admins) editing concurrently can no longer overwrite
// each other silently because a missing value is rejected with 428 and a
// stale value with 412.
//
// verified is never taken from the caller. It is derived from the stored
// method (false for a factor that did not exist) because only a server-side
// proof-of-possession may set it. Callers that assert verified=true are
// rejected with 422 instead of being silently ignored, so a client cannot
// believe an unverified factor was accepted.
func (s *Service) ReplaceUserMfaMethods(ctx context.Context, organizationID, userID string, revision int64, commands []ReplaceUserMfaMethodCommand, previousSessionIDs ...string) error {
	previousSessionID := ""
	if len(previousSessionIDs) > 0 {
		previousSessionID = previousSessionIDs[0]
	}
	// The legacy entry carries no step-up proof, so destructive replacements
	// fail closed inside the transaction. HTTP handlers must call
	// ReplaceUserMfaMethodsWithStepUp with the actor's one-time proof.
	return s.replaceUserMfaMethods(ctx, organizationID, userID, revision, commands, ReplaceUserMfaMethodsStepUp{}, previousSessionID)
}

// ReplaceUserMfaMethodsWithStepUp is the production entry for the admin and
// self-service HTTP handlers. proof is consumed atomically only when the
// replacement removes or disables an existing verified factor.
func (s *Service) ReplaceUserMfaMethodsWithStepUp(
	ctx context.Context,
	organizationID, userID string,
	revision int64,
	commands []ReplaceUserMfaMethodCommand,
	proof ReplaceUserMfaMethodsStepUp,
	previousSessionID string,
) error {
	return s.replaceUserMfaMethods(ctx, organizationID, userID, revision, commands, proof, previousSessionID)
}

func (s *Service) replaceUserMfaMethods(
	ctx context.Context,
	organizationID, userID string,
	revision int64,
	commands []ReplaceUserMfaMethodCommand,
	proof ReplaceUserMfaMethodsStepUp,
	previousSessionID string,
) error {
	if err := requireOrganizationID(organizationID); err != nil {
		return err
	}
	if revision <= 0 {
		err := apperrors.NewPreconditionRequired("revision is required for mfa method replacement")
		// Keep the existing field detail for clients that already locate the
		// missing precondition in error.details.field.
		err.Meta = map[string]any{"field": "revision"}
		return err
	}
	if err := validateReplaceUserMfaMethodsCommands(commands); err != nil {
		return err
	}

	return runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// MFA secrets are tenant data too: resolve ownership before replacing
		// methods so a foreign user id cannot rotate or clear its factors.
		user, err := tx.Users().GetByIDForOrganization(ctx, userID, organizationID)
		if err != nil {
			return err
		}
		if user.Revision != revision {
			return apperrors.NewWithMeta(
				apperrors.CodePreconditionFailed,
				"user record changed (possibly from MFA or other profile edits); refresh and retry",
				map[string]any{
					"field":    "revision",
					"revision": user.Revision,
					"expected": revision,
					"provided": revision,
				},
			)
		}
		disabledMethods, organization, err := s.resolveMfaPolicyWith(ctx, tx.Organizations(), effectiveUserOrganizationID(user.OrganizationID, organizationID))
		if err != nil {
			return err
		}

		existingByID := make(map[string]userdomain.UserMfaMethod, len(user.MfaMethods))
		existingByType := make(map[string]userdomain.UserMfaMethod, len(user.MfaMethods))
		for _, method := range user.MfaMethods {
			existingByID[method.ID] = method
			key := normalizeExistingUserMfaMethodType(method.MethodType)
			if _, ok := existingByType[key]; !ok {
				existingByType[key] = method
			}
		}

		methods := make([]userdomain.UserMfaMethod, 0, len(commands))
		for index, command := range commands {
			if command.Verified {
				return apperrors.NewWithMeta(
					apperrors.CodeUnprocessableEntity,
					"verified is determined by the server and cannot be set by the client",
					map[string]any{"field": fmt.Sprintf("items[%d].verified", index)},
				)
			}

			canonicalType := normalizeExistingUserMfaMethodType(command.MethodType)
			existing, found := existingByID[command.ID]
			if found && normalizeExistingUserMfaMethodType(existing.MethodType) != canonicalType {
				return apperrors.NewWithMeta(
					apperrors.CodeUnprocessableEntity,
					"mfa method id does not belong to the supplied methodType",
					map[string]any{
						"field":    fmt.Sprintf("items[%d].methodType", index),
						"reason":   "mfa_method_type_mismatch",
						"methodId": command.ID,
					},
				)
			}
			if !found {
				existing, found = existingByType[canonicalType]
			}

			_, disabled := disabledMethods[canonicalType]
			wasEnabled := found && existing.Enabled
			if command.Enabled && disabled && !wasEnabled {
				// A disabled organization method cannot be newly enabled or
				// re-enabled. Leaving an already-enabled row untouched remains
				// allowed so admins can disable/remove it and edit other factors.
				return mfaPolicyDisabledError(command.MethodType)
			}

			// A factor can only be enabled after a server-side proof of
			// possession marked it verified. This also keeps legacy
			// enabled-but-unverified rows closable (Enabled=false bypasses the gate).
			if command.Enabled && (!found || !existing.Verified) {
				return apperrors.NewWithMeta(
					apperrors.CodeUnprocessableEntity,
					"mfa method must be verified before it can be enabled",
					map[string]any{"field": fmt.Sprintf("items[%d].enabled", index)},
				)
			}

			methodID := ""
			if found {
				methodID = existing.ID
			}
			if methodID == "" {
				generatedID, err := s.UUID.NewString()
				if err != nil {
					return err
				}
				methodID = generatedID
			}

			method := userdomain.UserMfaMethod{
				ID:          methodID,
				UserID:      userID,
				MethodType:  command.MethodType,
				Enabled:     command.Enabled,
				Verified:    found && existing.Verified,
				DisplayName: command.DisplayName,
			}
			// Keeping the last used window preserves TOTP replay protection
			// across an unrelated toggle of the factor list.
			if found {
				method.LastUsedAt = existing.LastUsedAt
			}
			methods = append(methods, method)
		}

		removedTypes := removedMfaMethodTypes(user, methods)
		// SEC-INFO-004 / OPEN-API-108: weakening the second-factor set (removal
		// or disable of an existing verified factor) requires a fresh one-time
		// step-up proof. Verify and atomically consume it before any mutation so
		// a stolen session cannot silently delete MFA, and a replay/concurrent
		// request cannot redeem the same proof twice.
		if mfaRequiresStepUp(user, methods, removedTypes) || strings.TrimSpace(proof.ChallengeID) != "" {
			if err := verifyMfaReplaceStepUp(ctx, tx, organizationID, userID, proof, s.Clock.Now().UTC()); err != nil {
				return err
			}
		}
		user.MfaMethods = methods
		if len(removedTypes) > 0 {
			// A remembered MFA window must not outlive a removed factor. The next
			// password login has to prove one of the remaining factors again.
			user.MfaRememberDeadline = nil
		}
		clearRemovedMfaBindings(user, methods)
		preferredStillEnabled := false
		for _, method := range methods {
			if normalizeExistingUserMfaMethodType(method.MethodType) == normalizeExistingUserMfaMethodType(user.PreferredMfaType) && method.Enabled {
				preferredStillEnabled = true
				break
			}
		}
		if !preferredStillEnabled {
			user.PreferredMfaType = ""
		}
		// Server-owned mirror: disabling or removing a factor clears its
		// collections entries, enabling a verified factor re-derives them.
		if err := deriveUserMfaCollectionsWithOrganization(ctx, tx, user, organization); err != nil {
			return err
		}

		user.UpdatedAt = s.Clock.Now()
		user.Revision++

		if err := tx.Users().UpdateForOrganization(ctx, user, organizationID); err != nil {
			return err
		}

		if err := tx.Users().ReplaceMfaMethods(ctx, userID, methods); err != nil {
			return err
		}

		// AC-USER-003: deleting a factor is an access-revocation event, not a
		// cosmetic list edit. Existing sessions that completed MFA remain alive
		// otherwise, and refresh/access tokens outlive the removed factor. Do it
		// in the same transaction and propagate failures so a partial factor
		// deletion cannot commit without revocation. The trusted current session
		// is excluded for self-service callers; admins targeting another user
		// naturally revoke every target session.
		if len(removedTypes) > 0 {
			targetOrganizationID := effectiveUserOrganizationID(user.OrganizationID, organizationID)
			if err := revokeMfaDerivedAccess(ctx, tx, user.ID, targetOrganizationID, previousSessionID, s.Clock.Now().UTC()); err != nil {
				return err
			}
		}

		if err := s.embedAuditEvent(
			tx,
			ctx,
			user.OrganizationID,
			"",
			"user.mfa.replaced",
			"User",
			user.ID,
			"user",
			"user.mfa.replaced",
			map[string]any{
				"removedMethodTypes":  removedTypes,
				"stepUpChallengeId":   strings.TrimSpace(proof.ChallengeID),
				"stepUpOperationScope": mfachallengedomain.MfaReplaceMethodsOperationScope(userID),
			},
		); err != nil {
			return err
		}
		return nil
	})
}

// mfaAccessRevocationTx narrows the optional MFA-substitute repositories. The
// core UnitOfWork deliberately does not expose remember-me, and the MySQL
// composition currently has no remember-me implementation. Trusted devices
// exist in both dialect UoWs; nil in a lightweight fake means that capability
// is not wired and must not be fabricated.
type mfaTrustedDeviceRevoker interface {
	TrustedDevices() trusteddevicesdomain.Repository
}

type mfaRememberMeRevoker interface {
	RememberMe() remembermedomain.Repository
}

func revokeMfaDerivedAccess(ctx context.Context, tx appuow.UnitOfWork, userID, organizationID, previousSessionID string, now time.Time) error {
	if _, err := tx.Sessions().RevokeByUserExcept(ctx, userID, previousSessionID, now); err != nil {
		return apperrors.WrapInternal(err, "revoke sessions after MFA factor removal")
	}
	if _, err := tx.Tokens().RevokeRefreshByUser(ctx, userID, now); err != nil {
		return apperrors.WrapInternal(err, "revoke refresh tokens after MFA factor removal")
	}
	if _, err := tx.Tokens().RevokeByQuery(ctx, tokendomain.RevokeQuery{UserID: userID}, now); err != nil {
		return apperrors.WrapInternal(err, "revoke access tokens after MFA factor removal")
	}
	if provider, ok := tx.(mfaTrustedDeviceRevoker); ok {
		if repo := provider.TrustedDevices(); repo != nil {
			if _, err := repo.RevokeByUser(ctx, organizationID, userID, now); err != nil {
				return apperrors.WrapInternal(err, "revoke trusted devices after MFA factor removal")
			}
		}
	}
	if provider, ok := tx.(mfaRememberMeRevoker); ok {
		if repo := provider.RememberMe(); repo != nil {
			if _, err := repo.RevokeAllForUser(ctx, organizationID, userID, now, "user"); err != nil {
				return apperrors.WrapInternal(err, "revoke remember-me families after MFA factor removal")
			}
		}
	}
	return nil
}

// removedMfaMethodTypes returns the canonical factor types present before the
// full replacement and absent afterwards. Changing enabled/displayName or
// replacing an app alias with totp is not a deletion and must not force logout.
func removedMfaMethodTypes(user *userdomain.User, after []userdomain.UserMfaMethod) []string {
	remaining := make(map[string]struct{}, len(after))
	for _, method := range after {
		remaining[normalizeExistingUserMfaMethodType(method.MethodType)] = struct{}{}
	}
	removedSet := make(map[string]struct{})
	for _, method := range user.MfaMethods {
		canonical := normalizeExistingUserMfaMethodType(method.MethodType)
		if _, ok := remaining[canonical]; !ok {
			removedSet[canonical] = struct{}{}
		}
	}
	// Legacy rows may carry factor material on users/user_mfa_config without a
	// corresponding user_mfa_methods row. Clearing that material is still a
	// factor deletion and must not bypass revocation.
	legacyMaterial := map[string]bool{
		mfaMethodTOTP:   user.TotpSecret != "",
		mfaMethodRadius: user.MfaRadiusProvider != "" || user.MfaRadiusUsername != "",
		mfaMethodPush:   user.MfaPushEnabled || user.MfaPushProvider != "" || user.MfaPushReceiver != "",
	}
	for methodType, present := range legacyMaterial {
		if present {
			if _, ok := remaining[methodType]; !ok {
				removedSet[methodType] = struct{}{}
			}
		}
	}
	removed := make([]string, 0, len(removedSet))
	for methodType := range removedSet {
		removed = append(removed, methodType)
	}
	sort.Strings(removed)
	return removed
}

// clearRemovedMfaBindings drops the binding material of every factor type the
// replacement list no longer contains. A deleted factor must not leave a usable
// TOTP secret or provider binding on the user row, mirroring AdminRebindTOTP.
func clearRemovedMfaBindings(user *userdomain.User, methods []userdomain.UserMfaMethod) {
	present := make(map[string]struct{}, len(methods))
	for _, method := range methods {
		present[normalizeExistingUserMfaMethodType(method.MethodType)] = struct{}{}
	}
	if _, ok := present[mfaMethodTOTP]; !ok {
		user.TotpSecret = ""
	}
	if _, ok := present[mfaMethodRadius]; !ok {
		user.MfaRadiusProvider = ""
		user.MfaRadiusUsername = ""
	}
	if _, ok := present[mfaMethodPush]; !ok {
		user.MfaPushEnabled = false
		user.MfaPushProvider = ""
		user.MfaPushReceiver = ""
	}
}
