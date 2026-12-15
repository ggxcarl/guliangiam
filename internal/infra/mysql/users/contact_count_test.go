package users

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestCountLoginContactsPassesOrgAndNormalizedValue(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()
	repo := NewRepository(db)

	mock.ExpectQuery(regexp.QuoteMeta(queryCountLoginEmailUsers+" FOR UPDATE")).
		WithArgs("org-1", "org-1", "User@Example.com").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("u1").AddRow("u2"))
	count, err := repo.CountLoginEmailUsers(context.Background(), "org-1", " User@Example.com ")
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	mock.ExpectQuery(regexp.QuoteMeta(queryCountLoginPhoneUsersPrefix+"?,?) FOR UPDATE")).
		WithArgs("org-1", "org-1", "13800000000", "+8613800000000").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("u1").AddRow("u2"))
	count, err = repo.CountLoginPhoneUsers(context.Background(), "org-1", []string{"13800000000", " +8613800000000 "})
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	require.NoError(t, mock.ExpectationsWereMet())
}
