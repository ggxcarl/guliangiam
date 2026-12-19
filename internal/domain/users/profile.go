package users

import "strings"

type UserProfile struct {
	UserID          string
	DisplayName     string
	FirstName       string
	LastName        string
	AvatarURL       string
	Email           string
	EmailVerified   bool
	Phone           string
	PhoneVerified   bool
	CountryCode     string
	Region          string
	Location        string
	Birthday        string
	Gender          string
	Bio             string
	RealName        string
	IDCardType      string
	IDCard          string
	PassportNo      string
	DriverLicenseNo string
	// IDCardExpiry 为证件有效期（YYYY-MM-DD 文本，与 Birthday 同模式）。
	IDCardExpiry          string
	IssueCountry          string
	IssuingAuthority      string
	PassportPhotoURL      string
	DriverLicenseFrontURL string
	DriverLicenseBackURL  string
	Affiliation           string
	Properties            map[string]any
}

// ApplyProvisionedContacts replaces external directory contact values while
// preserving verification evidence only for an unchanged normalized address.
// A new email/phone has not completed this tenant's verification ceremony, so
// the previous address's verified bit must never transfer to it. Empty values
// clear the contact and its flag.
func (p *UserProfile) ApplyProvisionedContacts(email, phone string) {
	nextEmail := strings.TrimSpace(email)
	nextPhone := strings.TrimSpace(phone)
	if !strings.EqualFold(strings.TrimSpace(p.Email), nextEmail) {
		p.EmailVerified = false
	}
	if strings.TrimSpace(p.Phone) != nextPhone {
		p.PhoneVerified = false
	}
	p.Email = nextEmail
	p.Phone = nextPhone
}
