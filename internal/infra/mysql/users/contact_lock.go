package users

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

var (
	_ domain.ContactMutationLocker = Repository{}
	_ domain.ContactOwnershipGuard = Repository{}
)

const queryLoginEmailBelongsToUser = `
SELECT p.user_id FROM users u
JOIN user_profiles p ON p.user_id = u.id AND p.deleted_at IS NULL
WHERE u.id = ? AND u.organization_id = ? AND u.deleted_at IS NULL
  AND LOWER(p.email) = LOWER(?)
LIMIT 1 FOR UPDATE`

const queryLoginPhoneBelongsToUserPrefix = `
SELECT p.user_id FROM users u
JOIN user_profiles p ON p.user_id = u.id AND p.deleted_at IS NULL
WHERE u.id = ? AND u.organization_id = ? AND u.deleted_at IS NULL
  AND p.phone IN (`

func (r Repository) LoginContactBelongsToUser(ctx context.Context, organizationID, userID, verificationType, identifier string, phoneCandidates []string) (bool, error) {
	if verificationType == "email" {
		var matchedUserID string
		err := r.db.QueryRowContext(ctx, queryLoginEmailBelongsToUser, userID, organizationID, strings.TrimSpace(identifier)).Scan(&matchedUserID)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, apperrors.WrapInternal(err, "check current user email binding")
		}
		return matchedUserID == userID, nil
	}
	phones := normalizePhoneCandidates(phoneCandidates)
	if len(phones) == 0 {
		return false, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(phones)), ",")
	query := queryLoginPhoneBelongsToUserPrefix + placeholders + `) LIMIT 1 FOR UPDATE`
	args := []any{userID, organizationID}
	for _, phone := range phones {
		args = append(args, phone)
	}
	var matchedUserID string
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&matchedUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, apperrors.WrapInternal(err, "check current user phone binding")
	}
	return matchedUserID == userID, nil
}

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
