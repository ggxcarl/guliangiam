package platformadmins

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/platform_admins"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	testNow        = time.Date(2026, 12, 13, 8, 0, 0, 123000, time.UTC)
	testApprovedAt = testNow.Add(-time.Hour)
	testExpiresAt  = testNow.Add(24 * time.Hour)
)

func newMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
		require.NoError(t, mock.ExpectationsWereMet())
	})
	return db, mock
}

func requireErrorCode(t *testing.T, err error, code apperrors.Code) *apperrors.Error {
	t.Helper()
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, code, appErr.Code)
	return appErr
}

var adminColumns = []string{
	"id", "user_id", "created_by", "is_active", "created_at", "updated_at", "revision",
}

func adminRow(id string, revision int64) []driver.Value {
	return []driver.Value{
		id, "user-1", sql.NullString{String: "creator-1", Valid: true}, true,
		testNow, testNow, revision,
	}
}

var scopeColumns = []string{
	"id", "platform_admin_id", "scope_type", "target_tenants", "approved_by",
	"approved_at", "is_bootstrap", "expires_at", "created_at",
}

func TestGetByUserIDNotFoundMapsToAppNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(queryGetByUserID)).
		WithArgs("missing-user").
		WillReturnRows(sqlmock.NewRows(adminColumns))

	admin, err := NewRepository(db).GetByUserID(context.Background(), "missing-user")
	assert.Nil(t, admin)
	requireErrorCode(t, err, apperrors.CodeNotFound)
}

func TestGetByIDScansNullableCreatedBy(t *testing.T) {
	db, mock := newMockDB(t)
	row := adminRow("admin-1", 2)
	row[2] = sql.NullString{}
	mock.ExpectQuery(regexp.QuoteMeta(queryGetByID)).
		WithArgs("admin-1").
		WillReturnRows(sqlmock.NewRows(adminColumns).AddRow(row...))

	admin, err := NewRepository(db).GetByID(context.Background(), "admin-1")
	require.NoError(t, err)
	assert.Empty(t, admin.CreatedBy)
	assert.Equal(t, int64(2), admin.Revision)
}

func TestListAdminsBindsFiltersAndCount(t *testing.T) {
	db, mock := newMockDB(t)
	active := false
	mock.ExpectQuery(regexp.QuoteMeta(queryList)).
		WithArgs(false, false, "user", "user", 20, 0).
		WillReturnRows(sqlmock.NewRows(adminColumns).AddRow(adminRow("admin-1", 1)...))
	mock.ExpectQuery(regexp.QuoteMeta(queryCount)).
		WithArgs(false, false, "user", "user").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))

	items, total, err := NewRepository(db).List(context.Background(), domain.ListOptions{
		Page: 1, PageSize: 20, Active: &active, Keyword: "user",
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "admin-1", items[0].ID)
	assert.Equal(t, int64(1), total)
}

func TestCreateAdminUsesNullForEmptyCreatedBy(t *testing.T) {
	db, mock := newMockDB(t)
	admin := &domain.PlatformAdmin{
		ID: "admin-1", UserID: "user-1", IsActive: true,
		CreatedAt: testNow, UpdatedAt: testNow, Revision: 1,
	}
	mock.ExpectExec(regexp.QuoteMeta(queryInsert)).
		WithArgs("admin-1", "user-1", sql.NullString{}, true, testNow, testNow, int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	require.NoError(t, NewRepository(db).Create(context.Background(), admin))
}

func TestUpdateAdminReadsIncrementedRevision(t *testing.T) {
	db, mock := newMockDB(t)
	admin := &domain.PlatformAdmin{
		ID: "admin-1", CreatedBy: "creator-1", IsActive: true,
		UpdatedAt: testNow, Revision: 3,
	}
	mock.ExpectExec(regexp.QuoteMeta(queryUpdate)).
		WithArgs("creator-1", true, testNow, "admin-1", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(queryRevisionByID)).
		WithArgs("admin-1").
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(4)))

	require.NoError(t, NewRepository(db).Update(context.Background(), admin))
	assert.Equal(t, int64(4), admin.Revision)
}

