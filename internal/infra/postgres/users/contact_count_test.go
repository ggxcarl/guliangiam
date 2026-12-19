package users

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
)

func TestCountLoginContactsPassesOrgAndNormalizedValue(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		QueryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRow([]any{int64(2)}, nil)
		},
	}
	repo := NewRepository(db)

	count, err := repo.CountLoginEmailUsers(context.Background(), "org-1", " User@Example.com ")
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	require.Contains(t, gotSQL, "COUNT(DISTINCT u.id)")
	require.Contains(t, gotSQL, "lower(p.email) = lower($2)")
	require.Equal(t, []any{"org-1", "User@Example.com"}, gotArgs)

	count, err = repo.CountLoginPhoneUsers(context.Background(), "org-1", []string{"13800000000", " +8613800000000 ", "+8613800000000"})
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	require.Contains(t, gotSQL, "p.phone = ANY($2::text[])")
	require.Equal(t, []any{"org-1", []string{"13800000000", "+8613800000000"}}, gotArgs)
}
