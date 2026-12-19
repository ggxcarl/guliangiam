package users

import (
	"regexp"

	"github.com/DATA-DOG/go-sqlmock"
)

func expectMySQLContactLock(mock sqlmock.Sqlmock, organizationID string) {
	mock.ExpectQuery(regexp.QuoteMeta(queryLockContactMutations)).
		WithArgs(organizationID).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(organizationID))
}

func expectMySQLProfileOrganizationLookup(mock sqlmock.Sqlmock, userID, organizationID string) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT organization_id FROM users WHERE id = ?`)).
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(organizationID))
}
