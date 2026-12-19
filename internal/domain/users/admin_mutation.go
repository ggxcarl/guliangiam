package users

import "context"

// AdminFlagMutationGuard serializes changes to the legacy is_admin flag for
// one organization and counts the currently active administrators. It is an
// optional repository capability rather than part of the base Repository so
// lightweight embedders remain source-compatible; every production PG/MySQL
// user repository implements it. Application use cases that change is_admin
// fail closed when the capability is unavailable.
//
// LockAdminFlagMutations must be called inside the same transaction as the
// read/count/update. Implementations use a transaction-scoped advisory lock or
// lock the organization row, so two concurrent demotions cannot both observe
// "another admin remains".
type AdminFlagMutationGuard interface {
	LockAdminFlagMutations(ctx context.Context, organizationID string) error
	CountActiveAdmins(ctx context.Context, organizationID string) (int64, error)
}
