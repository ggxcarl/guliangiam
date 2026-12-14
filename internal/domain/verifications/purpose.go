package verifications

import "strings"

// Verification purpose values bind a delivered code to the flow that may
// consume it. They are security labels assigned by trusted server-side flow
// code; a client-supplied purpose is only accepted from the closed public-send
// allowlist and never overrides an authenticated flow's fixed purpose.
const (
	PurposeGeneral             = "general"
	PurposeLogin               = "login"
	PurposeMFA                 = "mfa"
	PurposeMFASetup            = "mfa_setup"
	PurposePasswordReset       = "password_reset"
	PurposeSignup              = "signup"
	PurposeContactBinding      = "contact_binding"
	PurposeContactVerification = "contact_verification"
)

// NormalizePurpose trims and lowercases a stored/requested purpose.
func NormalizePurpose(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// PublicSendPurpose allows the pre-login/self-service send widget to label the
// flow it is serving. The management-only contact_verification and the
// subject-bound mfa_setup purposes are not public: only authenticated setup
// gateways may assign them. Unknown values deliberately fall back to general
// rather than creating a new privileged namespace.
func PublicSendPurpose(value string) string {
	switch NormalizePurpose(value) {
	case PurposeLogin, PurposeMFA, PurposePasswordReset, PurposeSignup, PurposeContactBinding:
		return NormalizePurpose(value)
	default:
		return PurposeGeneral
	}
}

// IssuedPurpose normalizes a purpose selected by trusted server flow code.
// Unlike PublicSendPurpose it includes internal-only ceremonies. Persisted
// values outside the closed set become general and cannot create a privileged
// namespace.
func IssuedPurpose(value string) string {
	switch NormalizePurpose(value) {
	case PurposeLogin, PurposeMFA, PurposeMFASetup, PurposePasswordReset, PurposeSignup,
		PurposeContactBinding, PurposeContactVerification:
		return NormalizePurpose(value)
	default:
		return PurposeGeneral
	}
}

// PurposeMatches enforces flow separation for newly issued codes. Empty-purpose
// rows are legacy codes from before V30: they remain valid only for the generic
// verification endpoint and must not unlock password reset, login/MFA, signup
// or contact binding after upgrade.
func PurposeMatches(stored, required string) bool {
	stored = NormalizePurpose(stored)
	required = NormalizePurpose(required)
	if required == "" {
		required = PurposeGeneral
	}
	if stored == "" {
		return required == PurposeGeneral
	}
	return stored == required
}
