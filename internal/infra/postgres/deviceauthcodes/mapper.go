package deviceauthcodes

import (
	"database/sql"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
)

func nullStringValue(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

// nullableUUID maps the unverified state's empty IDs to SQL NULL; the columns
// are nullable UUIDs and PostgreSQL rejects the empty string with 22P02.
func nullableUUID(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func toDomain(row deviceAuthCodeRow) *domain.DeviceAuthCode {
	return &domain.DeviceAuthCode{
		ID:              row.ID,
		DeviceCode:      row.DeviceCode,
		UserCode:        row.UserCode,
		ClientID:        row.ClientID,
		Scope:           row.Scope,
		ExpiresAt:       row.ExpiresAt,
		PollIntervalSec: row.PollIntervalSec,
		Verified:        row.Verified,
		VerifiedAt:      row.VerifiedAt,
		UserID:          nullStringValue(row.UserID),
		Username:        row.Username,
		OrganizationID:  nullStringValue(row.OrganizationID),
		LastPolledAt:    row.LastPolledAt,
		SlowDownCount:   row.SlowDownCount,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
		Revision:        row.Revision,
	}
}
