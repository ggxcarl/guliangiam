package resources

import "time"

type Resource struct {
	ID             string
	OrganizationID string
	CreatedBy      string
	ApplicationID  string
	Name           string
	DisplayName    string
	Type           string // image, css, js, file, video, audio
	Tag            string
	FilePath       string
	FileSize       int64
	MimeType       string
	// PubliclyReferenced is computed only by exact-key lookup: true only when
	// an organization/app branding field actually references this object and
	// its tag is eligible for anonymous pre-login display.
	PubliclyReferenced bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Revision           int64
}
