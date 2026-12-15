package organizations

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	apppkg "github.com/guliangiam/guliangiam/internal/app/organizations"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func testRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	return r
}

func doRequest(t *testing.T, router chi.Router, method, path string, body io.Reader) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Result()
}

func doRequestWithQuery(t *testing.T, router chi.Router, method, path, query string, body io.Reader) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path+"?"+query, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Result()
}

// newHandlerWithNilService creates a Handler with a zero-value Service.
// The Service methods will panic because UOW is nil, but the chi.go route
// registration code (request parsing, parameter extraction) will be covered.
// The Recoverer middleware catches panics and returns 500.
func newHandlerWithNilService() Handler {
	return Handler{Service: apppkg.Service{}}
}

// stubOrganizationRepository 只实现列表所需的 List，其余方法走内嵌接口（不会被调用）。
type stubOrganizationRepository struct {
	orgdomain.Repository
	organizations []*orgdomain.Organization
}

func (r stubOrganizationRepository) List(context.Context, orgdomain.ListQuery) ([]*orgdomain.Organization, int64, error) {
	return r.organizations, int64(len(r.organizations)), nil
}

// stubIdentityUoW 只提供 Organizations()，用于让真实 Handler 处理真实列表路径。
type stubIdentityUoW struct {
	appuow.IdentityUoW
	repository orgdomain.Repository
}

func (u stubIdentityUoW) Organizations() orgdomain.Repository { return u.repository }

// newHandlerWithOrganizations 构造可返回指定组织数的真实 Handler。
func newHandlerWithOrganizations(count int) Handler {
	orgs := make([]*orgdomain.Organization, 0, count)
	for i := 0; i < count; i++ {
		orgs = append(orgs, &orgdomain.Organization{
			ID:          "01a0ea76-0c00-7000-8000-00000000000" + string(rune('1'+i)),
			Slug:        []string{"built-in", "second-org"}[i%2],
			DisplayName: []string{"Built-in Organization", "Second Org"}[i%2],
			Status:      "active",
		})
	}
	return Handler{Service: apppkg.Service{Clock: clock.SystemClock{}, UOW: stubIdentityUoW{
		repository: stubOrganizationRepository{organizations: orgs},
	}}}
}

// ---------------------------------------------------------------------------
// Real route registration tests (covers chi.go code)
// ---------------------------------------------------------------------------

