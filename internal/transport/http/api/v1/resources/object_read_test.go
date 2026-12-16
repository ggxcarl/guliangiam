package resources

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apprebac "github.com/guliangiam/guliangiam/internal/app/rebac"
	appresources "github.com/guliangiam/guliangiam/internal/app/resources"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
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

type objectReadAuditRepo struct {
	domainrecords.Repository
	records   []*domainrecords.Record
	createErr error
}

func (r *objectReadAuditRepo) Create(_ context.Context, record *domainrecords.Record) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.records = append(r.records, record)
	return nil
}

func newObjectReadTestService(repo *objectReadRepo, data []byte) appresources.Service {
	return appresources.Service{
		Clock:        clock.SystemClock{},
		UUID:         platformuuid.V7Generator{},
		UOW:          &objectReadUOW{repo: repo},
		AuditRecords: &objectReadAuditRepo{},
		Storage:      objectReadStorage{data: data},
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
		ID:                 "01900000-0000-7000-8000-000000000002",
		Name:               testObjectKey,
		OrganizationID:     "01900000-0000-7000-8000-000000000001",
		FilePath:           testObjectKey,
		Tag:                "logo",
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

func TestServeUploadedObjectRanges(t *testing.T) {
	repo := &objectReadRepo{resource: &domain.Resource{
		OrganizationID: "01900000-0000-7000-8000-000000000001",
		CreatedBy:      "01900000-0000-7000-8000-000000000009",
		ID:             "01900000-0000-7000-8000-000000000002",
		Name:           testObjectKey, FilePath: testObjectKey,
		MimeType: "image/png",
	}}
	service := newObjectReadTestService(repo, []byte("0123456789"))
	handler := ServeUploadedObject(service, ObjectReadAuthorizer{})
	session := authtransport.SessionContext{
		UserID: "01900000-0000-7000-8000-000000000009", Username: "alice",
		OrganizationID: "01900000-0000-7000-8000-000000000001",
	}
	request := func(method, rangeHeader string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/uploads/"+testObjectKey, nil)
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), session))
		if rangeHeader != "" {
			req.Header.Set("Range", rangeHeader)
		}
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	rec := request(http.MethodGet, "bytes=2-5")
	require.Equal(t, http.StatusPartialContent, rec.Code)
	require.Equal(t, "2345", rec.Body.String())
	require.Equal(t, "bytes 2-5/10", rec.Header().Get("Content-Range"))
	require.Equal(t, "bytes", rec.Header().Get("Accept-Ranges"))
	require.Equal(t, "private, no-store", rec.Header().Get("Cache-Control"))

	rec = request(http.MethodHead, "bytes=-3")
	require.Equal(t, http.StatusPartialContent, rec.Code)
	require.Empty(t, rec.Body.String())
	require.Equal(t, "bytes 7-9/10", rec.Header().Get("Content-Range"))

	rec = request(http.MethodGet, "bytes=20-30")
	require.Equal(t, http.StatusRequestedRangeNotSatisfiable, rec.Code)
	require.Equal(t, "bytes */10", rec.Header().Get("Content-Range"))
	require.NotContains(t, rec.Body.String(), "0123456789")

	rec = request(http.MethodGet, "bytes=0-1,4-5")
	require.Equal(t, http.StatusPartialContent, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Type"), "multipart/byteranges")
	require.Contains(t, rec.Body.String(), "01")
	require.Contains(t, rec.Body.String(), "45")
}

func TestServeUploadedObjectOwnerDoesNotNeedResourcePermission(t *testing.T) {
	repo := &objectReadRepo{resource: &domain.Resource{
		OrganizationID: "01900000-0000-7000-8000-000000000001",
		CreatedBy:      "01900000-0000-7000-8000-000000000009",
		ID:             "01900000-0000-7000-8000-000000000002",
		Name:           testObjectKey,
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

type objectReadPDP struct {
	allowedObject string
	gotObject     string
}

func (p *objectReadPDP) ResolveEnforcerUUID(context.Context, string) (string, error) {
	return "enforcer-1", nil
}
func (p *objectReadPDP) Enforce(_ context.Context, _ string, _ string, rvals ...interface{}) (bool, error) {
	if len(rvals) >= 4 {
		p.gotObject, _ = rvals[2].(string)
	}
	return p.gotObject == p.allowedObject, nil
}

type objectReadNamespaces struct{}

func (objectReadNamespaces) Resolve(context.Context, string) (string, error) { return "", nil }

func TestServeUploadedObjectSensitiveReadAuditedBeforeBytes(t *testing.T) {
	newHandler := func(t *testing.T, audit *objectReadAuditRepo) (http.HandlerFunc, *objectReadRepo) {
		t.Helper()
		repo := &objectReadRepo{resource: &domain.Resource{
			OrganizationID: "01900000-0000-7000-8000-000000000001",
			CreatedBy:      "01900000-0000-7000-8000-000000000009",
			ID:             "01900000-0000-7000-8000-000000000002",
			Name:           testObjectKey, FilePath: testObjectKey,
			Tag: "id-card-front", MimeType: "image/png",
		}}
		service := newObjectReadTestService(repo, []byte("identity-bytes"))
		service.AuditRecords = audit
		return ServeUploadedObject(service, ObjectReadAuthorizer{}), repo
	}
	session := authtransport.SessionContext{
		UserID: "01900000-0000-7000-8000-000000000009", Username: "alice",
		OrganizationID: "01900000-0000-7000-8000-000000000001",
	}

	t.Run("success records actor target grant and tag", func(t *testing.T) {
		audit := &objectReadAuditRepo{}
		handler, _ := newHandler(t, audit)
		req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), session))
		rec := httptest.NewRecorder()
		handler(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, audit.records, 1)
		record := audit.records[0]
		require.Equal(t, appresources.ResourceSensitiveReadAction, record.Action)
		require.Equal(t, session.UserID, record.ActorID)
		require.Equal(t, session.OrganizationID, record.OrganizationID)
		require.Equal(t, "01900000-0000-7000-8000-000000000002", record.ResourceID)
		require.Equal(t, "id-card-front", record.Metadata["tag"])
		require.Equal(t, "owner", record.Metadata["grant"])
		require.Equal(t, http.MethodGet, record.Metadata["method"])
	})

	t.Run("audit failure denies bytes", func(t *testing.T) {
		audit := &objectReadAuditRepo{createErr: errors.New("audit unavailable")}
		handler, _ := newHandler(t, audit)
		req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), session))
		rec := httptest.NewRecorder()
		handler(rec, req)
		require.GreaterOrEqual(t, rec.Code, 500)
		require.NotContains(t, rec.Body.String(), "identity-bytes")
	})
}

