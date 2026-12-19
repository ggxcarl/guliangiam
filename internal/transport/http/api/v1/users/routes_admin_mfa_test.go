package users

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoutes_PlatformAdminTOTPRebind(t *testing.T) {
	definitions := Routes()
	found := make(map[string]route.Definition, len(definitions))
	for _, definition := range definitions {
		found[definition.OperationID] = definition
	}

	definition, ok := found["PostPlatformUserTOTPAdminRebind"]
	if !assert.True(t, ok, "missing route PostPlatformUserTOTPAdminRebind") {
		return
	}
	assert.Equal(t, "POST", definition.Method)
	assert.Equal(t, "/api/v1/platform/users/{id}/mfa/totp/admin-rebind", definition.Pattern)
	assert.Equal(t, "users:write", definition.Permission)
	assert.Equal(t, route.SurfaceManagement, definition.Surface)
	assert.Equal(t, 204, definition.SuccessStatus)
}

type rebindHTTPUserRepo struct {
	userdomain.Repository
	target      *userdomain.User
	updateCalls int
}

func (r *rebindHTTPUserRepo) GetByID(_ context.Context, id string) (*userdomain.User, error) {
	if r.target == nil || r.target.ID != id {
		return nil, apperrors.NewNotFound("user not found")
	}
	return r.target, nil
}

func (r *rebindHTTPUserRepo) Update(context.Context, *userdomain.User) error {
	r.updateCalls++
	return nil
}

func (r *rebindHTTPUserRepo) ReplaceMfaMethods(context.Context, string, []userdomain.UserMfaMethod) error {
	return nil
}

type rebindHTTPRecords struct {
	recordsdomain.Repository
	created []*recordsdomain.Record
}

func (r *rebindHTTPRecords) Search(context.Context, recordsdomain.SearchCriteria) ([]*recordsdomain.Record, int64, error) {
	return nil, 0, nil
}

func (r *rebindHTTPRecords) Create(_ context.Context, record *recordsdomain.Record) error {
	r.created = append(r.created, record)
	return nil
}

type rebindHTTPUOW struct {
	audituow.AuditUOW
	users   *rebindHTTPUserRepo
	records *rebindHTTPRecords
}

func (u *rebindHTTPUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *rebindHTTPUOW) Users() userdomain.Repository      { return u.users }
func (u *rebindHTTPUOW) Records() recordsdomain.Repository { return u.records }
func (u *rebindHTTPUOW) Organizations() orgdomain.Repository {
	return mfaPostOrgs{}
}
func (u *rebindHTTPUOW) Sessions() sessiondomain.Repository { return &mfaPostSessions{} }
func (u *rebindHTTPUOW) Tokens() tokendomain.Repository     { return &mfaPostTokens{} }

type rebindHTTPAuthorizer func(context.Context, scopeauthorizer.AuthorizationRequest) (scopeauthorizer.AuthorizationResult, error)

func (f rebindHTTPAuthorizer) Authorize(ctx context.Context, req scopeauthorizer.AuthorizationRequest) (scopeauthorizer.AuthorizationResult, error) {
	return f(ctx, req)
}

func TestAdminRebindRoute_UsesTrustedSessionScopeAndDeniesTarget(t *testing.T) {
	const (
		actorID    = "33333333-3333-4333-8333-333333333333"
		sourceOrg  = "22222222-2222-4222-8222-222222222222"
		targetOrg  = "44444444-4444-4444-8444-444444444444"
		targetUser = "11111111-1111-4111-8111-111111111111"
	)
	newRouter := func(t *testing.T, authorizer appusers.ScopeAuthorizer) (*chi.Mux, *rebindHTTPUserRepo, *rebindHTTPRecords) {
		t.Helper()
		usersRepo := &rebindHTTPUserRepo{target: &userdomain.User{
			ID: targetUser, OrganizationID: targetOrg, Username: "target", TotpSecret: "secret",
		}}
		recordsRepo := &rebindHTTPRecords{}
		uow := &rebindHTTPUOW{users: usersRepo, records: recordsRepo}
		router := chi.NewRouter()
		RegisterChiRoutes(router, Handler{Service: appusers.Service{
			Clock:           postByIDClock{},
			UOW:             uow,
			ScopeAuthorizer: authorizer,
		}})
		return router, usersRepo, recordsRepo
	}
	request := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost,
			"/api/v1/platform/users/"+targetUser+"/mfa/totp/admin-rebind?organizationId=55555555-5555-4555-8555-555555555555",
			strings.NewReader(`{"confirm":true,"reason":"device compromised"}`))
		req.Header.Set("Content-Type", "application/json")
		session := authtransport.SessionContext{
			UserID: actorID, OrganizationID: sourceOrg, Username: "admin", PrincipalType: "platform_admin",
		}
		return req.WithContext(authtransport.WithSessionContext(req.Context(), session))
	}

	t.Run("target outside active scope is forbidden without writes", func(t *testing.T) {
		var authorizationRequest scopeauthorizer.AuthorizationRequest
		router, usersRepo, recordsRepo := newRouter(t, rebindHTTPAuthorizer(func(_ context.Context, req scopeauthorizer.AuthorizationRequest) (scopeauthorizer.AuthorizationResult, error) {
			authorizationRequest = req
			return scopeauthorizer.AuthorizationResult{Allowed: false, Reason: "no active scope covering target tenant"}, nil
		}))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request())

		require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
		assert.Contains(t, recorder.Body.String(), `"code":"forbidden"`)
		assert.Equal(t, actorID, authorizationRequest.ActorID.String())
		assert.Equal(t, sourceOrg, authorizationRequest.SourceTenant.String(), "query/body organizationId must not replace the trusted session org")
		assert.Equal(t, targetOrg, authorizationRequest.TargetTenant.String(), "target must come from the persisted user row")
		assert.Zero(t, usersRepo.updateCalls)
		assert.Empty(t, recordsRepo.created)
	})

	t.Run("covered target keeps the existing success flow", func(t *testing.T) {
		router, usersRepo, recordsRepo := newRouter(t, rebindHTTPAuthorizer(func(context.Context, scopeauthorizer.AuthorizationRequest) (scopeauthorizer.AuthorizationResult, error) {
			return scopeauthorizer.AuthorizationResult{Allowed: true}, nil
		}))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request())

		require.Equal(t, http.StatusNoContent, recorder.Code, recorder.Body.String())
		assert.Equal(t, 1, usersRepo.updateCalls)
		assert.Len(t, recordsRepo.created, 1)
	})

	t.Run("non platform principal is rejected before decoding or authorization", func(t *testing.T) {
		router, usersRepo, _ := newRouter(t, rebindHTTPAuthorizer(func(context.Context, scopeauthorizer.AuthorizationRequest) (scopeauthorizer.AuthorizationResult, error) {
			t.Fatal("authorizer must not run for a tenant principal")
			return scopeauthorizer.AuthorizationResult{}, nil
		}))
		req := request()
		session, _ := authtransport.SessionContextFromContext(req.Context())
		session.PrincipalType = "user"
		req = req.WithContext(authtransport.WithSessionContext(req.Context(), session))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
		assert.Zero(t, usersRepo.updateCalls)
	})
}
