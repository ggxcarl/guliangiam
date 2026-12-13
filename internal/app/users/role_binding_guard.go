package users

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
)

// roleBindingLockTx is implemented by the real PostgreSQL/MySQL UoW. It is
// intentionally a UoW capability rather than an optional Repository assertion:
// embedded nil repository interfaces in test doubles can otherwise satisfy a
// type assertion and panic when invoked.
type roleBindingLockTx interface {
	LockUserRoleBindings(ctx context.Context, userID string) error
}

// lockRoleBindingOwner reports whether the transaction supports the real
// binding-mutation guard. When false, callers retain the legacy test/standalone
// behavior; production PG/MySQL always return true.
func lockRoleBindingOwner(ctx context.Context, tx appuow.UnitOfWork, userID string) (bool, error) {
	locker, ok := any(tx).(roleBindingLockTx)
	if !ok {
		return false, nil
	}
	if err := locker.LockUserRoleBindings(ctx, userID); err != nil {
		return true, err
	}
	return true, nil
}
