package resources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apprebac "github.com/guliangiam/guliangiam/internal/app/rebac"
	appresources "github.com/guliangiam/guliangiam/internal/app/resources"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	rebacdomain "github.com/guliangiam/guliangiam/internal/domain/rebac"
	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/stretchr/testify/require"
)

const (
	hardeningOrg      = "01900000-0000-7000-8000-000000000001"
	hardeningOtherOrg = "01900000-0000-7000-8000-000000000003"
	hardeningUser     = "01900000-0000-7000-8000-00000000000a"
)

var hardeningOtherObjectKey = "organizations/" + hardeningOrg + "/uploads/01900000-0000-7000-8000-000000000003.png"

type hardeningPathRepo struct {
	resource *domain.Resource
	lookups  int
}

func (r *hardeningPathRepo) GetByID(context.Context, string, string) (*domain.Resource, error) {
	return nil, apperrors.NewNotFound("resource not found")
}

func (r *hardeningPathRepo) GetByFilePath(_ context.Context, filePath, organizationID string) (*domain.Resource, error) {
	r.lookups++
	if r.resource == nil || r.resource.OrganizationID != organizationID || r.resource.FilePath != filePath {
		return nil, apperrors.NewNotFound("resource not found")
	}
	return r.resource, nil
}

func (r *hardeningPathRepo) List(context.Context, domain.ListQuery) ([]*domain.Resource, int64, error) {
	return nil, 0, nil
}
func (r *hardeningPathRepo) Create(context.Context, *domain.Resource) error { return nil }
func (r *hardeningPathRepo) Update(context.Context, *domain.Resource) error { return nil }
func (r *hardeningPathRepo) Delete(context.Context, string, string) error   { return nil }

type hardeningUOW struct {
	appuow.UnitOfWork
	repo domain.Repository
}

func (u *hardeningUOW) Resources() domain.Repository { return u.repo }
func (u *hardeningUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func newHardeningService(repo domain.Repository, data []byte) appresources.Service {
	return appresources.Service{
		Clock:        clock.SystemClock{},
		UUID:         platformuuid.V7Generator{},
		UOW:          &hardeningUOW{repo: repo},
		AuditRecords: &objectReadAuditRepo{},
		Storage:      objectReadStorage{data: data},
	}
}

func hardeningSessionRequest(method, target string, session *authtransport.SessionContext) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	if session != nil {
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), *session))
	}
	return req
}

func hardeningUserSession() authtransport.SessionContext {
	return authtransport.SessionContext{
		UserID: hardeningUser, Username: "bob",
		OrganizationID: hardeningOrg, OrganizationSlug: "acme",
	}
}

func TestUploadObjectRejectsNonUploadKeyShapes(t *testing.T) {
	for _, requestPath := range []string{
		"/uploads/" + strings.TrimSuffix(testObjectKey, ".png"),
		"/uploads/" + testObjectKey + ".",
		"/uploads/organizations/" + hardeningOrg + "/uploads/not-a-uuid.png",
		"/uploads/organizations/" + hardeningOrg + "/uploads/01900000-0000-7000-8000-000000000002",
		"/uploads/organizations/" + hardeningOrg + "/uploads/%2e%2e%2fsecret.png",
		"/uploads/organizations/" + hardeningOrg + "/uploads/..%5csecret.png",
		"/uploads/organizations%2f" + hardeningOrg + "%2fuploads%2f01900000-0000-7000-8000-000000000002.png",
	} {
		t.Run(requestPath, func(t *testing.T) {
			_, ok := cleanUploadObjectKey(requestPath)
			require.False(t, ok)
		})
	}
}

func TestUploadDirectoriesAndMissingMetadataNeverExposeIndex(t *testing.T) {
	repo := &hardeningPathRepo{}
	handler := ServeUploadedObject(newHardeningService(repo, []byte("must-not-leak")), ObjectReadAuthorizer{})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, target := range []string{
			"/uploads/",
			"/uploads/organizations/",
			"/uploads/organizations/" + hardeningOrg + "/",
			"/uploads/organizations/" + hardeningOrg + "/uploads/",
			"/uploads/organizations/" + hardeningOrg + "/uploads/" + hardeningOtherObjectKey,
		} {
			rec := httptest.NewRecorder()
			handler(rec, hardeningSessionRequest(method, target, nil))
			require.Equal(t, http.StatusNotFound, rec.Code, "%s %s", method, target)
			require.NotContains(t, rec.Body.String(), "Index of")
			require.NotContains(t, rec.Body.String(), "must-not-leak")
			require.NotContains(t, rec.Body.String(), "<html")
		}
	}
}

