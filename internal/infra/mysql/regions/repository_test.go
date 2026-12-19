package regions

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMockRepository(t *testing.T) (Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	return NewRepository(db), mock, func() { _ = db.Close() }
}

func TestResolveBatch_EmptyInputSkipsQuery(t *testing.T) {
	repo, mock, closeFn := newMockRepository(t)
	defer closeFn()

	got, err := repo.ResolveBatch(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
	require.NoError(t, mock.ExpectationsWereMet())
}

// TestResolveBatch_PositionalPlaceholdersNeedThreeArgCopies 锁定 MySQL 移植正确性：
// SQL 含 3 组 IN (?,?)（organizations 命中、tenant_instances 命中、NOT IN 排除），
// MySQL 的 ? 为位置占位符，不能像 PG $N 那样复用编号，因此必须传 3×len(batch) 个参数。
// 回归前只传 2 份（4 个参数），sqlmock 参数计数与真实 MySQL 驱动都会拒绝。
func TestResolveBatch_PositionalPlaceholdersNeedThreeArgCopies(t *testing.T) {
	repo, mock, closeFn := newMockRepository(t)
	defer closeFn()

	ids := []string{"org-a", "org-b"}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT o.id, o.region_code FROM organizations o")).
		WithArgs(
			"org-a", "org-b", // IN #1 organizations
			"org-a", "org-b", // IN #2 tenant_instances
			"org-a", "org-b", // IN #3 NOT IN exclusion
		).
		WillReturnRows(sqlmock.NewRows([]string{"id", "region_code"}).
			AddRow("org-a", "cn-east-1").
			AddRow("org-b", "cn-north-1"))

	got, err := repo.ResolveBatch(context.Background(), ids)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"org-a": "cn-east-1", "org-b": "cn-north-1"}, got)
	require.NoError(t, mock.ExpectationsWereMet())
}
