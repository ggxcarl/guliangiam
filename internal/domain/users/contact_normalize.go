package users

import "strings"

// NormalizeEmail is the canonical storage form for account email identities.
// Uniqueness is scoped by organization and evaluated case-insensitively;
// trimming and lower-casing every write prevents equivalent spellings from
// creating different login subjects. The local part is deliberately not
// interpreted beyond case folding: no Gmail dot removal or provider-specific
// alias rewriting is performed.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
