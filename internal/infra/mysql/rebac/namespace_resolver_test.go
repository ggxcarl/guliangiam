package mysql

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNamespaceResolverResolvesAndCachesDefaultNamespace(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "organization_id", "name", "display_name", "relation_defs",
		"version", "created_at", "updated_at", "revision_counter",
	}).AddRow("ns-default", "org-1", "default", "Default", []byte(`{}`), 1, time.Now(), time.Now(), 0)
	mock.ExpectQuery("SELECT id, organization_id, name, display_name").
		WithArgs("org-1", "default").WillReturnRows(rows)

	resolver := NewNamespaceResolver(db)
	got, err := resolver.Resolve(context.Background(), "org-1")
	require.NoError(t, err)
	assert.Equal(t, "ns-default", got)

	got, err = resolver.Resolve(context.Background(), "org-1")
	require.NoError(t, err)
	assert.Equal(t, "ns-default", got, "successful lookup must use cache")
	require.NoError(t, mock.ExpectationsWereMet(), "second Resolve must not query again")
}

func TestNamespaceResolverMissIsNotCached(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery("SELECT id, organization_id, name, display_name").
		WithArgs("org-1", "default").WillReturnError(sql.ErrNoRows)
	resolver := NewNamespaceResolver(db)
	got, err := resolver.Resolve(context.Background(), "org-1")
	require.NoError(t, err)
	assert.Empty(t, got)

	rows := sqlmock.NewRows([]string{
		"id", "organization_id", "name", "display_name", "relation_defs",
		"version", "created_at", "updated_at", "revision_counter",
	}).AddRow("ns-later", "org-1", "default", "Default", []byte(`{}`), 1, time.Now(), time.Now(), 0)
	mock.ExpectQuery("SELECT id, organization_id, name, display_name").
		WithArgs("org-1", "default").WillReturnRows(rows)
	got, err = resolver.Resolve(context.Background(), "org-1")
	require.NoError(t, err)
	assert.Equal(t, "ns-later", got, "a namespace provisioned after a miss must become visible")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestNamespaceResolverPropagatesDatabaseFailure(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery("SELECT id, organization_id, name, display_name").
		WithArgs("org-1", "default").WillReturnError(errors.New("database unavailable"))
	resolver := NewNamespaceResolver(db)
	_, err := resolver.Resolve(context.Background(), "org-1")
	require.EqualError(t, err, "database unavailable")
	require.NoError(t, mock.ExpectationsWereMet())
}
