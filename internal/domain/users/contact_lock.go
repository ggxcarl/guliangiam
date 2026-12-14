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