func TestAnonymousPublicReferenceCannotExposePrivateTag(t *testing.T) {
	repo := &hardeningPathRepo{resource: &domain.Resource{
		ID: "01900000-0000-7000-8000-000000000002", Name: testObjectKey, OrganizationID: hardeningOrg,
		FilePath: testObjectKey, Tag: "id-card-front", MimeType: "image/png",
		// Even a broken/over-broad repository projection must not make a
		// non-brand tag anonymously readable.
		PubliclyReferenced: true,
	}}
	handler := ServeUploadedObject(newHardeningService(repo, []byte("identity-document")), ObjectReadAuthorizer{})
	rec := httptest.NewRecorder()
	handler(rec, hardeningSessionRequest(http.MethodGet, "/uploads/"+testObjectKey, nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.NotContains(t, rec.Body.String(), "identity-document")
}

func TestPublicBrandDoesNotExposeAnotherObjectInSameDirectory(t *testing.T) {
	repo := &hardeningPathRepo{resource: &domain.Resource{
		ID: "01900000-0000-7000-8000-000000000002", Name: testObjectKey, OrganizationID: hardeningOrg,
		FilePath: testObjectKey, Tag: "logo", MimeType: "image/png", PubliclyReferenced: true,
	}}
	handler := ServeUploadedObject(newHardeningService(repo, []byte("brand")), ObjectReadAuthorizer{})
	rec := httptest.NewRecorder()
	handler(rec, hardeningSessionRequest(http.MethodGet, "/uploads/"+hardeningOtherObjectKey, nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.NotContains(t, rec.Body.String(), "brand")
}

func TestPrivateObjectTagPermissionMatrix(t *testing.T) {
	for _, tc := range []struct {
		name       string
		tag        string
		permission string
		allowed    bool
	}{
		{name: "avatar users", tag: "avatar", permission: "users", allowed: true},
		{name: "id card prefix users", tag: "id-card-extra", permission: "users", allowed: true},
		{name: "driver license prefix users", tag: "driver-license-extra", permission: "users", allowed: true},
		{name: "product products", tag: "product", permission: "products", allowed: true},
		{name: "ticket attachment tickets", tag: "ticket-attachment", permission: "tickets", allowed: true},
		{name: "unknown resources", tag: "future-private", permission: "resources", allowed: true},
		{name: "missing grant forbidden", tag: "product", permission: "products", allowed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &hardeningPathRepo{resource: &domain.Resource{
				ID: "01900000-0000-7000-8000-000000000002", Name: testObjectKey,
				OrganizationID: hardeningOrg, CreatedBy: hardeningOtherOrg,
				FilePath: testObjectKey, Tag: tc.tag, MimeType: "image/png",
			}}
			allowedObject := ""
			if tc.allowed {
				allowedObject = tc.permission
			}
			pdp := &objectReadPDP{allowedObject: allowedObject}
			handler := ServeUploadedObject(newHardeningService(repo, []byte("private")), ObjectReadAuthorizer{
				Casbin: pdp, ReBAC: apprebac.NewEngine(nil), Namespaces: objectReadNamespaces{},
			})
			rec := httptest.NewRecorder()
			handler(rec, hardeningSessionRequest(http.MethodGet, "/uploads/"+testObjectKey, ptrSession(hardeningUserSession())))
			require.Equal(t, tc.permission, pdp.gotObject)
			if tc.allowed {
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			} else {
				require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
				require.NotContains(t, rec.Body.String(), "private")
			}
		})
	}
}

type hardeningNamespaces struct {
	org string
}

func (n *hardeningNamespaces) Resolve(_ context.Context, organizationID string) (string, error) {
	n.org = organizationID
	return "namespace-target", nil
}

type hardeningTupleStore struct {
	orgID string
}

func (s *hardeningTupleStore) FetchAllTuples(_ context.Context, organizationID, _, _ string) ([]*rebacdomain.Tuple, error) {
	s.orgID = organizationID
	return nil, nil
}
func (s *hardeningTupleStore) GetLatestZookie(context.Context, string, string) (string, error) {
	return "1", nil
}

func TestCrossTenantObjectReadUsesTargetOrganizationForReBAC(t *testing.T) {
	key := "organizations/" + hardeningOtherOrg + "/uploads/01900000-0000-7000-8000-000000000004.png"
	repo := &hardeningPathRepo{resource: &domain.Resource{
		ID: "01900000-0000-7000-8000-000000000004", Name: key,
		OrganizationID: hardeningOtherOrg, FilePath: key, Tag: "product", MimeType: "image/png",
	}}
	scope := &objectReadScope{allowed: true}
	namespaces := &hardeningNamespaces{}
	tuples := &hardeningTupleStore{}
	pdp := &objectReadPDP{allowedObject: "products"}
	handler := ServeUploadedObject(newHardeningService(repo, []byte("foreign-product")), ObjectReadAuthorizer{
		Casbin: pdp, ReBAC: apprebac.NewEngine(tuples), Namespaces: namespaces, ScopeAuthorizer: scope,
	})
	session := hardeningUserSession()
	req := hardeningSessionRequest(http.MethodGet, "/uploads/"+key, &session)
	rec := httptest.NewRecorder()
	handler(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	require.Equal(t, hardeningOtherOrg, scope.request.TargetTenant.String())
	require.Equal(t, hardeningOtherOrg, namespaces.org)
	require.Equal(t, hardeningOtherOrg, tuples.orgID)
	require.Equal(t, "products", pdp.gotObject)
}

func ptrSession(session authtransport.SessionContext) *authtransport.SessionContext { return &session }
