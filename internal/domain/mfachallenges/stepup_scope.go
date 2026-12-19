package mfachallenges

import "strings"

// Step-up challenge wire constants shared by the auth ceremony
// (internal/app/auth) and sensitive-operation consumers (for example
// internal/app/users). Keeping them in the domain avoids drift between the
// issuer and the execution guard.
const (
	// StepUpMethodType marks login_challenges rows created by the authenticated
	// step-up ceremony instead of a login MFA challenge.
	StepUpMethodType = "step_up"

	// StepUpMetadataSessionID binds an issued challenge to the exact session
	// that completed the re-authentication.
	StepUpMetadataSessionID = "step_up_session_id"

	// StepUpMetadataOperationScope binds an approved challenge to one precise
	// sensitive operation. A challenge redeemed for another scope is rejected.
	StepUpMetadataOperationScope = "step_up_operation_scope"

	// StepUpScopeMfaReplaceMethodsPrefix is the exact-scope namespace for the
	// full MFA method replacement write (PUT .../mfa-methods). The target
	// user id is appended so a proof minted for one account cannot be replayed
	// against another account, including by a cross-tenant administrator.
	StepUpScopeMfaReplaceMethodsPrefix = "mfa.replace_methods:"
)

// MfaReplaceMethodsOperationScope returns the exact one-time operation scope
// that authorizes an MFA method replacement for targetUserID.
func MfaReplaceMethodsOperationScope(targetUserID string) string {
	return StepUpScopeMfaReplaceMethodsPrefix + strings.TrimSpace(targetUserID)
}
