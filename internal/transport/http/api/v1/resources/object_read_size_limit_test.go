package resources

import (
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/stretchr/testify/require"
)

// An authorized owner requesting an object whose persisted size exceeds the
// shared upload/download object policy receives a deterministic 413 and no
// bytes, instead of the generic 404 used for missing/unreadable objects.
func TestServeUploadedObjectOversizeStoredObjectReturns413(t *testing.T) {
	t.Setenv("STORAGE_UPLOAD_MAX_BYTES", "1024")
	repo := &objectReadRepo{resource: &domain.Resource{
		OrganizationID: "01900000-0000-7000-8000-000000000001",
		CreatedBy:      "01900000-0000-7000-8000-000000000009",
		ID:             "01900000-0000-7000-8000-000000000002",
		Name:           testObjectKey,
		FilePath:       testObjectKey,
		Tag:            "avatar",
		MimeType:       "image/png",
		FileSize:       2048,
	}}
	service := newObjectReadTestService(repo, []byte("must-not-be-served"))
	handler := ServeUploadedObject(service, ObjectReadAuthorizer{})
	req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
	req = req.WithContext(authtransport.WithSessionContext(req.Context(), authtransport.SessionContext{
		UserID:         "01900000-0000-7000-8000-000000000009",
		Username:       "alice",
		OrganizationID: "01900000-0000-7000-8000-000000000001",
	}))
	rec := httptest.NewRecorder()
	handler(rec, req)
	require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
	require.NotContains(t, rec.Body.String(), "must-not-be-served")
}
