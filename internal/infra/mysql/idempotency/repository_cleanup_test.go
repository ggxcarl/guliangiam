package idempotency

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	domainidem "github.com/guliangiam/guliangiam/internal/domain/idempotency"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func newMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	return db, mock
}

func TestQueryTryAcquireUsesSuffixConflictClause(t *testing.T) {
	upper := strings.ToUpper(QueryTryAcquire)
	assert.NotContains(t, upper, "VALUES\nINSERT IGNORE")
	assert.Contains(t, upper, "ON DUPLICATE KEY UPDATE ID = ID")
}

func TestRepository_TryAcquireInsertUsesExecAndReadsCreatedRecord(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	cols := []string{
		"id", "organization_id", "scope", "idempotency_key",
		"request_method", "request_path", "request_hash", "status",
		"response_status", "response_body", "content_type", "completed_at", "expires_at", "created_at",
	}
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	const scope = "orders:/api/v1/orders:org-1:user-1"
	const key = "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99"
	rec := &domainidem.Record{ID: "rec-new", Scope: scope, Key: key, RequestMethod: "POST", RequestPath: "/api/v1/orders", RequestHash: "h1"}

	mock.ExpectExec(regexp.QuoteMeta(QueryTryAcquire)).
		WithArgs("rec-new", nil, scope, key, "POST", "/api/v1/orders", "h1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(QueryGetByScopeKey)).WithArgs(scope, key).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			"rec-new", nil, scope, key, "POST", "/api/v1/orders", "h1", "in_progress",
			nil, nil, nil, nil, now.Add(24*time.Hour), now,
		))

	out, acquired, err := NewRepository(db).TryAcquire(context.Background(), rec)
	assert.NoError(t, err)
	assert.True(t, acquired)
	if assert.NotNil(t, out) {
		assert.Equal(t, "rec-new", out.ID)
		assert.Equal(t, domainidem.StatusInProgress, out.Status)
	}
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_TryAcquireReclaimsExpiredRecordBeforeRetry(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	cols := []string{
		"id", "organization_id", "scope", "idempotency_key",
		"request_method", "request_path", "request_hash", "status",
		"response_status", "response_body", "content_type", "completed_at", "expires_at", "created_at",
	}
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	const scope = "orders:/api/v1/orders:org-1:user-1"
	const key = "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99"
	rec := &domainidem.Record{ID: "rec-new", Scope: scope, Key: key, RequestMethod: "POST", RequestPath: "/api/v1/orders", RequestHash: "h1"}

	mock.ExpectExec(regexp.QuoteMeta(QueryTryAcquire)).
		WithArgs("rec-new", nil, scope, key, "POST", "/api/v1/orders", "h1").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM idempotency_keys
			WHERE scope = ? AND idempotency_key = ? AND expires_at <= NOW()`)).
		WithArgs(scope, key).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(QueryTryAcquire)).
		WithArgs("rec-new", nil, scope, key, "POST", "/api/v1/orders", "h1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(QueryGetByScopeKey)).WithArgs(scope, key).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			"rec-new", nil, scope, key, "POST", "/api/v1/orders", "h1", "in_progress",
			nil, nil, nil, nil, now.Add(24*time.Hour), now,
		))

	out, acquired, err := NewRepository(db).TryAcquire(context.Background(), rec)
	assert.NoError(t, err)
	assert.True(t, acquired)
	if assert.NotNil(t, out) {
		assert.Equal(t, "rec-new", out.ID)
	}
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_TryAcquireFailedSameHashReacquired(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	cols := []string{
		"id", "organization_id", "scope", "idempotency_key",
		"request_method", "request_path", "request_hash", "status",
		"response_status", "response_body", "content_type", "completed_at", "expires_at", "created_at",
	}
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	const scope = "orders:/api/v1/orders:org-1:user-1"
	const key = "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99"
	rec := &domainidem.Record{Scope: scope, Key: key, RequestMethod: "POST", RequestPath: "/api/v1/orders", RequestHash: "h1"}
	mock.ExpectExec(regexp.QuoteMeta(QueryTryAcquire)).
		WithArgs(sqlmock.AnyArg(), nil, scope, key, "POST", "/api/v1/orders", "h1").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(QueryDeleteExpiredByKey)).WithArgs(scope, key).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(QueryGetByScopeKey)).WithArgs(scope, key).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			"rec-1", nil, scope, key, "POST", "/api/v1/orders", "h1", "failed",
			500, `{"error":true}`, "application/json", now, now.Add(time.Hour), now,
		))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE idempotency_keys
				SET status = 'in_progress', request_method = ?, request_path = ?, request_hash = ?,
				    response_status = NULL, response_body = NULL, content_type = NULL,
				    completed_at = NULL, expires_at = DATE_ADD(NOW(), INTERVAL 24 HOUR), updated_at = NOW()
				WHERE scope = ? AND idempotency_key = ? AND status = 'failed' AND expires_at > NOW()`)).
		WithArgs("POST", "/api/v1/orders", "h1", scope, key).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(QueryGetByScopeKey)).WithArgs(scope, key).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			"rec-1", nil, scope, key, "POST", "/api/v1/orders", "h1", "in_progress",
			nil, nil, nil, nil, now.Add(24*time.Hour), now,
		))

	out, acquired, err := NewRepository(db).TryAcquire(context.Background(), rec)
	assert.NoError(t, err)
	assert.True(t, acquired)
	assert.Equal(t, "rec-1", out.ID)
	assert.Equal(t, domainidem.StatusInProgress, out.Status)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_DeleteExpired(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	cutoff := time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC)

	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM idempotency_keys")).
		WithArgs(cutoff, 1000).
		WillReturnResult(sqlmock.NewResult(0, 3))

	repo := NewRepository(db)
	n, err := repo.DeleteExpired(context.Background(), cutoff, 1000)
	assert.NoError(t, err)
	assert.Equal(t, int64(3), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestRepository_Complete_ContentType pins BE-E-12③ (MySQL mirror): Complete
// writes the captured Content-Type into the content_type column.
func TestRepository_Complete_ContentType(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(QueryComplete)).
		WithArgs("succeeded", 201, `{"ok":true}`, "application/json", "rec-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	repo := NewRepository(db)
	err := repo.Complete(context.Background(), "rec-1", domainidem.StatusSucceeded, 201, `{"ok":true}`, "application/json")
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestRepository_Complete_EmptyContentTypeStoresNull: an unset Content-Type
// must be stored as NULL so legacy replay behavior is preserved.
func TestRepository_Complete_EmptyContentTypeStoresNull(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(QueryComplete)).
		WithArgs("succeeded", 200, "body", nil, "rec-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	repo := NewRepository(db)
	err := repo.Complete(context.Background(), "rec-1", domainidem.StatusSucceeded, 200, "body", "")
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestRepository_GetByScopeAndKey_ContentTypeShape pins the 14-column scan
// (content_type after response_body) and the NULL fallback for legacy rows.
func TestRepository_CompleteRejectsMissingOrNonInProgressRecord(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(QueryComplete)).
		WithArgs("succeeded", 200, `{"ok":true}`, "application/json", "rec-1").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := NewRepository(db).Complete(context.Background(), "rec-1", domainidem.StatusSucceeded, 200, `{"ok":true}`, "application/json")
	var appErr *apperrors.Error
	if assert.ErrorAs(t, err, &appErr) {
		assert.Equal(t, apperrors.CodeConflict, appErr.Code)
	}
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_GetByScopeAndKey_ContentTypeShape(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	cols := []string{
		"id", "organization_id", "scope", "idempotency_key",
		"request_method", "request_path", "request_hash",
		"status", "response_status", "response_body", "content_type",
		"completed_at", "expires_at", "created_at",
	}
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(QueryGetByScopeKey)).
		WithArgs("acme:u:/api/v1/orders", "k-1").
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			"rec-1", nil, "acme:u:/api/v1/orders", "k-1",
			"POST", "/api/v1/orders", "h1",
			"succeeded", 201, `{"ok":true}`, "application/json",
			now, now.Add(24*time.Hour), now,
		))

	repo := NewRepository(db)
	rec, err := repo.GetByScopeAndKey(context.Background(), "acme:u:/api/v1/orders", "k-1")
	assert.NoError(t, err)
	assert.NotNil(t, rec)
	assert.NotNil(t, rec.ContentType)
	assert.Equal(t, "application/json", *rec.ContentType)

	// Second scan of the same query: legacy NULL row keeps ContentType nil.
	mock.ExpectQuery(regexp.QuoteMeta(QueryGetByScopeKey)).
		WithArgs("acme:u:/api/v1/orders", "k-legacy").
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			"rec-legacy", nil, "acme:u:/api/v1/orders", "k-legacy",
			"POST", "/api/v1/orders", "h1",
			"succeeded", 200, `{"ok":true}`, nil,
			now, now.Add(24*time.Hour), now,
		))
	legacy, err := repo.GetByScopeAndKey(context.Background(), "acme:u:/api/v1/orders", "k-legacy")
	assert.NoError(t, err)
	assert.NotNil(t, legacy)
	assert.Nil(t, legacy.ContentType)
	assert.NoError(t, mock.ExpectationsWereMet())
}
