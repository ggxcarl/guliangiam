package deviceauthcodes

import (
	"database/sql"
	"time"
)

type deviceAuthCodeRow struct {
	ID              string
	DeviceCode      string
	UserCode        string
	ClientID        string
	Scope           string
	ExpiresAt       time.Time
	PollIntervalSec int
	Verified        bool
	VerifiedAt      *time.Time
	UserID          sql.NullString
	Username        string
	OrganizationID  sql.NullString
	LastPolledAt    *time.Time
	SlowDownCount   int
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Revision        int64
}
