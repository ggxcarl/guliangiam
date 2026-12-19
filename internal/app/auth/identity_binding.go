package auth

// socialContactCanAutoLink rejects an explicitly unverified external contact.
// A nil claim preserves the historical behaviour for adapters/protocols that
// cannot supply it; that residual compatibility decision is tracked separately
// and must not be confused with a verified claim.
func socialContactCanAutoLink(verified *bool) bool {
	return verified == nil || *verified
}

// socialProfileContact keeps an explicitly unverified external value out of
// the local contact profile. Otherwise skipping account linking and then
// auto-registering would still create a second account carrying the victim's
// phone/email; shared-contact fail-closed policy could then deny the real
// account's OTP/reset/MFA (a denial-of-service side effect). Unknown claims
// preserve legacy profile data pending the separate default-policy decision.
func socialProfileContact(value string, verified *bool) string {
	if verified != nil && !*verified {
		return ""
	}
	return value
}

// Existing social/LDAP identity updates must target only the matching provider
// row. ReplaceIdentities writes the user's entire identity set and a stale
// aggregate can delete concurrent links; MySQL REPEATABLE READ snapshots may
// also hide a competing commit after taking a user row lock. The database's
// unique(provider_id, subject) constraint guards concurrent new-link inserts.
