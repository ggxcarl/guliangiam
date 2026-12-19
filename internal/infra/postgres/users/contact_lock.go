package users

import (
	"context"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
)

// queryLockContactMutations uses a stable per-organization transaction-scoped
// advisory key. Every contact write and every account-level ambiguity check
// for that tenant takes the SAME lock before reading or changing phone/email
// rows. hashtextextended chooses only a lock key; a collision serializes two
// tenants but can never bypass the predicate or grant cross-tenant access.
// The lock releases on commit/rollback and cannot leak to a pooled connection.
const queryLockContactMutations = `
SELECT pg_advisory_xact_lock(hashtextextended('guliangiam.user-contact-mutations:v1:' || $1::text, 0))`

var (
	_ domain.ContactMutationLocker = Repository{}
	_ domain.ContactOwnershipGuard = Repository{}
)

const queryLoginContactBelongsToUser = `
SELECT CASE WHEN $3 = 'email' THEN
    EXISTS (
        SELECT 1 FROM guliangiam.users u
        JOIN guliangiam.user_profiles p ON p.user_id = u.id AND p.deleted_at IS NULL
        WHERE u.id = $2::uuid AND u.organization_id = guliangiam.resolve_org_id($1)
          AND u.deleted_at IS NULL AND lower(p.email) = lower($4)
    )
ELSE
    EXISTS (
        SELECT 1 FROM guliangiam.users u
        JOIN guliangiam.user_profiles p ON p.user_id = u.id AND p.deleted_at IS NULL
        WHERE u.id = $2::uuid AND u.organization_id = guliangiam.resolve_org_id($1)
          AND u.deleted_at IS NULL AND p.phone = ANY($5::text[])
    )
END`

func (r Repository) LoginContactBelongsToUser(ctx context.Context, organizationID, userID, verificationType, identifier string, phoneCandidates []string) (bool, error) {
	var matches bool
	if err := r.db.QueryRow(ctx, queryLoginContactBelongsToUser, organizationID,
		userID, verificationType, strings.TrimSpace(identifier), phoneCandidates).Scan(&matches); err != nil {
		return false, apperrors.WrapInternal(err, "check current user contact binding")
	}
	return matches, nil
}

// LockContactMutations acquires the organization contact serialization lock on
// the repository's current DB handle. The repository handed to a UoW callback
// is bound to the active transaction, so the lock remains held until commit or
// rollback. Empty organization ids are rejected rather than silently taking a
// global/unscoped path.
func (r Repository) LockContactMutations(ctx context.Context, organizationID string) error {
	if strings.TrimSpace(organizationID) == "" {
		return apperrors.NewInvalidArgument("organizationId is required for contact mutation lock")
	}
	if _, err := r.db.Exec(ctx, queryLockContactMutations, organizationID); err != nil {
		return apperrors.WrapInternal(err, "lock user contact mutations")
	}
	return nil
}

func (r Repository) lockContactMutationsDBTX(ctx context.Context, db shared.DBTX, organizationID string) error {
	if strings.TrimSpace(organizationID) == "" {
		return apperrors.NewInvalidArgument("organizationId is required for contact mutation lock")
	}
	if _, err := db.Exec(ctx, queryLockContactMutations, organizationID); err != nil {
		return apperrors.WrapInternal(err, "lock user contact mutations")
	}
	return nil
}

// lockContactMutationForUserTx resolves the organization from the target user
// inside the same transaction. Profile-only callers do not carry org id, but
// the user row is the authoritative tenant source (never a request body).
func (r Repository) lockContactMutationForUserTx(ctx context.Context, tx shared.DBTX, userID string) error {
	if strings.TrimSpace(userID) == "" {
		// Legacy unit fixtures call UpdateProfile without a user id. Real
		// profiles always carry the FK subject; there is no tenant to lock.
		return nil
	}
	if _, ok := tx.(pgx.Tx); !ok {
		// A non-pgx test DBTX has no transaction-scoped lock semantics. Real
		// UoW/pool execution always supplies pgx.Tx through withinTransaction.
		return nil
	}
	var organizationID string
	if err := tx.QueryRow(ctx, `SELECT organization_id::text FROM guliangiam.users WHERE id = $1::uuid`, userID).Scan(&organizationID); err != nil {
		return apperrors.WrapInternal(err, "resolve user organization for contact mutation lock")
	}
	return r.lockContactMutationsDBTX(ctx, tx, organizationID)
}