func TestServeUploadedObjectNonSensitiveReadDoesNotWriteAudit(t *testing.T) {
	repo := &objectReadRepo{resource: &domain.Resource{
		OrganizationID: "01900000-0000-7000-8000-000000000001",
		CreatedBy:      "01900000-0000-7000-8000-000000000009",
		ID:             "01900000-0000-7000-8000-000000000002",
		Name:           testObjectKey, FilePath: testObjectKey, Tag: "avatar", MimeType: "image/png",
	}}
	audit := &objectReadAuditRepo{}
	service := newObjectReadTestService(repo, []byte("avatar"))
	service.AuditRecords = audit
	handler := ServeUploadedObject(service, ObjectReadAuthorizer{})
	req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
	req = req.WithContext(authtransport.WithSessionContext(req.Context(), authtransport.SessionContext{
		UserID: "01900000-0000-7000-8000-000000000009", Username: "alice",
		OrganizationID: "01900000-0000-7000-8000-000000000001",
	}))
	rec := httptest.NewRecorder()
	handler(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, audit.records)
}

func TestServeUploadedObjectNonOwnerRequiresBusinessRead(t *testing.T) {
	for _, tc := range []struct {
		name          string
		tag           string
		allowedObject string
		wantStatus    int
		wantObject    string
	}{
		{name: "user document requires users read", tag: "id-card-front", allowedObject: "", wantStatus: http.StatusForbidden, wantObject: "users"},
		{name: "users read allows", tag: "id-card-front", allowedObject: "users", wantStatus: http.StatusOK, wantObject: "users"},
		{name: "ticket attachment requires tickets read", tag: "ticket", allowedObject: "tickets", wantStatus: http.StatusOK, wantObject: "tickets"},
		{name: "generic resources does not cover ticket", tag: "ticket", allowedObject: "resources", wantStatus: http.StatusForbidden, wantObject: "tickets"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &objectReadRepo{resource: &domain.Resource{
				OrganizationID: "01900000-0000-7000-8000-000000000001",
				CreatedBy:      "01900000-0000-7000-8000-000000000009",
				Tag:            tc.tag,
				ID:             "01900000-0000-7000-8000-000000000002",
				Name:           testObjectKey,
				FilePath:       testObjectKey,
				MimeType:       "image/png",
			}}
			pdp := &objectReadPDP{allowedObject: tc.allowedObject}
			handler := ServeUploadedObject(newObjectReadTestService(repo, []byte("document")), ObjectReadAuthorizer{
				Casbin: pdp, ReBAC: apprebac.NewEngine(nil), Namespaces: objectReadNamespaces{},
			})
			req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
			req = req.WithContext(authtransport.WithSessionContext(req.Context(), authtransport.SessionContext{
				UserID:         "01900000-0000-7000-8000-00000000000a",
				Username:       "bob",
				OrganizationID: "01900000-0000-7000-8000-000000000001",
			}))
			rec := httptest.NewRecorder()
			handler(rec, req)
			require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			require.Equal(t, tc.wantObject, pdp.gotObject)
			if tc.wantStatus == http.StatusForbidden {
				require.NotContains(t, rec.Body.String(), "document")
			}
		})
	}
}

