package resources

import (
	"path"
	"strings"
	"time"
)

// IsManagedUploadObject reports whether metadata is the immutable record
// created by UploadResource for this exact object key. Management APIs can
// edit display metadata, but must not repoint an upload row at another object.
func IsManagedUploadObject(resource *Resource, objectKey string) bool {
	if resource == nil || objectKey == "" || resource.FilePath != objectKey {
		return false
	}
	name := path.Base(objectKey)
	objectID := strings.TrimSuffix(name, path.Ext(name))
	return resource.ID == objectID && resource.Name == objectKey
}

// PrivateReadPermission maps a stored object tag to the business permission
// required from a non-uploader. Unknown private tags deliberately remain on
// the narrow generic resources:read grant.
func PrivateReadPermission(tag string) string {
	normalized := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case normalized == "avatar" || normalized == "passport-photo" || normalized == "face" ||
		strings.HasPrefix(normalized, "id-card-") ||
		strings.HasPrefix(normalized, "driver-license-"):
		return "users"
	case normalized == "product" || strings.HasPrefix(normalized, "product-"):
		return "products"
	case normalized == "ticket" || strings.HasPrefix(normalized, "ticket-"):
		return "tickets"
	default:
		return "resources"
	}
}

// ReadPermissionClass prevents a resources/write PATCH from moving an upload
// between differently authorized business domains. Branding is its own class
// because anonymous display additionally requires an exact branding reference.
func ReadPermissionClass(tag string) string {
	if IsPublicBrandingTag(tag) {
		return "public-brand"
	}
	return PrivateReadPermission(tag)
}

// IsUploadObjectLocation is a conservative guard for generated local/object
// storage keys. It does not validate UUIDs; it only identifies the namespace
// whose metadata must not be repointed by generic resource management.
func IsUploadObjectLocation(filePath string) bool {
	filePath = strings.TrimSpace(filePath)
	return strings.HasPrefix(filePath, "organizations/") && strings.Contains(filePath, "/uploads/")
}

// IsSensitiveReadTag marks business documents whose successful read must leave
// an audit trail. Branding and ordinary product imagery are intentionally not
// included: they can be loaded repeatedly by public pages and do not represent
// the same identity/ticket evidence risk.
func IsSensitiveReadTag(tag string) bool {
	normalized := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case normalized == "passport-photo" || normalized == "face" || normalized == "ticket",
		strings.HasPrefix(normalized, "id-card-"),
		strings.HasPrefix(normalized, "driver-license-"),
		strings.HasPrefix(normalized, "ticket-"):
		return true
	default:
		return false
	}
}

// IsPublicBrandingTag reports whether a resource category may participate in
// pre-login branding display. A true result is necessary but not sufficient:
// the exact object must also be referenced by the organization/application
// branding projection (Resource.PubliclyReferenced).
func IsPublicBrandingTag(tag string) bool {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "logo", "logo-dark", "favicon":
		return true
	default:
		return false
	}
}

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
