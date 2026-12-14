package users

import (
	"context"
	"database/sql"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

var _ domain.ContactMutationLocker = Repository{}

// queryLockContactMutations locks the organization row in the current InnoDB
// transaction. Every create/profile write and account-level contact check uses
// the same row, closing the concurrent-bind vs count race without a schema
// migration or a connection-scoped GET_LOCK. A missing organization affects
// zero rows; the explicit read-back below turns that into an error rather than
// silently proceeding without serialization.
const queryLockContactMutations = `SELECT id FROM organizations WHERE id = ? AND deleted_at IS NULL FOR UPDATE`

func (r Repository) LockContactMutations(ctx context.Context, organizationID string) error {
	organizationID = strings.TrimSpace(organizationID)
	if organizationID == "" {
		return apperrors.NewInvalidArgument("organizationId is required for contact mutation lock")
	}
	return r.lockContactMutationsTx(ctx, r.db, organizationID)
}

func (r Repository) lockContactMutationsTx(ctx context.Context, db mysqlshared.DBTX, organizationID string) error {
	organizationID = strings.TrimSpace(organizationID)
	if organizationID == "" {
		return apperrors.NewInvalidArgument("organizationId is required for contact mutation lock")
	}
	var id string
	if err := db.QueryRowContext(ctx, queryLockContactMutations, organizationID).Scan(&id); err != nil {
		return apperrors.WrapInternal(err, "lock organization for user contact mutations")
	}
	return nil
}

func (r Repository) lockContactMutationForUserTx(ctx context.Context, tx mysqlshared.DBTX, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return nil
	}
	if _, ok := tx.(*sql.Tx); !ok {
		return nil
	}
	var organizationID string
	if err := tx.QueryRowContext(ctx, `SELECT organization_id FROM users WHERE id = ?`, userID).Scan(&organizationID); err != nil {
		return apperrors.WrapInternal(err, "resolve user organization for contact mutation lock")
	}
	return r.lockContactMutationsTx(ctx, tx, organizationID)
}