type objectReadScope struct {
	allowed bool
	calls   int
	request scopeauthorizer.AuthorizationRequest
}

func (s *objectReadScope) Authorize(_ context.Context, req scopeauthorizer.AuthorizationRequest) (scopeauthorizer.AuthorizationResult, error) {
	s.calls++
	s.request = req
	return scopeauthorizer.AuthorizationResult{Allowed: s.allowed}, nil
}

func TestServeUploadedObjectCrossTenantRequiresScopeBeforeLookup(t *testing.T) {
	const sourceOrg = "01900000-0000-7000-8000-000000000003"
	repo := &objectReadRepo{resource: &domain.Resource{
		OrganizationID: "01900000-0000-7000-8000-000000000001",
		ID:             "01900000-0000-7000-8000-000000000002",
		Name:           testObjectKey,
		FilePath:       testObjectKey,
	}}
	scope := &objectReadScope{allowed: false}
	handler := ServeUploadedObject(newObjectReadTestService(repo, []byte("foreign")), ObjectReadAuthorizer{ScopeAuthorizer: scope})
	req := httptest.NewRequest(http.MethodGet, "/uploads/"+testObjectKey, nil)
	req = req.WithContext(authtransport.WithSessionContext(req.Context(), authtransport.SessionContext{
		UserID: "01900000-0000-7000-8000-00000000000a", Username: "bob",
		OrganizationID: sourceOrg, OrganizationSlug: "other",
	}))
	rec := httptest.NewRecorder()
	handler(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, 1, scope.calls)
	require.Equal(t, "resources", scope.request.ResourceType)
	require.Equal(t, "read", scope.request.Action)
	require.NotEqual(t, testObjectKey, "")
	require.Empty(t, repo.lastOrg, "resource lookup must not run before scope authorization")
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
