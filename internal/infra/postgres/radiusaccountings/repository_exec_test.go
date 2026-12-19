package radiusaccountings

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/radiusaccountings"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRadiusaccountings_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestRadiusaccountings_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.RadiusAccounting{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestRadiusaccountings_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.RadiusAccounting{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestRadiusaccountings_Update(t *testing.T) {
	var capturedSQL string
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			capturedArgs = args
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.RadiusAccounting{ID: "test-1", OrganizationID: "org-1", Revision: 2}
	err := repo.Update(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
	assert.Contains(t, capturedSQL, "organization_id = guliangiam.resolve_org_id($12)")
	assert.Contains(t, capturedSQL, "revision=$13")
	require.Len(t, capturedArgs, 13)
	assert.Equal(t, int64(2), capturedArgs[9], "SET revision remains the incremented value")
	assert.Equal(t, "test-1", capturedArgs[10])
	assert.Equal(t, "org-1", capturedArgs[11], "update must carry the entity organization predicate")
	assert.Equal(t, int64(1), capturedArgs[12], "CAS uses Revision-1")
}

func TestRadiusaccountings_Update_ZeroRowsStaleRevisionIsPreconditionFailed(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			assert.Equal(t, QueryUpdate, sql)
			assert.Equal(t, int64(1), args[12])
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, querySelectRevision, sql)
			assert.Equal(t, []any{"test-1", "org-1"}, args)
			return shared.NewMockRow([]any{int64(7)}, nil)
		},
	}

	err := NewRepository(db).Update(t.Context(), &domain.RadiusAccounting{ID: "test-1", OrganizationID: "org-1", Revision: 2})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, 412, appErr.HTTPStatus())
	assert.Equal(t, int64(7), appErr.Meta["revision"])
	assert.Equal(t, 1, queryCalls)
}

func TestRadiusaccountings_Update_ZeroRowsIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			assert.Equal(t, querySelectRevision, sql)
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewRepository(db)

	err := repo.Update(t.Context(), &domain.RadiusAccounting{ID: "test-1", OrganizationID: "org-1", Revision: 2})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestRadiusaccountings_Update_ZeroRowsSameRevisionIsNoOpSuccess(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			return shared.NewMockRow([]any{int64(1)}, nil)
		},
	}

	err := NewRepository(db).Update(t.Context(), &domain.RadiusAccounting{ID: "test-1", OrganizationID: "org-1", Revision: 2})
	require.NoError(t, err)
	assert.Equal(t, 1, queryCalls, "same-revision zero rows needs only classification")
}

func TestRadiusaccountings_Update_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.RadiusAccounting{ID: "test-1"}
	err := repo.Update(t.Context(), item)
	assert.Error(t, err)
}

func TestRadiusaccountings_Delete(t *testing.T) {
	var capturedSQL string
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			capturedArgs = args
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1", "org-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
	assert.Contains(t, capturedSQL, "organization_id = guliangiam.resolve_org_id($2)")
	require.Len(t, capturedArgs, 2)
	assert.Equal(t, "test-1", capturedArgs[0])
	assert.Equal(t, "org-1", capturedArgs[1])
}

func TestRadiusaccountings_Delete_ZeroRowsIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("DELETE 0"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1", "org-1")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestRadiusaccountings_Delete_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1", "org-1")
	assert.Error(t, err)
}