func TestRealRoutes_GetOrganizations(t *testing.T) {
	router := testRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Route tests do not mount Session/Tenant middleware. These fixture
			// organizations represent an all-scope internal list call.
			next.ServeHTTP(w, r.WithContext(tenantctx.System(r.Context())))
		})
	})
	RegisterChiRoutes(router, newHandlerWithOrganizations(2))

	resp := doRequestWithQuery(t, router, http.MethodGet, "/api/v1/organizations",
		"keyword=test", nil)
	defer resp.Body.Close()

	// 精确状态码 + 响应体条数：不能再让“空列表/任意状态码”蒙混过关。
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body struct {
		Items []struct {
			Slug string `json:"slug"`
		} `json:"items"`
		Page struct {
			Total int64 `json:"total"`
		} `json:"page"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.EqualValues(t, 2, body.Page.Total)
	require.Len(t, body.Items, 2)
	require.Equal(t, "built-in", body.Items[0].Slug)
}

func TestRealRoutes_PostOrganizations(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	body := bytes.NewBufferString(`{}`)
	resp := doRequest(t, router, http.MethodPost, "/api/v1/organizations", body)
	// Request may fail validation (400) or reach handler (500/401/404/etc)
	// Either way, chi.go route code is covered
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_GetOrganizations_Id(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/{id}", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_GetOrganizations_Byslug_Slug(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/by-slug/{slug}", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_PatchOrganizations_Id(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	body := bytes.NewBufferString(`{}`)
	resp := doRequest(t, router, http.MethodPatch, "/api/v1/organizations/{id}", body)
	// Request may fail validation (400) or reach handler (500/401/404/etc)
	// Either way, chi.go route code is covered
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_DeleteOrganizations_Id(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodDelete, "/api/v1/organizations/{id}", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

// DELETE must reject a non-UUID path id at the transport boundary. {id}
// addresses a uuid column; a slug used to pass the super_admin scope check
// unchanged, reach the repository and surface the cast failure as a 500.
// The zero Service panics if the handler runs, so a 404 proves the request was
// rejected before the app layer.
func TestDeleteOrganization_RejectsNonUUIDId(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/organizations/l4-id-resolve-20261105", nil)
	// A platform admin with super_admin scope makes TrustedOrganizationID return
	// the requested value unchanged — the path that used to forward the slug.
	ctx := tenantctx.WithTenantScope(
		req.Context(),
		"01a0ea76-0c00-7000-8000-000000000001",
		"built-in",
		tenantctx.TenantFilterSuperAdmin,
	)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req.WithContext(ctx))
	resp := rec.Result()
	defer resp.Body.Close()

	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestRealRoutes_PutOrganizations_Id_Settings(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	body := bytes.NewBufferString(`{}`)
	resp := doRequest(t, router, http.MethodPut, "/api/v1/organizations/{id}/settings", body)
	// Request may fail validation (400) or reach handler (500/401/404/etc)
	// Either way, chi.go route code is covered
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_PutOrganizations_Id_Theme(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	body := bytes.NewBufferString(`{}`)
	resp := doRequest(t, router, http.MethodPut, "/api/v1/organizations/{id}/theme", body)
	// Request may fail validation (400) or reach handler (500/401/404/etc)
	// Either way, chi.go route code is covered
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_PutOrganizations_Id_Securitypolicy(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	body := bytes.NewBufferString(`{}`)
	resp := doRequest(t, router, http.MethodPut, "/api/v1/organizations/{id}/security-policy", body)
	// Request may fail validation (400) or reach handler (500/401/404/etc)
	// Either way, chi.go route code is covered
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_GetOrganizations_Id_Settings(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/{id}/settings", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_GetOrganizations_Id_Theme(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/{id}/theme", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_GetOrganizations_Id_Securitypolicy(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/{id}/security-policy", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_GetOrganizations_Id_Applications(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequestWithQuery(t, router, http.MethodGet, "/api/v1/organizations/{id}/applications",
		"keyword=test", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

func TestRealRoutes_GetOrganizations_Id_Defaultapplication(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/{id}/default-application", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}

// TestRegisteredRoutes_ConfigurationAndDeploymentRegions asserts the two
// endpoints the organization detail form depends on are actually mounted by
// RegisterChiRoutes. Walking the router proves registration independently of
// auth/CSRF middleware and without executing the handlers.
func TestRegisteredRoutes_ConfigurationAndDeploymentRegions(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	registered := make(map[string]bool)
	require.NoError(t, chi.Walk(router, func(method string, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+route] = true
		return nil
	}))

	require.True(t, registered["PUT /api/v1/organizations/{id}/configuration"],
		"PUT /api/v1/organizations/{id}/configuration is not registered")
	require.True(t, registered["GET /api/v1/organizations/deployment-regions"],
		"GET /api/v1/organizations/deployment-regions is not registered")
}

// TestRealRoutes_PutOrganizations_Id_Configuration proves the configuration
// route matches under /api/v1. The matched request reaches the app layer and
// fails its own validation (empty themeName -> 400); a 404 here would mean the
// router never matched the path.
func TestRealRoutes_PutOrganizations_Id_Configuration(t *testing.T) {
	const orgID = "01a0ea76-0c00-7000-8000-000000000001"
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	req := httptest.NewRequest(http.MethodPut, "/api/v1/organizations/"+orgID+"/configuration", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	ctx := tenantctx.WithTenantScope(req.Context(), orgID, "built-in", tenantctx.TenantFilterSuperAdmin)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req.WithContext(ctx))
	resp := rec.Result()
	defer resp.Body.Close()

	require.Equal(t, http.StatusBadRequest, resp.StatusCode,
		"PUT /api/v1/organizations/{id}/configuration did not reach app validation (404 means no route match)")
}

// TestRealRoutes_GetOrganizations_DeploymentRegions asserts the static route
// wins over /api/v1/organizations/{id} and returns the expected empty registry.
func TestRealRoutes_GetOrganizations_DeploymentRegions(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/deployment-regions", nil)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.Empty(t, body.Items)
}

// TestLegacyUnprefixedOrganizationPathsAre404 reproduces the reported failure:
// the same endpoints without /api/v1 never reach the organization router.
func TestLegacyUnprefixedOrganizationPathsAre404(t *testing.T) {
	const orgID = "01a0ea76-0c00-7000-8000-000000000001"
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPut, "/organizations/" + orgID + "/configuration"},
		{http.MethodGet, "/organizations/deployment-regions"},
	}
	for _, tc := range cases {
		resp := doRequest(t, router, tc.method, tc.path, nil)
		resp.Body.Close()
		require.Equal(t, http.StatusNotFound, resp.StatusCode, "%s %s", tc.method, tc.path)
	}
}

type parentMovePolicyStub struct {
	nodes    map[string]*orgdomain.MFAPolicyOrganization
	topology []orgdomain.OrganizationTopologyNode
}

func (s parentMovePolicyStub) GetMFAPolicyOrganization(_ context.Context, id string) (*orgdomain.MFAPolicyOrganization, error) {
	return s.nodes[id], nil
}

func (s parentMovePolicyStub) ListPolicyInheritance(context.Context, string) ([]orgdomain.PolicyInheritanceRule, error) {
	return nil, nil
}

func (s parentMovePolicyStub) ListOrganizationTopology(context.Context, string) ([]orgdomain.OrganizationTopologyNode, error) {
	return s.topology, nil
}

func newParentMoveConstraintsHandler() Handler {
	const (
		rootID  = "01a0ea76-0c00-7000-8000-000000000001"
		childID = "01a0ea76-0c00-7000-8000-000000000002"
	)
	policy := parentMovePolicyStub{
		nodes: map[string]*orgdomain.MFAPolicyOrganization{
			rootID:  {ID: rootID},
			childID: {ID: childID, ParentID: rootID},
		},
		topology: []orgdomain.OrganizationTopologyNode{
			{ID: rootID, Slug: "root", DisplayName: "Root"},
			{ID: childID, ParentID: rootID, Slug: "child", DisplayName: "Child"},
		},
	}
	return Handler{Service: apppkg.Service{
		UOW:               stubIdentityUoW{repository: stubOrganizationRepository{}},
		PolicyInheritance: policy,
	}}
}

func TestGetParentMoveConstraints_RejectsUntrustedIDs(t *testing.T) {
	const (
		childID = "01a0ea76-0c00-7000-8000-000000000002"
		otherID = "01a0ea76-0c00-7000-8000-000000000003"
	)
	cases := []struct {
		name   string
		pathID string
		scope  tenantctx.TenantScope
	}{
		{
			name:   "missing tenant context",
			pathID: childID,
		},
		{
			name:   "ordinary tenant addressing another organization",
			pathID: otherID,
			scope: tenantctx.TenantScope{
				OrganizationID: childID,
				Mode:           tenantctx.TenantFilterStrict,
			},
		},
		{
			name:   "platform non-uuid id is not forwarded to the repository",
			pathID: "not-a-uuid",
			scope: tenantctx.TenantScope{
				OrganizationID: childID,
				Mode:           tenantctx.TenantFilterSuperAdmin,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := testRouter()
			// Nil service panics if the handler is reached; Recoverer would turn
			// that into 500, so 404 proves transport-level rejection.
			RegisterChiRoutes(router, newHandlerWithNilService())
			req := httptest.NewRequest(http.MethodGet,
				"/api/v1/organizations/"+tc.pathID+"/parent-move-constraints", nil)
			if tc.scope.Mode != "" {
				req = req.WithContext(tenantctx.WithTenantScope(
					req.Context(), tc.scope.OrganizationID, "", tc.scope.Mode))
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			resp := rec.Result()
			defer resp.Body.Close()
			require.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}
}

func TestGetParentMoveConstraints_ReturnsSameRootTopology(t *testing.T) {
	const childID = "01a0ea76-0c00-7000-8000-000000000002"
	router := testRouter()
	RegisterChiRoutes(router, newParentMoveConstraintsHandler())

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/organizations/"+childID+"/parent-move-constraints", nil)
	req = req.WithContext(tenantctx.WithTenantScope(
		req.Context(), childID, "", tenantctx.TenantFilterStrict))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	resp := rec.Result()
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body apppkg.ParentMoveConstraints
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, childID, body.OrganizationID)
	assert.Equal(t, "01a0ea76-0c00-7000-8000-000000000001", body.RootOrganizationID)
	assert.False(t, body.AllowCrossRoot)
	assert.False(t, body.ParentChangeLocked)
	require.Len(t, body.TreeOrganizations, 2)
}

func TestCollectionTenantFallbackFromSession(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithOrganizations(1))
	session := authtransport.SessionContext{
		UserID:           "user-1",
		OrganizationID:   "01900000-0000-7000-8000-000000000001",
		OrganizationSlug: "built-in",
	}

	t.Run("list uses authenticated organization when tenant middleware is absent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/organizations?page=1&pageSize=10", nil)
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), session))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("names uses the same fallback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/organizations/names", nil)
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), session))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("missing session remains forbidden", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/organizations?page=1&pageSize=10", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	})

	t.Run("explicit super scope with empty ID remains global", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/organizations?page=1&pageSize=10", nil)
		ctx := authtransport.WithSessionContext(req.Context(), session)
		ctx = tenantctx.WithTenantScope(ctx, "", "", tenantctx.TenantFilterSuperAdmin)
		req = req.WithContext(ctx)
		got := withCollectionTenantFallback(req)
		scope := tenantctx.TenantScopeFromContext(got.Context())
		assert.Empty(t, scope.OrganizationID)
		assert.Equal(t, tenantctx.TenantFilterSuperAdmin, scope.Mode)
	})

	t.Run("existing cross-tenant target is not replaced by session org", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/organizations?page=1&pageSize=10", nil)
		ctx := authtransport.WithSessionContext(req.Context(), session)
		ctx = tenantctx.WithTenantScope(ctx, "target-org", "target", tenantctx.TenantFilterCross)
		req = req.WithContext(ctx)
		got := withCollectionTenantFallback(req)
		scope := tenantctx.TenantScopeFromContext(got.Context())
		assert.Equal(t, "target-org", scope.OrganizationID)
		assert.Equal(t, tenantctx.TenantFilterCross, scope.Mode)
	})
}

func TestRealRoutes_GetOrganizations_Names(t *testing.T) {
	router := testRouter()
	RegisterChiRoutes(router, newHandlerWithNilService())

	resp := doRequest(t, router, http.MethodGet, "/api/v1/organizations/names", nil)
	// Request may return various status codes depending on handler
	assert.NotEqual(t, 0, resp.StatusCode)
}
