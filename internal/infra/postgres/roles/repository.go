package roles

import (
	"context"
	"errors"

	domain "github.com/guliangiam/guliangiam/internal/domain/roles"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/pgerror"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
)

type Repository struct {
	db shared.DBTX
}

func NewRepository(db shared.DBTX) Repository {
	return Repository{db: db}
}

func (r Repository) GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domain.Role, error) {
	var row roleRow
	err := r.db.QueryRow(ctx, queryGetRoleByIDForOrganization, id, organizationID).Scan(&row.ID, &row.OrganizationID, &row.Name, &row.DisplayName, &row.Description, &row.Users, &row.GroupIDs, &row.RoleIDs, &row.Domains, &row.IsEnabled, &row.CreatedAt, &row.UpdatedAt, &row.Revision)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.NewNotFound("role not found")
		}
		return nil, err
	}

	role, err := toRole(row)
	if err != nil {
		return nil, apperrors.NewInternal("decode role")
	}
	return role, nil
}

func (r Repository) List(ctx context.Context, query domain.ListQuery) ([]*domain.Role, int64, error) {
	offset := shared.PageOffset(query.Page, query.PageSize)
	rows, err := r.db.Query(ctx, queryListRoles, query.OrganizationID, query.Keyword, query.IsEnabled, shared.ClampPageSize(query.PageSize), offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]*domain.Role, 0)
	for rows.Next() {
		var row roleRow
		if err := rows.Scan(&row.ID, &row.OrganizationID, &row.Name, &row.DisplayName, &row.Description, &row.Users, &row.GroupIDs, &row.RoleIDs, &row.Domains, &row.IsEnabled, &row.CreatedAt, &row.UpdatedAt, &row.Revision); err != nil {
			return nil, 0, err
		}
		role, err := toRole(row)
		if err != nil {
			return nil, 0, apperrors.NewInternal("decode role")
		}
		items = append(items, role)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, 0, rowsErr
	}

	var total int64
	if err := r.db.QueryRow(ctx, queryCountRoles, query.OrganizationID, query.Keyword, query.IsEnabled).Scan(&total); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// ListAllForOrganization returns every role in the trusted tenant, including
// disabled roles, so inheritance validation can distinguish a missing parent
// from a disabled one and expansion can stop at disabled nodes.
func (r Repository) ListAllForOrganization(ctx context.Context, organizationID string) ([]*domain.Role, error) {
	rows, err := r.db.Query(ctx, queryListAllRolesForOrganization, organizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]*domain.Role, 0)
	for rows.Next() {
		var row roleRow
		if err := rows.Scan(&row.ID, &row.OrganizationID, &row.Name, &row.DisplayName, &row.Description, &row.Users, &row.GroupIDs, &row.RoleIDs, &row.Domains, &row.IsEnabled, &row.CreatedAt, &row.UpdatedAt, &row.Revision); err != nil {
			return nil, err
		}
		role, err := toRole(row)
		if err != nil {
			return nil, apperrors.NewInternal("decode role")
		}
		items = append(items, role)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// LockRoleGraphForOrganization holds a shared organization lock until commit.
// Role create/update/delete uses the same organization row FOR UPDATE.
func (r Repository) LockRoleGraphForOrganization(ctx context.Context, organizationID string) error {
	var id string
	if err := r.db.QueryRow(ctx, queryLockRoleGraphForOrganization, organizationID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.NewNotFound("organization not found")
		}
		return err
	}
	return nil
}

func (r Repository) Create(ctx context.Context, role *domain.Role) error {
	users, err := shared.MarshalJSON(role.Users)
	if err != nil {
		return err
	}
	groupIDs, err := shared.MarshalJSON(role.GroupIDs)
	if err != nil {
		return err
	}
	roleIDs, err := shared.MarshalJSON(role.RoleIDs)
	if err != nil {
		return err
	}
	domains, err := shared.MarshalJSON(role.Domains)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, queryInsertRole, role.ID, role.OrganizationID, role.Name, role.DisplayName, role.Description, users, groupIDs, roleIDs, domains, role.IsEnabled, role.CreatedAt, role.UpdatedAt, role.Revision)
	return pgerror.Map(err, "uq_roles_org_name", "fk_roles_organization_id_organizations")
}

