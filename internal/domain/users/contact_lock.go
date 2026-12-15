package users

import "context"

// ContactMutationLocker serializes account-level contact proof checks with
// profile contact writes for one organization. Implementations must acquire a
// transaction-scoped lock; calling it outside a transaction provides no
// mutual exclusion and therefore must not be treated as protection.
//
// It is optional on Repository so lightweight/embedded stores keep their
// existing behavior. Production PostgreSQL and MySQL repositories implement
// it. Callers that require the race guarantee must fail closed when the
// capability is unavailable; ordinary profile writes may still call it best
// effort on legacy test doubles.
type ContactMutationLocker interface {
	LockContactMutations(ctx context.Context, organizationID string) error
}

// ContactOwnershipGuard re-reads the authoritative profile after the contact
// lock is acquired. It closes the stale-user-object TOCTOU where an account was
// rebound after login/reset resolved the user but before the proof was checked.
// Implementations on REPEATABLE READ databases must use a current read, not a
// consistent snapshot established before the lock wait.
type ContactOwnershipGuard interface {
	LoginContactBelongsToUser(ctx context.Context, organizationID, userID, verificationType, identifier string, phoneCandidates []string) (bool, error)
}
