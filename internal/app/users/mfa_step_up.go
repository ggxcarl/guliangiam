package users

import (
	"context"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// ReplaceUserMfaMethodsStepUp carries the one-time re-authentication proof for
// an MFA replacement write. All identifiers describe the ACTOR session (the
// administrator for the admin route, the account owner for the self-service
// route); the target account is the separate userID argument because a
// platform administrator may act across organizations.
type ReplaceUserMfaMethodsStepUp struct {
	ActorOrganizationID string
	ActorUserID         string
	SessionID           string
	ChallengeID         string
}

// verifyMfaReplaceStepUp validates and atomically consumes an approved
// step-up challenge inside the MFA replacement transaction.
//
// Security properties:
//   - the challenge must be an approved step_up challenge bound to the actor
//     org/user/session and to the exact mfa.replace_methods:<targetUserID>
//     scope, so a proof for another account/session/operation cannot be reused;
//   - expiry is enforced even after approval (the 5-minute TTL bounds redemption);
//   - Consume is a conditional DELETE (id + revision + approved state), so a
//     replay or two concurrent replacements can consume the proof at most once;
//   - consumption commits together with the factor replacement: if the user
//     write or access revocation fails, the transaction rolls back and the
//     challenge stays usable.
func verifyMfaReplaceStepUp(
	ctx context.Context,
	tx appuow.UnitOfWork,
	targetOrganizationID string,
	targetUserID string,
	proof ReplaceUserMfaMethodsStepUp,
	now time.Time,
) error {
	operationScope := mfachallengedomain.MfaReplaceMethodsOperationScope(targetUserID)
	challengeID := strings.TrimSpace(proof.ChallengeID)
	if challengeID == "" {
		return apperrors.NewWithMeta(
			apperrors.CodeUnauthorized,
			"step-up re-authentication is required before removing or disabling an MFA method",
			map[string]any{
				"reason":         "step_up_required",
				"operationScope": operationScope,
			},
		)
	}

	challenge, err := tx.MfaChallenges().GetByID(ctx, challengeID)
	if err != nil || challenge == nil {
		return mfaStepUpInvalidChallengeError()
	}

	if challenge.OrganizationID != strings.TrimSpace(proof.ActorOrganizationID) ||
		challenge.UserID != strings.TrimSpace(proof.ActorUserID) ||
		challenge.State != mfachallengedomain.StateApproved ||
		challenge.MethodType != mfachallengedomain.StepUpMethodType ||
		challenge.ExpiresAt.Before(now) ||
		mfaStepUpMetadataString(challenge.Metadata, mfachallengedomain.StepUpMetadataSessionID) != strings.TrimSpace(proof.SessionID) ||
		mfaStepUpMetadataString(challenge.Metadata, mfachallengedomain.StepUpMetadataOperationScope) != operationScope {
		return mfaStepUpInvalidChallengeError()
	}

	if err := tx.MfaChallenges().Consume(ctx, challenge); err != nil {
		return err
	}
	return nil
}

func mfaStepUpInvalidChallengeError() error {
	return apperrors.NewWithMeta(
		apperrors.CodeUnauthorized,
		"step-up challenge is invalid, expired, or already used",
		map[string]any{"reason": "step_up_invalid"},
	)
}

func mfaStepUpMetadataString(metadata map[string]any, key string) string {
	if metadata == nil {
		return ""
	}
	value, ok := metadata[key].(string)
	if !ok {
		return ""
	}
	return value
}

// mfaRequiresStepUp reports whether the full replacement weakens the target
// account's second-factor posture: removing a factor (including legacy
// material handled by removedMfaMethodTypes) or turning an existing
// enabled+verified factor off. Re-enabling an already verified factor,
// enrolling a new unverified row, or editing a display name is not destructive
// and must not force a ceremony that a user with no factor yet could not pass.
func mfaRequiresStepUp(existing *userdomain.User, after []userdomain.UserMfaMethod, removedTypes []string) bool {
	if len(removedTypes) > 0 {
		return true
	}

	byID := make(map[string]userdomain.UserMfaMethod, len(after))
	byType := make(map[string]userdomain.UserMfaMethod, len(after))
	for _, method := range after {
		byID[method.ID] = method
		canonical := normalizeExistingUserMfaMethodType(method.MethodType)
		if _, ok := byType[canonical]; !ok {
			byType[canonical] = method
		}
	}

	for _, current := range existing.MfaMethods {
		if !current.Enabled || !current.Verified {
			continue
		}
		next, found := byID[current.ID]
		if !found {
			next, found = byType[normalizeExistingUserMfaMethodType(current.MethodType)]
		}
		// Absence is already covered by removedTypes; the explicit !Enabled
		// transition is the disable-without-delete case.
		if found && !next.Enabled {
			return true
		}
	}
	return false
}
