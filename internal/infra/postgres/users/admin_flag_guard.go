package users

import (
	"context"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	queryLockAdminFlagMutations = `
SELECT pg_advisory_xact_lock(hashtextextended('guliangiam.user-admin-flag-mutations:v1:' || $1::text, 0))`

	queryCountActiveAdmins = `
SELECT COUNT(*)
FROM guliangiam.users u
WHERE u.organization_id = guliangiam.resolve_org_id($1)
  AND u.deleted_at IS NULL
  AND COALESCE(u.is_deleted, false) = false
  AND COALESCE(u.is_forbidden, false) = false
  AND (u.status = '' OR lower(u.status) = 'active')
  AND u.is_admin = true`
)

var _ domain.AdminFlagMutationGuard = Repository{}

// LockAdminFlagMutations serializes admin-flag transitions for one tenant.
// The repository supplied inside a UoW callback is transaction-bound, so the
// advisory lock is held until that transaction commits or rolls back.
func (r Repository) LockAdminFlagMutations(ctx context.Context, organizationID string) error {
	organizationID = strings.TrimSpace(organizationID)
	if organizationID == "" {
		return apperrors.NewInvalidArgument("organizationId is required for admin flag mutation lock")
	}
	if _, err := r.db.Exec(ctx, queryLockAdminFlagMutations, organizationID); err != nil {
		return apperrors.WrapInternal(err, "lock user admin flag mutations")
	}
	return nil
}

// CountActiveAdmins counts accounts that can currently use admin privileges.
// Disabled, locked, pending-verification, forbidden and soft-deleted accounts
// are not "last available administrators".
func (r Repository) CountActiveAdmins(ctx context.Context, organizationID string) (int64, error) {
	var count int64
	if err := r.db.QueryRow(ctx, queryCountActiveAdmins, organizationID).Scan(&count); err != nil {
		return 0, apperrors.WrapInternal(err, "count active organization admins")
	}
	return count, nil
}
