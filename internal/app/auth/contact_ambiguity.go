package auth

import (
	"context"
	"strings"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/phonefmt"
)

// loginContactIsUnique implements the approved fail-closed policy for shared
// contacts: account-level OTP login, password reset and email/SMS MFA may use a
// contact only when it resolves to exactly one active account in the tenant.
//
// The phone profile and the identifier typed by the caller are both checked so
// local and E.164 spellings cannot hide duplicates. A database error is
// returned to the caller; callers must not turn it into a successful proof.
func loginContactIsUnique(ctx context.Context, users userdomain.Repository, organizationID, verificationType, identifier string, user *userdomain.User) (bool, error) {
	identifier = strings.TrimSpace(identifier)
	switch verificationType {
	case verificationTypeEmail:
		count, err := users.CountLoginEmailUsers(ctx, organizationID, identifier)
		if err != nil {
			return false, err
		}
		return count == 1, nil
	case verificationTypePhone:
		if user == nil {
			return false, nil
		}
		candidates := make([]string, 0, 3)
		add := func(value string) {
			value = strings.TrimSpace(value)
			if value == "" {
				return
			}
			for _, existing := range candidates {
				if existing == value {
					return
				}
			}
			candidates = append(candidates, value)
		}
		add(identifier)
		add(user.Profile.Phone)
		if normalized, err := phonefmt.ToE164(identifier, user.Profile.CountryCode); err == nil {
			add(normalized)
		}
		if normalized, err := phonefmt.ToE164(user.Profile.Phone, user.Profile.CountryCode); err == nil {
			add(normalized)
		}

		foundUnique := false
		for _, value := range candidates {
			count, err := users.CountLoginPhoneUsers(ctx, organizationID, value)
			if err != nil {
				return false, err
			}
			if count > 1 {
				return false, nil
			}
			if count == 1 {
				foundUnique = true
			}
		}
		return foundUnique, nil
	default:
		return false, nil
	}
}
