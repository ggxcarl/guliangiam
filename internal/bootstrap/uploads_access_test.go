package bootstrap

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	appresources "github.com/guliangiam/guliangiam/internal/app/resources"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

const (
	uploadsRouteOrg      = "01900000-0000-7000-8000-000000000001"
	uploadsRouteObjectID = "01900000-0000-7000-8000-000000000002"
)

type uploadsRouteRepo struct {
	resource *domain.Resource
}

func (r *uploadsRouteRepo) GetByID(context.Context, string, string) (*domain.Resource, error) {
	return nil, apperrors.NewNotFound("resource not found")
}
func (r *uploadsRouteRepo) GetByFilePath(_ context.Context, filePath, organizationID string) (*domain.Resource, error) {
	if r.resource == nil || r.resource.FilePath != filePath || r.resource.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("resource not found")
	}
	return r.resource, nil
}
func (r *uploadsRouteRepo) List(context.Context, domain.ListQuery) ([]*domain.Resource, int64, error) {
	return nil, 0, nil
}
func (r *uploadsRouteRepo) Create(context.Context, *domain.Resource) error { return nil }
func (r *uploadsRouteRepo) Update(context.Context, *domain.Resource) error { return nil }
func (r *uploadsRouteRepo) Delete(context.Context, string, string) error   { return nil }

type uploadsRouteUOW struct {
	appuow.UnitOfWork
	repo domain.Repository
}

func (u *uploadsRouteUOW) Resources() domain.Repository { return u.repo }
func (u *uploadsRouteUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

// uploadsRouteAuditRepo is only used if a future authenticated route test
// reaches the sensitive-read audit path; anonymous branding writes no record.
type uploadsRouteAuditRepo struct {
	domainrecords.Repository
}

func (uploadsRouteAuditRepo) Create(context.Context, *domainrecords.Record) error { return nil }

type uploadsRouteStorage struct{}

func (uploadsRouteStorage) Put(context.Context, string, []byte, string) error { return nil }
func (uploadsRouteStorage) Get(context.Context, string) ([]byte, error) {
	return []byte("route-private-bytes"), nil
}
func (uploadsRouteStorage) Delete(context.Context, string) error { return nil }
func (uploadsRouteStorage) List(context.Context, string) ([]domain.ObjectInfo, error) {
	return nil, nil
}
func (uploadsRouteStorage) GetURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}
func (uploadsRouteStorage) PutStream(context.Context, string, io.Reader, string) error { return nil }

func newUploadsPublicRouter(t *testing.T, resource *domain.Resource) chi.Router {
	t.Helper()
	base := t.TempDir()
	t.Setenv("STORAGE_LOCAL_BASE_DIR", base)
	require.NoError(t, os.MkdirAll(filepath.Join(base, "organizations", uploadsRouteOrg, "uploads"), 0o755))

	repo := &uploadsRouteRepo{resource: resource}
	service := appresources.Service{
		UOW:          &uploadsRouteUOW{repo: repo},
		AuditRecords: uploadsRouteAuditRepo{},
		Storage:      uploadsRouteStorage{},
	}
	runtime := &Runtime{Services: AppServices{ResourceService: service}}
	router := chi.NewRouter()
	RegisterPublicRoutes(router, runtime)
	return router
}

func TestUploadsPublicRoutesDoNotListDirectoriesOrServeUnknownObjects(t *testing.T) {
	router := newUploadsPublicRouter(t, nil)
	key := "organizations/" + uploadsRouteOrg + "/uploads/" + uploadsRouteObjectID + ".png"
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, target := range []string{
			"/uploads/",
			"/uploads/organizations/",
			"/uploads/organizations/" + uploadsRouteOrg + "/",
			"/uploads/organizations/" + uploadsRouteOrg + "/uploads/",
			"/uploads/" + key,
			"/uploads/" + strings.ReplaceAll(key, "/", "%2F"),
			"/uploads/" + key + "?x=1",
		} {
			req := httptest.NewRequest(method, target, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Contains(t, []int{http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden}, rec.Code,
				"%s %s: %d %s", method, target, rec.Code, rec.Body.String())
			require.NotContains(t, rec.Body.String(), "Index of")
			require.NotContains(t, rec.Body.String(), "route-private-bytes")
		}
	}
}

func TestUploadsPublicRouteAnonymousBrandGETAndHEAD(t *testing.T) {
	key := "organizations/" + uploadsRouteOrg + "/uploads/" + uploadsRouteObjectID + ".png"
	resource := &domain.Resource{
		ID: uploadsRouteObjectID, Name: key, OrganizationID: uploadsRouteOrg,
		FilePath: key, Tag: "logo", MimeType: "image/png", PubliclyReferenced: true,
	}
	router := newUploadsPublicRouter(t, resource)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		req := httptest.NewRequest(method, "/uploads/"+key, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", method, rec.Body.String())
		require.Equal(t, "image/png", rec.Header().Get("Content-Type"))
		if method == http.MethodGet {
			require.Equal(t, "route-private-bytes", rec.Body.String())
		} else {
			require.Empty(t, rec.Body.String())
		}
	}

	resource.PubliclyReferenced = false
	req := httptest.NewRequest(http.MethodGet, "/uploads/"+key, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.NotContains(t, rec.Body.String(), "route-private-bytes")
}
