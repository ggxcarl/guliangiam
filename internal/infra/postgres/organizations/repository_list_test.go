package organizations

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
)

func TestRepository_List_QueryError(t *testing.T) {
	mockDB := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			return nil, fmt.Errorf("db error")
		},
	}
	repo := NewRepository(mockDB)
	_, _, err := repo.List(context.Background(), domain.ListQuery{Page: 1, PageSize: 10})
	require.Error(t, err)
}

func TestRepository_List_CountError(t *testing.T) {
	mockDB := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			return shared.NewMockRows(nil), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			return shared.NewMockRow(nil, fmt.Errorf("count error"))
		},
	}
	repo := NewRepository(mockDB)
	_, _, err := repo.List(context.Background(), domain.ListQuery{Page: 1, PageSize: 10})
	require.Error(t, err)
}

// 历史数据用 normal 表示可用；active 过滤必须同时命中 active 与 normal。
func TestRepository_List_ActiveIncludesLegacyNormal(t *testing.T) {
	var listSQL string
	var countSQL string
	mockDB := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			listSQL = sql
			return shared.NewMockRows(nil), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			countSQL = sql
			return shared.NewMockRow([]any{int64(0)}, nil)
		},
	}
	repo := NewRepository(mockDB)
	_, _, err := repo.List(context.Background(), domain.ListQuery{
		Page:     1,
		PageSize: 10,
		Status:   "active",
	})
	require.NoError(t, err)
	require.Contains(t, listSQL, "o.status IN ('active', 'normal')")
	require.Contains(t, countSQL, "o.status IN ('active', 'normal')")
}

// 列表投影必须携带默认应用名：只回 id 会让组织列表显示裸 UUID。
func TestRepository_List_OrganizationBoundaryAppliedToRowsAndCount(t *testing.T) {
	var listArgs, countArgs []any
	mockDB := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			listArgs = append([]any(nil), args...)
			return shared.NewMockRows(nil), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			countArgs = append([]any(nil), args...)
			return shared.NewMockRow([]any{int64(0)}, nil)
		},
	}
	organizationID := "019abc00-0000-7000-8000-000000000001"
	repo := NewRepository(mockDB)
	_, _, err := repo.List(context.Background(), domain.ListQuery{
		Page: 1, PageSize: 10, OrganizationID: organizationID,
	})
	require.NoError(t, err)
	require.Len(t, listArgs, 5)
	require.Equal(t, organizationID, listArgs[2])
	require.Len(t, countArgs, 3)
	require.Equal(t, organizationID, countArgs[2])
}

func TestScanOrganizationListRow_CarriesDefaultApplicationName(t *testing.T) {
	names := shared.ProjectionColumnNames(queryListOrganizations)
	require.NotEmpty(t, names)
	require.Contains(t, names, "default_application_name")

	values := make([]any, len(names))
	for i, name := range names {
		if name == "default_application_name" {
			values[i] = "员工门户"
		}
	}

	row, err := scanOrganizationRow(&shared.ProjectionScanner{Values: values})
	require.NoError(t, err, "scan arity must match the list projection")
	require.Equal(t, "员工门户", row.DefaultApplicationName)
}
