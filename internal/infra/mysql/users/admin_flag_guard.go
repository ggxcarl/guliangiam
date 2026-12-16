package users

import (
	"context"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	queryLockAdminFlagMutations = `SELECT id FROM organizations WHERE id = ? AND deleted_at IS NULL FOR UPDATE`

	// Select rows FOR UPDATE instead of SELECT COUNT(*) ... FOR UPDATE: the
	// latter does not reliably turn the aggregate into a current read under
	// REPEATABLE READ. Callers already hold the organization lock, so this
	// snapshot is stable; FOR UPDATE additionally observes a competing admin
	// transition committed while this transaction waited for that lock.
	queryCountActiveAdmins = `
SELECT u.id
FROM ` + "`users`" + ` u
WHERE u.organization_id = ?
  AND u.deleted_at IS NULL
  AND COALESCE(u.is_deleted, false) = false
  AND COALESCE(u.is_forbidden, false) = false
  AND (u.status = '' OR LOWER(u.status) = 'active')
  AND u.is_admin = true
FOR UPDATE`
)

var _ domain.AdminFlagMutationGuard = Repository{}

// LockAdminFlagMutations locks the organization row in the current InnoDB
// transaction. It intentionally uses a distinct lock from contact mutations:
// admin-flag changes and contact verification do not need to serialize each
// other, while all admin-flag transitions share one per-organization anchor.
func (r Repository) LockAdminFlagMutations(ctx context.Context, organizationID string) error {
	organizationID = strings.TrimSpace(organizationID)
	if organizationID == "" {
		return apperrors.NewInvalidArgument("organizationId is required for admin flag mutation lock")
	}
	var id string
	if err := r.db.QueryRowContext(ctx, queryLockAdminFlagMutations, organizationID).Scan(&id); err != nil {
		return apperrors.WrapInternal(err, "lock organization for admin flag mutations")
	}
	return nil
}

func (r Repository) CountActiveAdmins(ctx context.Context, organizationID string) (int64, error) {
	rows, err := r.db.QueryContext(ctx, queryCountActiveAdmins, organizationID)
	if err != nil {
		return 0, apperrors.WrapInternal(err, "count active organization admins")
	}
	defer rows.Close()
	var count int64
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, apperrors.WrapInternal(err, "scan active organization admin")
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, apperrors.WrapInternal(err, "iterate active organization admins")
	}
	return count, nil
}
