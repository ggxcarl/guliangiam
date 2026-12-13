package resources

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appresources "github.com/guliangiam/guliangiam/internal/app/resources"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/stretchr/testify/require"
	"time"
)

type objectReadRepo struct {
	resource *domain.Resource
	lastOrg  string
}

func (r *objectReadRepo) GetByID(context.Context, string, string) (*domain.Resource, error) {
	return nil, apperrors.NewNotFound("resource not found")
}
func (r *objectReadRepo) GetByFilePath(_ context.Context, _, organizationID string) (*domain.Resource, error) {
	r.lastOrg = organizationID
	if r.resource == nil || r.resource.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("resource not found")
	}
	return r.resource, nil
}
func (r *objectReadRepo) List(context.Context, domain.ListQuery) ([]*domain.Resource, int64, error) {
	return nil, 0, nil
}
func (r *objectReadRepo) Create(context.Context, *domain.Resource) error { return nil }
func (r *objectReadRepo) Update(context.Context, *domain.Resource) error { return nil }
func (r *objectReadRepo) Delete(context.Context, string, string) error   { return nil }

type objectReadUOW struct {
	appuow.UnitOfWork
	repo *objectReadRepo
}

func (u *objectReadUOW) Resources() domain.Repository { return u.repo }
func (u *objectReadUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

type objectReadStorage struct{ data []byte }

func (s objectReadStorage) Put(context.Context, string, []byte, string) error { return nil }
func (s objectReadStorage) Get(context.Context, string) ([]byte, error)       { return s.data, nil }
func (s objectReadStorage) Delete(context.Context, string) error              { return nil }
func (s objectReadStorage) List(context.Context, string) ([]domain.ObjectInfo, error) {
	return nil, nil
}
func (s objectReadStorage) GetURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}
func (s objectReadStorage) PutStream(context.Context, string, io.Reader, string) error { return nil }

const testObjectKey = "organizations/01900000-0000-7000-8000-000000000001/uploads/01900000-0000-7000-8000-000000000002.png"

func newObjectReadTestService(repo *objectReadRepo, data []byte) appresources.Service {
	return appresources.Service{
		UOW:     &objectReadUOW{repo: repo},
		Storage: objectReadStorage{data: data},
	}
}

func TestCleanUploadObjectKeyRejectsListingsAndTraversal(t *testing.T) {
	for _, path := range []string{
		"/uploads/",
		"/uploads/organizations/",
		"/uploads/organizations/01900000-0000-7000-8000-000000000001/",
		"/uploads/organizations/01900000-0000-7000-8000-000000000001/uploads/",
		"/uploads/organizations/01900000-0000-7000-8000-000000000001/uploads/../../etc/passwd",
		"/uploads/organizations/01900000-0000-7000-8000-000000000001/uploads/a.png/extra",
		"/uploads/not-organizations/x/uploads/a.png",
	} {
		_, ok := cleanUploadObjectKey(path)
		require.False(t, ok, path)
	}
	key, ok := cleanUploadObjectKey("/uploads/" + testObjectKey)
	require.True(t, ok)
	require.Equal(t, testObjectKey, key)
}

func TestServeUploadedObjectAnonymousOnlyPublicReference(t *testing.T) {
	repo := &objectReadRepo{resource: &domain.Resource{
		OrganizationID:     "01900000-0000-7000-8000-000000000001",
		FilePath:           testObjectKey,
		MimeType:           "image/png",
		PubliclyReferenced: false,
	}}
	service := newObjectReadTestService(repo, []byte("secret"))
	handler := ServeUploadedObject(service, ObjectReadAuthorizer{})

	req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
	rec := httptest.NewRecorder()
	handler(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.NotContains(t, rec.Body.String(), "secret")

	repo.resource.PubliclyReferenced = true
	rec = httptest.NewRecorder()
	handler(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "secret", rec.Body.String())
	require.Equal(t, "private, no-store", rec.Header().Get("Cache-Control"))
}

func TestServeUploadedObjectOwnerDoesNotNeedResourcePermission(t *testing.T) {
	repo := &objectReadRepo{resource: &domain.Resource{
		OrganizationID: "01900000-0000-7000-8000-000000000001",
		CreatedBy:      "01900000-0000-7000-8000-000000000009",
		FilePath:       testObjectKey,
		MimeType:       "image/png",
	}}
	service := newObjectReadTestService(repo, []byte("own"))
	handler := ServeUploadedObject(service, ObjectReadAuthorizer{})
	req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
	req = req.WithContext(authtransport.WithSessionContext(req.Context(), authtransport.SessionContext{
		UserID:         "01900000-0000-7000-8000-000000000009",
		Username:       "alice",
		OrganizationID: "01900000-0000-7000-8000-000000000001",
	}))
	rec := httptest.NewRecorder()
	handler(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "own", rec.Body.String())
}

func TestServeUploadedObjectPrivateAnonymousDoesNotReachStorage(t *testing.T) {
	repo := &objectReadRepo{}
	service := newObjectReadTestService(repo, []byte("must-not-leak"))
	handler := ServeUploadedObject(service, ObjectReadAuthorizer{})
	req := httptest.NewRequest(http.MethodHead, "/uploads/"+testObjectKey, nil)
	rec := httptest.NewRecorder()
	handler(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.True(t, strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain"))
}
