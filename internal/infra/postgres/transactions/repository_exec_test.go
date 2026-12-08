package transactions

import (
	"context"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/transactions"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransactions_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestTransactions_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Transaction{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestTransactions_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Transaction{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestTransactions_Update(t *testing.T) {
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

	item := &domain.Transaction{ID: "tx-1", OrganizationID: "org-1", Revision: 2}
	err := repo.Update(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
	assert.Contains(t, capturedSQL, "organization_id=$6::uuid")
	assert.Contains(t, capturedSQL, "revision=$7")
	require.Len(t, capturedArgs, 7)
	assert.Equal(t, int64(2), capturedArgs[3], "SET revision remains the incremented value")
	assert.Equal(t, "tx-1", capturedArgs[4])
	assert.Equal(t, "org-1", capturedArgs[5], "update must carry the entity organization predicate")
	assert.Equal(t, int64(1), capturedArgs[6], "CAS uses Revision-1")
}

func TestTransactions_Update_ZeroRowsStaleRevisionIsPreconditionFailed(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			assert.Equal(t, QueryUpdate, sql)
			assert.Equal(t, int64(1), args[6])
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, querySelectRevision, sql)
			assert.Equal(t, []any{"tx-1", "org-1"}, args)
			return shared.NewMockRow([]any{int64(7)}, nil)
		},
	}

	err := NewRepository(db).Update(t.Context(), &domain.Transaction{ID: "tx-1", OrganizationID: "org-1", Revision: 2})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, 412, appErr.HTTPStatus())
	assert.Equal(t, int64(7), appErr.Meta["revision"])
	assert.Equal(t, 1, queryCalls)
}

func TestTransactions_Update_ZeroRowsIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			assert.Equal(t, querySelectRevision, sql)
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}

	err := NewRepository(db).Update(t.Context(), &domain.Transaction{ID: "tx-1", OrganizationID: "org-1", Revision: 2})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestTransactions_Update_ZeroRowsSameRevisionIsNoOpSuccess(t *testing.T) {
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

	err := NewRepository(db).Update(t.Context(), &domain.Transaction{ID: "tx-1", OrganizationID: "org-1", Revision: 2})
	require.NoError(t, err)
	assert.Equal(t, 1, queryCalls, "same-revision zero rows needs only classification")
}

func TestTransactions_Update_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Transaction{ID: "test-1"}
	err := repo.Update(t.Context(), item)
	assert.Error(t, err)
}

func TestTransactions_Delete(t *testing.T) {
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

	err := repo.Delete(t.Context(), "tx-1", "org-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
	assert.Contains(t, capturedSQL, "organization_id = guliangiam.resolve_org_id($2)")
	require.Equal(t, []any{"tx-1", "org-1"}, capturedArgs)
}

func TestTransactions_Delete_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "tx-1", "org-1")
	assert.Error(t, err)
}