func TestUpdateAdminZeroRowsClassifiesStaleRevision(t *testing.T) {
	db, mock := newMockDB(t)
	admin := &domain.PlatformAdmin{ID: "admin-1", Revision: 3, UpdatedAt: testNow}
	mock.ExpectExec(regexp.QuoteMeta(queryUpdate)).
		WithArgs(sql.NullString{}, false, testNow, "admin-1", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(queryRevisionByID)).
		WithArgs("admin-1").
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(7)))

	err := NewRepository(db).Update(context.Background(), admin)
	appErr := requireErrorCode(t, err, apperrors.CodePreconditionFailed)
	assert.Equal(t, int64(7), appErr.Meta["revision"])
}

func TestUpdateAdminZeroRowsClassifiesMissingRow(t *testing.T) {
	db, mock := newMockDB(t)
	admin := &domain.PlatformAdmin{ID: "missing", Revision: 3, UpdatedAt: testNow}
	mock.ExpectExec(regexp.QuoteMeta(queryUpdate)).
		WithArgs(sql.NullString{}, false, testNow, "missing", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(queryRevisionByID)).
		WithArgs("missing").
		WillReturnRows(sqlmock.NewRows([]string{"revision"}))

	err := NewRepository(db).Update(context.Background(), admin)
	requireErrorCode(t, err, apperrors.CodeNotFound)
}

func TestUpdateAdminZeroRowsSameRevisionStillReadsBack(t *testing.T) {
	db, mock := newMockDB(t)
	admin := &domain.PlatformAdmin{ID: "admin-1", Revision: 3, UpdatedAt: testNow}
	mock.ExpectExec(regexp.QuoteMeta(queryUpdate)).
		WithArgs(sql.NullString{}, false, testNow, "admin-1", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	// First probe is the zero-row classifier; second is the normal readback.
	mock.ExpectQuery(regexp.QuoteMeta(queryRevisionByID)).
		WithArgs("admin-1").
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(3)))
	mock.ExpectQuery(regexp.QuoteMeta(queryRevisionByID)).
		WithArgs("admin-1").
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(3)))

	require.NoError(t, NewRepository(db).Update(context.Background(), admin))
	assert.Equal(t, int64(3), admin.Revision)
}

func TestSetActiveAndDeletePreserveZeroRowNotFound(t *testing.T) {
	t.Run("set active", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectExec(regexp.QuoteMeta(querySetActive)).
			WithArgs(false, "missing").
			WillReturnResult(sqlmock.NewResult(0, 0))
		err := NewRepository(db).SetActive(context.Background(), "missing", false)
		requireErrorCode(t, err, apperrors.CodeNotFound)
	})
	t.Run("delete", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectExec(regexp.QuoteMeta(queryDelete)).
			WithArgs("missing").
			WillReturnResult(sqlmock.NewResult(0, 0))
		err := NewRepository(db).Delete(context.Background(), "missing")
		requireErrorCode(t, err, apperrors.CodeNotFound)
	})
}

func TestListScopesBindsOnlyActiveAndScansJSONAndNulls(t *testing.T) {
	db, mock := newMockDB(t)
	approverID := "approver-1"
	rows := sqlmock.NewRows(scopeColumns).
		AddRow(
			"scope-targeted", "admin-1", domain.ScopeTypeTargeted,
			[]byte(`["tenant-a","tenant-b"]`),
			sql.NullString{String: approverID, Valid: true},
			sql.NullTime{Time: testApprovedAt, Valid: true},
			false, testExpiresAt, testNow,
		).
		AddRow(
			"scope-all", "admin-1", domain.ScopeTypeAll, []byte(`[]`),
			sql.NullString{}, sql.NullTime{}, true, testExpiresAt, testNow,
		)
	mock.ExpectQuery(regexp.QuoteMeta(queryListScopesByAdmin)).
		WithArgs("admin-1", true).
		WillReturnRows(rows)

	scopes, err := NewScopeRepository(db).ListByPlatformAdmin(
		context.Background(), "admin-1", domain.ScopeListOptions{OnlyActive: true})
	require.NoError(t, err)
	require.Len(t, scopes, 2)
	assert.Equal(t, []string{"tenant-a", "tenant-b"}, scopes[0].TargetTenants)
	require.NotNil(t, scopes[0].ApprovedBy)
	assert.Equal(t, approverID, *scopes[0].ApprovedBy)
	require.NotNil(t, scopes[0].ApprovedAt)
	assert.True(t, scopes[0].ApprovedAt.Equal(testApprovedAt))
	assert.Empty(t, scopes[1].TargetTenants)
	assert.Nil(t, scopes[1].ApprovedBy)
	assert.Nil(t, scopes[1].ApprovedAt)
	assert.True(t, scopes[1].IsBootstrap)

	mock.ExpectQuery(regexp.QuoteMeta(queryListScopesByAdmin)).
		WithArgs("admin-1", false).
		WillReturnRows(sqlmock.NewRows(scopeColumns))
	scopes, err = NewScopeRepository(db).ListByPlatformAdmin(
		context.Background(), "admin-1", domain.ScopeListOptions{OnlyActive: false})
	require.NoError(t, err)
	assert.Empty(t, scopes)
}

func TestGetScopeByIDNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(queryGetScopeByID)).
		WithArgs("missing").
		WillReturnRows(sqlmock.NewRows(scopeColumns))
	scope, err := NewScopeRepository(db).GetByID(context.Background(), "missing")
	assert.Nil(t, scope)
	requireErrorCode(t, err, apperrors.CodeNotFound)
}

func TestCreateScopeJSONAndNullableApproval(t *testing.T) {
	db, mock := newMockDB(t)
	scope := &domain.PlatformAdminScope{
		ID: "scope-1", PlatformAdminID: "admin-1", ScopeType: domain.ScopeTypeTargeted,
		TargetTenants: []string{"tenant-a"}, ExpiresAt: testExpiresAt, CreatedAt: testNow,
	}
	mock.ExpectExec(regexp.QuoteMeta(queryInsertScope)).
		WithArgs(
			"scope-1", "admin-1", domain.ScopeTypeTargeted, []byte(`["tenant-a"]`),
			sql.NullString{}, sql.NullTime{}, false, testExpiresAt, testNow,
		).
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, NewScopeRepository(db).Create(context.Background(), scope))

	// A nil slice for an all-scope must still write a valid JSON empty array.
	encoded, err := scopeJSON(&domain.PlatformAdminScope{})
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(encoded))
}

func TestApproveAndDeleteScopeZeroRowSemantics(t *testing.T) {
	t.Run("approve", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectExec(regexp.QuoteMeta(queryApproveScope)).
			WithArgs("approver-1", "scope-1").
			WillReturnResult(sqlmock.NewResult(0, 0))
		err := NewScopeRepository(db).Approve(context.Background(), "scope-1", "approver-1")
		requireErrorCode(t, err, apperrors.CodeForbidden)
	})
	t.Run("delete", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectExec(regexp.QuoteMeta(queryDeleteScope)).
			WithArgs("missing").
			WillReturnResult(sqlmock.NewResult(0, 0))
		err := NewScopeRepository(db).Delete(context.Background(), "missing")
		requireErrorCode(t, err, apperrors.CodeNotFound)
	})
}

func TestHasActiveScopeForTenantAllAndTargetedShape(t *testing.T) {
	assert.Contains(t, queryHasActiveScopeForTenant, "s.scope_type = 'all'")
	assert.Contains(t, queryHasActiveScopeForTenant, "s.scope_type = 'targeted'")
	assert.Contains(t, queryHasActiveScopeForTenant,
		"JSON_CONTAINS(s.target_tenants, JSON_QUOTE(?))")

	for _, tc := range []struct {
		name   string
		exists bool
	}{
		{name: "all", exists: true},
		{name: "targeted", exists: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			mock.ExpectQuery(regexp.QuoteMeta(queryHasActiveScopeForTenant)).
				WithArgs("admin-1", "tenant-1").
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(tc.exists))
			got, err := NewScopeRepository(db).HasActiveScopeForTenant(
				context.Background(), "admin-1", "tenant-1")
			require.NoError(t, err)
			assert.Equal(t, tc.exists, got)
		})
	}
}

func TestScopeQueriesShareSingleValidityPredicate(t *testing.T) {
	for _, fragment := range []string{
		"expires_at > NOW()", "is_bootstrap", "approved_by IS NOT NULL",
	} {
		assert.Contains(t, scopeValidity, fragment)
	}
	for name, query := range map[string]string{
		"list":  queryListScopesByAdmin,
		"gate7": queryHasActiveScopeForTenant,
	} {
		assert.Contains(t, query, scopeValidity, name)
		assert.Equal(t, 1, strings.Count(query, "approved_by IS NOT NULL"), name)
		assert.Equal(t, 1, strings.Count(query, "expires_at > NOW()"), name)
	}
}
