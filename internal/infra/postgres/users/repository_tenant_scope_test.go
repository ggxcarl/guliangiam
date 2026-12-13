package users

import (
	"context"
	"errors"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsers_GetByIDForOrganization_ScopesQuery(t *testing.T) {
	db := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			assert.Contains(t, sql, "organization_id = guliangiam.resolve_org_id($2)")
			require.Len(t, args, 2)
			assert.Equal(t, "user-id", args[0])
			assert.Equal(t, "org-id", args[1])
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewRepository(db)

	_, err := repo.GetByIDForOrganization(context.Background(), "user-id", "org-id")

	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestUsers_MarkContactVerified_GuardsTenantAndCurrentRecipient(t *testing.T) {
	tests := []struct {
		channel       string
		column        string
		otherCheck    string
		untouchedFlag string
	}{
		{channel: "email", column: "email_verified = TRUE", otherCheck: "AND LOWER(email) = LOWER($3)", untouchedFlag: "phone_verified"},
		{channel: "phone", column: "phone_verified = TRUE", otherCheck: "AND phone = $3", untouchedFlag: "email_verified"},
	}
	for _, tt := range tests {
		t.Run(tt.channel, func(t *testing.T) {
			db := &shared.MockDBTX{
				QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
					assert.Contains(t, sql, tt.column)
					assert.Contains(t, sql, tt.otherCheck)
					assert.Contains(t, sql, "organization_id = guliangiam.resolve_org_id($2)")
					assert.NotContains(t, sql, tt.untouchedFlag+" =")
					require.Len(t, args, 3)
					assert.Equal(t, "user-id", args[0])
					assert.Equal(t, "org-id", args[1])
					assert.Equal(t, "current@example.com", args[2])
					return shared.NewMockRow([]any{true}, nil)
				},
			}
			repo := NewRepository(db)
			err := repo.MarkContactVerifiedForOrganization(context.Background(), "user-id", "org-id", tt.channel, "current@example.com")
			require.NoError(t, err)
		})
	}
}

func TestUsers_MarkContactVerified_ChangedRecipientIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		QueryRowFn: func(context.Context, string, ...any) pgx.Row {
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewRepository(db)
	err := repo.MarkContactVerifiedForOrganization(context.Background(), "user-id", "org-id", "email", "old@example.com")
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestUsers_UpdateForOrganization_ScopesQuery(t *testing.T) {
	calls := 0
	db := &shared.MockDBTX{
		ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			calls++
			if calls == 1 {
				assert.Contains(t, sql, "organization_id = guliangiam.resolve_org_id($20)")
				require.Len(t, args, 20)
				assert.Equal(t, "org-id", args[19])
			}
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.UpdateForOrganization(context.Background(), &domain.User{ID: "user-id", OrganizationID: "org-id"}, "org-id")

	require.NoError(t, err)
	assert.Equal(t, 6, calls, "one scoped UPDATE + five user_* upserts")
}

func TestUsers_UpdateForOrganization_ForeignRowIsNotFound(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		// Same organization and soft-delete predicates as the UPDATE: a foreign
		// or deleted user is invisible to the probe, so the result stays NotFound.
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, queryUserRevisionForOrganization, sql)
			assert.Contains(t, sql, "organization_id = guliangiam.resolve_org_id($2)")
			assert.Contains(t, sql, "deleted_at IS NULL")
			require.Len(t, args, 2)
			assert.Equal(t, "user-id", args[0])
			assert.Equal(t, "org-id", args[1])
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewRepository(db)

	err := repo.UpdateForOrganization(context.Background(), &domain.User{ID: "user-id", OrganizationID: "org-id", Revision: 1}, "org-id")

	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assert.Equal(t, 1, queryCalls, "zero-row UPDATE must run exactly one classification query")
}

// A zero-row scoped UPDATE on a visible same-tenant row is a stale revision:
// 412 with the current revision, not a missing resource or generic 409.
func TestUsers_UpdateForOrganization_StaleRevisionIsPreconditionFailed(t *testing.T) {
	queryCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			assert.Equal(t, queryUpdateUserCoreForOrganization, sql)
			assert.Equal(t, int64(2), args[17])
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, queryUserRevisionForOrganization, sql)
			assert.Equal(t, []any{"user-id", "org-id"}, args)
			return shared.NewMockRow([]any{int64(9)}, nil)
		},
	}
	repo := NewRepository(db)

	err := repo.UpdateForOrganization(context.Background(), &domain.User{ID: "user-id", OrganizationID: "org-id", Revision: 3}, "org-id")

	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, 412, appErr.HTTPStatus())
	assert.Equal(t, int64(9), appErr.Meta["revision"])
	assert.Equal(t, 1, queryCalls)
}

func TestUsers_UpdateForOrganization_ZeroRowsSameRevisionContinuesChildWrites(t *testing.T) {
	queryCalls := 0
	execCalls := 0
	db := &shared.MockDBTX{
		ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			execCalls++
			if execCalls == 1 {
				return pgconn.NewCommandTag("UPDATE 0"), nil
			}
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			queryCalls++
			assert.Equal(t, queryUserRevisionForOrganization, sql)
			return shared.NewMockRow([]any{int64(2)}, nil)
		},
	}

	err := NewRepository(db).UpdateForOrganization(context.Background(),
		&domain.User{ID: "user-id", OrganizationID: "org-id", Revision: 3}, "org-id")

	require.NoError(t, err)
	assert.Equal(t, 1, queryCalls)
	assert.Equal(t, 6, execCalls, "same-revision zero row is a no-op; five aggregate upserts still run")
}

func TestUsers_Delete_ScopesQueryAndForeignRowIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			assert.Contains(t, sql, "organization_id = guliangiam.resolve_org_id($2)")
			require.Len(t, args, 2)
			assert.Equal(t, "user-id", args[0])
			assert.Equal(t, "org-id", args[1])
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(context.Background(), "user-id", "org-id")

	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}