func (r Repository) Update(ctx context.Context, role *domain.Role) error {
	users, err := shared.MarshalJSON(role.Users)
	if err != nil {
		return err
	}
	groupIDs, err := shared.MarshalJSON(role.GroupIDs)
	if err != nil {
		return err
	}
	roleIDs, err := shared.MarshalJSON(role.RoleIDs)
	if err != nil {
		return err
	}
	domains, err := shared.MarshalJSON(role.Domains)
	if err != nil {
		return err
	}

	expectedRevision := role.Revision - 1
	var newRevision int64
	err = r.db.QueryRow(ctx, queryUpdateRole, role.DisplayName, role.Description, users, groupIDs, roleIDs, domains, role.IsEnabled, role.UpdatedAt, expectedRevision, role.ID, role.OrganizationID).Scan(&newRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		// The same tenant predicate keeps a foreign/missing role at 404. A
		// same-tenant stale revision is 412 with the current revision. A nil
		// classification means the row still has the expected revision (for
		// example a no-op update); read it back instead of scanning RETURNING.
		if classifyErr := shared.ClassifyRevisionZeroRows(
			ctx, r.db, querySelectRoleRevision, "role", "role not found",
			expectedRevision, role.ID, role.OrganizationID,
		); classifyErr != nil {
			return classifyErr
		}
		err = r.db.QueryRow(ctx, querySelectRoleRevision, role.ID, role.OrganizationID).Scan(&newRevision)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.NewNotFound("role not found")
		}
	}
	if err != nil {
		return err
	}
	role.Revision = newRevision
	return nil
}

// LockOrganizationForRoleMutations serializes role creation/deletion with the
// deleted-role outbox name check. The lock is transaction-scoped.
func (r Repository) LockOrganizationForRoleMutations(ctx context.Context, organizationID string) error {
	var id string
	if err := r.db.QueryRow(ctx, queryLockOrganizationForRoleMutations, organizationID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.NewNotFound("organization not found")
		}
		return err
	}
	return nil
}

// DeleteStaleRoleNameGroupings removes historical user→role-name g rows in
// the same transaction that creates a previously unused role name. Calling it
// only after ExistsByNameForOrganization=false prevents deleting a live
// same-name role's bindings.
func (r Repository) DeleteStaleRoleNameGroupings(ctx context.Context, organizationID, roleName string) error {
	_, err := r.db.Exec(ctx, queryDeleteStaleRoleNameGroupings, organizationID, roleName)
	return err
}

// ExistsByNameForOrganization reports whether a role name has been reused.
// It is intentionally not part of the core Repository interface; the role
// lifecycle outbox uses it to avoid deleting a recreated role's groupings.
func (r Repository) ExistsByNameForOrganization(ctx context.Context, organizationID, name string) (bool, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, queryRoleExistsByName, organizationID, name).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// LockByIDForOrganization serializes terminal role deletion with projections
// that hold SHARE locks on the role row while reading enabled bindings.
func (r Repository) LockByIDForOrganization(ctx context.Context, id, organizationID string) error {
	var lockedID string
	if err := r.db.QueryRow(ctx, queryLockRoleByIDForOrganization, id, organizationID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.NewNotFound("role not found")
		}
		return err
	}
	return nil
}

func (r Repository) Delete(ctx context.Context, id, organizationID string) error {
	tag, err := r.db.Exec(ctx, queryDeleteRole, id, organizationID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NewNotFound("role not found")
	}
	return nil
}

var _ domain.Repository = Repository{}

func maxInt(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}
