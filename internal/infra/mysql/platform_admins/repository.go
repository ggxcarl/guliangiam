package platformadmins

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/platform_admins"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// Repository implements PlatformAdminRepository on MySQL. MySQL has no RLS;
// callers retain the same platform-admin authorization boundary as the PG app.
type Repository struct {
	db mysqlshared.DBTX
}

// ScopeRepository implements PlatformAdminScopeRepository on MySQL.
type ScopeRepository struct {
	db mysqlshared.DBTX
}

func NewRepository(db mysqlshared.DBTX) Repository {
	return Repository{db: db}
}

func NewScopeRepository(db mysqlshared.DBTX) ScopeRepository {
	return ScopeRepository{db: db}
}

var (
	_ domain.PlatformAdminRepository      = Repository{}
	_ domain.PlatformAdminScopeRepository = ScopeRepository{}
)

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAdmin(row rowScanner) (*domain.PlatformAdmin, error) {
	var admin domain.PlatformAdmin
	var createdBy sql.NullString
	if err := row.Scan(
		&admin.ID, &admin.UserID, &createdBy, &admin.IsActive,
		&admin.CreatedAt, &admin.UpdatedAt, &admin.Revision,
	); err != nil {
		return nil, err
	}
	admin.CreatedBy = createdBy.String
	return &admin, nil
}

func nullableString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func nullableStringPtr(value *string) sql.NullString {
	if value == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}

func scanScope(row rowScanner) (*domain.PlatformAdminScope, error) {
	var scope domain.PlatformAdminScope
	var targetTenants []byte
	var approvedBy sql.NullString
	var approvedAt sql.NullTime
	scope.TargetTenants = make([]string, 0)
	if err := row.Scan(
		&scope.ID, &scope.PlatformAdminID, &scope.ScopeType,
		&targetTenants, &approvedBy, &approvedAt,
		&scope.IsBootstrap, &scope.ExpiresAt, &scope.CreatedAt,
	); err != nil {
		return nil, err
	}
	if len(targetTenants) > 0 {
		if err := mysqlshared.UnmarshalJSON(targetTenants, &scope.TargetTenants); err != nil {
			return nil, err
		}
	}
	if approvedBy.Valid {
		value := approvedBy.String
		scope.ApprovedBy = &value
	}
	if approvedAt.Valid {
		value := approvedAt.Time
		scope.ApprovedAt = &value
	}
	return &scope, nil
}

func scopeJSON(scope *domain.PlatformAdminScope) ([]byte, error) {
	targetTenants := scope.TargetTenants
	if targetTenants == nil {
		targetTenants = []string{}
	}
	return mysqlshared.MarshalJSON(targetTenants)
}

