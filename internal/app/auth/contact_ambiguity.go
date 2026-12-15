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
	// Serialize the COUNT with every production contact create/update. The lock
	// must be held by the caller's transaction through code consumption and any
	// credential/session write; otherwise a concurrent rebind could insert a
	// duplicate immediately after this read. Production PG/MySQL implement the
	// capability. Lightweight/embedded stores that do not implement it retain
	// their previous behavior; production PG/MySQL always take the lock and
	// fail closed if the database lock cannot be acquired. The remaining
	// guarantee for such an embedder is its own transaction/isolation contract.
	if locker, ok := users.(userdomain.ContactMutationLocker); ok {
		if err := locker.LockContactMutations(ctx, organizationID); err != nil {
			return false, err
		}
	}
	if user == nil {
		return false, nil
	}
	switch verificationType {
	case verificationTypeEmail:
		if guard, ok := users.(userdomain.ContactOwnershipGuard); ok {
			matches, err := guard.LoginContactBelongsToUser(ctx, organizationID, user.ID, verificationType, identifier, nil)
			if err != nil {
				return false, err
			}
			if !matches {
				return false, nil
			}
		}
		count, err := users.CountLoginEmailUsers(ctx, organizationID, identifier)
		if err != nil {
			return false, err
		}
		return count == 1, nil
	case verificationTypePhone:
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

		if guard, ok := users.(userdomain.ContactOwnershipGuard); ok {
			matches, err := guard.LoginContactBelongsToUser(ctx, organizationID, user.ID, verificationType, identifier, candidates)
			if err != nil {
				return false, err
			}
			if !matches {
				return false, nil
			}
		}
		count, err := users.CountLoginPhoneUsers(ctx, organizationID, candidates)
		if err != nil {
			return false, err
		}
		return count == 1, nil
	default:
		return false, nil
	}
}
