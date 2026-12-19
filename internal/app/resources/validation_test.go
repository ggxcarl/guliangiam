package resources

import (
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/resources"

	"github.com/stretchr/testify/assert"
)

func TestValidateCreateResourceCommand(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		cmd := CreateResourceCommand{
			OrganizationID: "org-001",
			Name:           "logo",
			DisplayName:    "Logo",
		}
		assert.NoError(t, validateCreateResourceCommand(cmd))
	})

	t.Run("valid_with_type", func(t *testing.T) {
		cmd := CreateResourceCommand{
			OrganizationID: "org-001",
			Name:           "logo",
			DisplayName:    "Logo",
			Type:           "image",
		}
		assert.NoError(t, validateCreateResourceCommand(cmd))
	})

	t.Run("missing_organization_id", func(t *testing.T) {
		cmd := CreateResourceCommand{Name: "logo", DisplayName: "Logo"}
		assert.Error(t, validateCreateResourceCommand(cmd))
	})

	t.Run("missing_name", func(t *testing.T) {
		cmd := CreateResourceCommand{OrganizationID: "org-001", DisplayName: "Logo"}
		assert.Error(t, validateCreateResourceCommand(cmd))
	})

	t.Run("missing_display_name", func(t *testing.T) {
		cmd := CreateResourceCommand{OrganizationID: "org-001", Name: "logo"}
		assert.Error(t, validateCreateResourceCommand(cmd))
	})

	t.Run("invalid_type", func(t *testing.T) {
		cmd := CreateResourceCommand{
			OrganizationID: "org-001",
			Name:           "logo",
			DisplayName:    "Logo",
			Type:           "invalid",
		}
		assert.Error(t, validateCreateResourceCommand(cmd))
	})

	t.Run("managed upload path cannot be manually registered", func(t *testing.T) {
		cmd := CreateResourceCommand{
			OrganizationID: "org-001", Name: "private.png", DisplayName: "Private",
			FilePath: "organizations/org-001/uploads/object.png",
		}
		assert.Error(t, validateCreateResourceCommand(cmd))
	})

	t.Run("external resource path remains allowed", func(t *testing.T) {
		cmd := CreateResourceCommand{
			OrganizationID: "org-001", Name: "logo", DisplayName: "Logo",
			Tag: "logo", FilePath: "https://cdn.example.test/logo.png",
		}
		assert.NoError(t, validateCreateResourceCommand(cmd))
	})

	t.Run("all_valid_types", func(t *testing.T) {
		validTypes := []string{"image", "css", "js", "file", "video", "audio"}
		for _, typ := range validTypes {
			cmd := CreateResourceCommand{
				OrganizationID: "org-001",
				Name:           "res",
				DisplayName:    "Res",
				Type:           typ,
			}
			assert.NoError(t, validateCreateResourceCommand(cmd), "type: %s", typ)
		}
	})
}

func TestValidatePatchResourceCommand(t *testing.T) {
	t.Run("valid_all_nil", func(t *testing.T) {
		cmd := PatchResourceCommand{}
		assert.NoError(t, validatePatchResourceCommand(cmd))
	})

	t.Run("blank_display_name", func(t *testing.T) {
		blank := ""
		cmd := PatchResourceCommand{DisplayName: &blank}
		assert.Error(t, validatePatchResourceCommand(cmd))
	})

	t.Run("invalid_type", func(t *testing.T) {
		invalidType := "invalid"
		cmd := PatchResourceCommand{Type: &invalidType}
		assert.Error(t, validatePatchResourceCommand(cmd))
	})

	t.Run("valid_type", func(t *testing.T) {
		validType := "image"
		displayName := "Updated"
		cmd := PatchResourceCommand{Type: &validType, DisplayName: &displayName}
		assert.NoError(t, validatePatchResourceCommand(cmd))
	})
}

func TestValidateUploadMetadataMutation(t *testing.T) {
	const key = "organizations/01900000-0000-7000-8000-000000000001/uploads/01900000-0000-7000-8000-000000000002.png"
	resource := &domain.Resource{ID: "01900000-0000-7000-8000-000000000002", Name: key, FilePath: key, Tag: "id-card-front"}

	t.Run("managed path cannot be repointed", func(t *testing.T) {
		foreign := "organizations/01900000-0000-7000-8000-000000000003/uploads/01900000-0000-7000-8000-000000000004.png"
		cmd := PatchResourceCommand{FilePath: &foreign}
		assert.Error(t, validateUploadMetadataMutation(resource, cmd))
	})

	t.Run("private tag cannot become public brand", func(t *testing.T) {
		tag := "logo"
		cmd := PatchResourceCommand{Tag: &tag}
		assert.Error(t, validateUploadMetadataMutation(resource, cmd))
	})

	t.Run("brand display metadata remains editable", func(t *testing.T) {
		displayName := "Updated logo"
		tag := "logo-dark"
		branded := *resource
		branded.Tag = "logo"
		cmd := PatchResourceCommand{DisplayName: &displayName, Tag: &tag}
		assert.NoError(t, validateUploadMetadataMutation(&branded, cmd))
	})

	t.Run("unchanged path and private tag remain editable", func(t *testing.T) {
		tag := "id-card-back"
		pathValue := key
		cmd := PatchResourceCommand{FilePath: &pathValue, Tag: &tag}
		assert.NoError(t, validateUploadMetadataMutation(resource, cmd))
	})
}
