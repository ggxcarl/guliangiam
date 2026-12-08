package forms

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/forms"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForms_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestForms_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Form{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestForms_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Form{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestForms_Update(t *testing.T) {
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

	item := &domain.Form{ID: "test-1", OrganizationID: "org-1", Revision: 2}
	err := repo.Update(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
	assert.Contains(t, capturedSQL, "AND revision=$10")
	require.Len(t, capturedArgs, 10)
	assert.Equal(t, "org-1", capturedArgs[8], "update must carry the entity organization predicate")
	assert.Equal(t, int64(1), capturedArgs[9])
}

func TestForms_Update_ZeroRowsClassification(t *testing.T) {
	tests := []struct {
		name            string
		currentRevision int64
		noRows          bool
		wantCode        apperrors.Code
	}{
		{name: "stale revision is 412 with current revision", currentRevision: 7, wantCode: apperrors.CodePreconditionFailed},
		{name: "missing row is 404", noRows: true, wantCode: apperrors.CodeNotFound},
		{name: "equal revision is a successful no-op", currentRevision: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			selectCalls := 0
			db := &shared.MockDBTX{
				ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
					assert.Equal(t, QueryUpdate, sql)
					require.Len(t, args, 10)
					assert.Equal(t, int64(1), args[9])
					return pgconn.NewCommandTag("UPDATE 0"), nil
				},
				QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
					selectCalls++
					assert.Equal(t, querySelectRevision, sql)
					assert.Equal(t, []any{"form-1", "org-1"}, args)
					if tc.noRows {
						return shared.NewMockRow(nil, pgx.ErrNoRows)
					}
					return shared.NewMockRow([]any{tc.currentRevision}, nil)
				},
			}

			item := &domain.Form{ID: "form-1", OrganizationID: "org-1", Revision: 2}
			err := NewRepository(db).Update(t.Context(), item)
			if tc.wantCode == "" {
				require.NoError(t, err)
				assert.Equal(t, int64(2), item.Revision)
			} else {
				var appErr *apperrors.Error
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tc.wantCode, appErr.Code)
				if tc.wantCode == apperrors.CodePreconditionFailed {
					assert.Equal(t, int64(7), appErr.Meta["revision"])
				}
			}
			assert.Equal(t, 1, selectCalls)
		})
	}
}

func TestForms_Update_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Form{ID: "test-1"}
	err := repo.Update(t.Context(), item)
	assert.Error(t, err)
}

func TestForms_Delete(t *testing.T) {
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
	require.Len(t, capturedArgs, 2)
	assert.Equal(t, "test-1", capturedArgs[0])
	assert.Equal(t, "org-1", capturedArgs[1])
}

func TestForms_Delete_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1", "org-1")
	assert.Error(t, err)
}

func TestForms_Delete_ZeroRowsIsNotFound(t *testing.T) {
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