func rowsAffected(result sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// ─── PlatformAdminRepository ──────────────────────────────────────────────

func (r Repository) GetByID(ctx context.Context, id string) (*domain.PlatformAdmin, error) {
	admin, err := scanAdmin(r.db.QueryRowContext(ctx, queryGetByID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.NewNotFound("platform admin not found")
	}
	if err != nil {
		return nil, err
	}
	return admin, nil
}

func (r Repository) GetByUserID(ctx context.Context, userID string) (*domain.PlatformAdmin, error) {
	admin, err := scanAdmin(r.db.QueryRowContext(ctx, queryGetByUserID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.NewNotFound("platform admin not found")
	}
	if err != nil {
		return nil, err
	}
	return admin, nil
}

func (r Repository) List(ctx context.Context, opts domain.ListOptions) ([]*domain.PlatformAdmin, int64, error) {
	pageSize := mysqlshared.ClampPageSize(opts.PageSize)
	offset := mysqlshared.PageOffset(opts.Page, pageSize)

	var activeArg any
	if opts.Active != nil {
		activeArg = *opts.Active
	}
	keyword := opts.Keyword

	rows, err := r.db.QueryContext(ctx, queryList,
		activeArg, activeArg, keyword, keyword, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]*domain.PlatformAdmin, 0, pageSize)
	for rows.Next() {
		admin, scanErr := scanAdmin(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, admin)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var total int64
	if err := r.db.QueryRowContext(ctx, queryCount,
		activeArg, activeArg, keyword, keyword).Scan(&total); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r Repository) Create(ctx context.Context, admin *domain.PlatformAdmin) error {
	_, err := r.db.ExecContext(ctx, queryInsert,
		admin.ID, admin.UserID, nullableString(admin.CreatedBy), admin.IsActive,
		admin.CreatedAt, admin.UpdatedAt, admin.Revision,
	)
	return err
}

func (r Repository) Update(ctx context.Context, admin *domain.PlatformAdmin) error {
	expectedRevision := admin.Revision
	n, err := rowsAffected(r.db.ExecContext(ctx, queryUpdate,
		nullableString(admin.CreatedBy), admin.IsActive, admin.UpdatedAt,
		admin.ID, expectedRevision,
	))
	if err != nil {
		return err
	}
	if n == 0 {
		// A missing row remains 404; a different current revision becomes 412.
		if err := mysqlshared.ClassifyRevisionZeroRows(
			ctx, r.db, queryRevisionByID, "platform admin", "platform admin not found",
			expectedRevision, admin.ID,
		); err != nil {
			return err
		}
	}

	var newRevision int64
	if err := r.db.QueryRowContext(ctx, queryRevisionByID, admin.ID).Scan(&newRevision); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apperrors.NewNotFound("platform admin not found")
		}
		return err
	}
	admin.Revision = newRevision
	return nil
}

func (r Repository) SetActive(ctx context.Context, id string, active bool) error {
	n, err := rowsAffected(r.db.ExecContext(ctx, querySetActive, active, id))
	if err != nil {
		return err
	}
	if n == 0 {
		return apperrors.NewNotFound("platform admin not found")
	}
	return nil
}

func (r Repository) Delete(ctx context.Context, id string) error {
	n, err := rowsAffected(r.db.ExecContext(ctx, queryDelete, id))
	if err != nil {
		return err
	}
	if n == 0 {
		return apperrors.NewNotFound("platform admin not found")
	}
	return nil
}

// ─── PlatformAdminScopeRepository ──────────────────────────────────────────

func (r ScopeRepository) GetByID(ctx context.Context, id string) (*domain.PlatformAdminScope, error) {
	scope, err := scanScope(r.db.QueryRowContext(ctx, queryGetScopeByID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.NewNotFound("platform admin scope not found")
	}
	if err != nil {
		return nil, err
	}
	return scope, nil
}

func (r ScopeRepository) ListByPlatformAdmin(ctx context.Context, adminID string, opts domain.ScopeListOptions) ([]*domain.PlatformAdminScope, error) {
	rows, err := r.db.QueryContext(ctx, queryListScopesByAdmin, adminID, opts.OnlyActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*domain.PlatformAdminScope, 0)
	for rows.Next() {
		scope, scanErr := scanScope(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, scope)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r ScopeRepository) Create(ctx context.Context, scope *domain.PlatformAdminScope) error {
	targetTenants, err := scopeJSON(scope)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, queryInsertScope,
		scope.ID, scope.PlatformAdminID, scope.ScopeType, targetTenants,
		nullableStringPtr(scope.ApprovedBy), nullableTime(scope.ApprovedAt),
		scope.IsBootstrap, scope.ExpiresAt, scope.CreatedAt,
	)
	return err
}

func nullableTime(value *time.Time) sql.NullTime {
	if value == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *value, Valid: true}
}

func (r ScopeRepository) Approve(ctx context.Context, scopeID, approverID string) error {
	n, err := rowsAffected(r.db.ExecContext(ctx, queryApproveScope, approverID, scopeID))
	if err != nil {
		return err
	}
	if n == 0 {
		return apperrors.NewForbidden("scope already approved or not found")
	}
	return nil
}

func (r ScopeRepository) Delete(ctx context.Context, id string) error {
	n, err := rowsAffected(r.db.ExecContext(ctx, queryDeleteScope, id))
	if err != nil {
		return err
	}
	if n == 0 {
		return apperrors.NewNotFound("platform admin scope not found")
	}
	return nil
}

// HasActiveScopeForTenant checks the same validity predicate as scope listing.
// All scopes cover every tenant; targeted scopes use exact JSON string membership.
func (r ScopeRepository) HasActiveScopeForTenant(ctx context.Context, adminID, tenantID string) (bool, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, queryHasActiveScopeForTenant, adminID, tenantID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}
