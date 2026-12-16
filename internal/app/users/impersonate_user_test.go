package users

import (
	"context"
	"errors"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	scopeauth "github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const (
	impersonationCallerID    = "33333333-3333-4333-8333-333333333333"
	impersonationCallerOrgID = "22222222-2222-4222-8222-222222222222"
	impersonationTargetID    = "11111111-1111-4111-8111-111111111111"
	impersonationTargetOrgID = "44444444-4444-4444-8444-444444444444"
)

type impersonationAuthorizerFunc func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error)

func (f impersonationAuthorizerFunc) Authorize(ctx context.Context, req scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
	return f(ctx, req)
}

func allowImpersonation() impersonationAuthorizerFunc {
	return func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
		return scopeauth.AuthorizationResult{Allowed: true}, nil
	}
}

type impersonationAppsRepo struct {
	appdomain.Repository
	listFn func(context.Context, appdomain.ListQuery) ([]*appdomain.Application, int64, error)
}

func (r *impersonationAppsRepo) List(ctx context.Context, query appdomain.ListQuery) ([]*appdomain.Application, int64, error) {
	return r.listFn(ctx, query)
}

func TestImpersonateUser_Success(t *testing.T) {
	fixedNow := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	caller := &userdomain.User{
		ID: impersonationCallerID, OrganizationID: impersonationCallerOrgID, Username: "admin", IsAdmin: true,
	}
	target := &userdomain.User{
		ID: impersonationTargetID, OrganizationID: impersonationCallerOrgID, Username: "target-user",
		SignupApplicationID: "app-signup",
	}

	var createdToken *tokendomain.Token
	var authorizationRequest scopeauth.AuthorizationRequest
	userRepo := &mockUserRepo{
		getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return caller, nil
		},
		getByIDFn: func(_ context.Context, id string) (*userdomain.User, error) {
			if id == impersonationTargetID {
				return target, nil
			}
			return nil, apperrors.NewNotFound("not found")
		},
	}
	tokenRepo := &mockTokenRepo{
		createFn: func(_ context.Context, token *tokendomain.Token) error {
			createdToken = token
			return nil
		},
	}

	records := &fakeRecordsRepo{}
	outbox := &captureOutbox{}
	uow := &testUnitOfWork{users: userRepo, tokens: tokenRepo, records: records, outbox: outbox}
	svc := Service{
		Clock: fakeClock{fixedTime: fixedNow},
		UUID:  fakeUUIDGenerator{fixedID: "token-uuid"},
		UOW:   uow,
		ScopeAuthorizer: impersonationAuthorizerFunc(func(_ context.Context, req scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
			authorizationRequest = req
			return scopeauth.AuthorizationResult{Allowed: true}, nil
		}),
	}

	result, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Token == "" {
		t.Error("expected non-empty token value")
	}
	if createdToken == nil {
		t.Fatal("expected token to be created")
	}
	if createdToken.UserID != impersonationTargetID {
		t.Errorf("token UserID = %q, want %q", createdToken.UserID, impersonationTargetID)
	}
	if createdToken.TokenPrefix != "imp" {
		t.Errorf("token prefix = %q, want %q", createdToken.TokenPrefix, "imp")
	}
	if createdToken.Revision != 1 {
		t.Errorf("token Revision = %d, want 1", createdToken.Revision)
	}
	if authorizationRequest.ActorID.String() != impersonationCallerID ||
		authorizationRequest.ActorType != scopeauth.PrincipalPlatformAdmin ||
		authorizationRequest.SourceTenant.String() != impersonationCallerOrgID ||
		authorizationRequest.TargetTenant.String() != impersonationCallerOrgID ||
		authorizationRequest.ResourceType != "users" ||
		authorizationRequest.Action != "impersonate" ||
		authorizationRequest.RiskLevel != scopeauth.RiskCritical {
		t.Errorf("unexpected authorization request: %+v", authorizationRequest)
	}
	if createdToken.ApplicationID != "app-signup" {
		t.Errorf("token ApplicationID = %q, want %q", createdToken.ApplicationID, "app-signup")
	}
	requireSingleAudit(t, records, "user.impersonation.started", impersonationCallerID, "User", impersonationTargetID)
	audit := records.created[0]
	if audit.Metadata["tokenId"] != "token-uuid" ||
		audit.Metadata["targetUserId"] != impersonationTargetID ||
		audit.Metadata["impersonatedBy"] != impersonationCallerID ||
		audit.Metadata["sourceTenantId"] != impersonationCallerOrgID {
		t.Fatalf("impersonation audit metadata = %#v", audit.Metadata)
	}
	if len(outbox.events) != 1 || outbox.events[0].EventType != "token.created" {
		t.Fatalf("outbox events = %#v, want one token.created", outbox.events)
	}
}

func TestImpersonateUser_CallerNotAdmin(t *testing.T) {
	caller := &userdomain.User{
		ID: impersonationCallerID, OrganizationID: impersonationCallerOrgID, Username: "regular", IsAdmin: false,
	}
	userRepo := &mockUserRepo{
		getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return caller, nil
		},
	}

	uow := &testUnitOfWork{users: userRepo}
	svc := Service{Clock: clock.SystemClock{}, UOW: uow, ScopeAuthorizer: allowImpersonation()}

	_, err := svc.ImpersonateUser(context.Background(), "regular", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
	if err == nil {
		t.Error("expected error when caller is not admin")
	}
}

func TestImpersonateUser_CallerLookupFailure(t *testing.T) {
	repositoryError := apperrors.NewInternal("database unavailable")
	tests := []struct {
		name         string
		lookupErr    error
		wantCode     apperrors.Code
		wantPreserve bool
	}{
		{name: "not found is unauthorized", lookupErr: apperrors.NewNotFound("not found"), wantCode: apperrors.CodeUnauthorized},
		{name: "infrastructure error is preserved", lookupErr: repositoryError, wantCode: apperrors.CodeInternal, wantPreserve: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var createdToken *tokendomain.Token
			authorizationCalls := 0
			userRepo := &mockUserRepo{
				getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
					return nil, tt.lookupErr
				},
			}
			tokenRepo := &mockTokenRepo{
				createFn: func(_ context.Context, token *tokendomain.Token) error {
					createdToken = token
					return nil
				},
			}
			svc := Service{
				UOW: &testUnitOfWork{users: userRepo, tokens: tokenRepo},
				ScopeAuthorizer: impersonationAuthorizerFunc(func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
					authorizationCalls++
					return scopeauth.AuthorizationResult{Allowed: true}, nil
				}),
			}

			_, err := svc.ImpersonateUser(context.Background(), "ghost", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
			if err == nil {
				t.Fatal("expected caller lookup failure")
			}
			if got := apperrors.FromError(err).Code; got != tt.wantCode {
				t.Errorf("error code = %q, want %q", got, tt.wantCode)
			}
			if tt.wantPreserve && !errors.Is(err, repositoryError) {
				t.Errorf("error must preserve repository failure: %v", err)
			}
			if authorizationCalls != 0 {
				t.Errorf("authorizer calls = %d, want 0", authorizationCalls)
			}
			if createdToken != nil {
				t.Error("no token should be created after caller lookup failure")
			}
		})
	}
}

func TestImpersonateUser_TargetNotFound(t *testing.T) {
	caller := &userdomain.User{
		ID: impersonationCallerID, OrganizationID: impersonationCallerOrgID, Username: "admin", IsAdmin: true,
	}
	userRepo := &mockUserRepo{
		getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return caller, nil
		},
		getByIDFn: func(_ context.Context, _ string) (*userdomain.User, error) {
			return nil, apperrors.NewNotFound("not found")
		},
	}

	uow := &testUnitOfWork{users: userRepo}
	svc := Service{Clock: clock.SystemClock{}, UOW: uow, ScopeAuthorizer: allowImpersonation()}

	_, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, "nonexistent")
	if err == nil {
		t.Error("expected error when target user not found")
	}
}

func TestImpersonateUser_TokenCreateFailure(t *testing.T) {
	fixedNow := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	caller := &userdomain.User{
		ID: impersonationCallerID, OrganizationID: impersonationCallerOrgID, Username: "admin", IsAdmin: true,
	}
	target := &userdomain.User{
		ID: impersonationTargetID, OrganizationID: impersonationCallerOrgID, Username: "target-user",
		SignupApplicationID: "app-signup",
	}

	userRepo := &mockUserRepo{
		getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return caller, nil
		},
		getByIDFn: func(_ context.Context, id string) (*userdomain.User, error) {
			return target, nil
		},
	}
	tokenRepo := &mockTokenRepo{
		createFn: func(_ context.Context, _ *tokendomain.Token) error {
			return apperrors.NewInternal("db error")
		},
	}

	uow := &testUnitOfWork{users: userRepo, tokens: tokenRepo}
	svc := Service{
		Clock:           fakeClock{fixedTime: fixedNow},
		UUID:            fakeUUIDGenerator{fixedID: "token-uuid"},
		UOW:             uow,
		ScopeAuthorizer: allowImpersonation(),
	}

	_, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
	if err == nil {
		t.Error("expected error when token creation fails")
	}
}

func impersonationNoSignupAppFixture(apps *impersonationAppsRepo, createdToken **tokendomain.Token) Service {
	caller := &userdomain.User{
		ID: impersonationCallerID, OrganizationID: impersonationCallerOrgID, Username: "admin", IsAdmin: true,
	}
	target := &userdomain.User{
		ID: impersonationTargetID, OrganizationID: impersonationCallerOrgID, Username: "target-user",
	}
	userRepo := &mockUserRepo{
		getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return caller, nil
		},
		getByIDFn: func(_ context.Context, _ string) (*userdomain.User, error) {
			return target, nil
		},
	}
	tokenRepo := &mockTokenRepo{
		createFn: func(_ context.Context, token *tokendomain.Token) error {
			*createdToken = token
			return nil
		},
	}
	return Service{
		Clock:           fakeClock{fixedTime: time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)},
		UUID:            fakeUUIDGenerator{fixedID: "token-uuid"},
		UOW:             &testUnitOfWork{users: userRepo, tokens: tokenRepo, apps: apps},
		ScopeAuthorizer: allowImpersonation(),
	}
}

func TestImpersonateUser_FallbackToOrganizationApplication(t *testing.T) {
	var createdToken *tokendomain.Token
	var gotQuery appdomain.ListQuery
	apps := &impersonationAppsRepo{
		listFn: func(_ context.Context, query appdomain.ListQuery) ([]*appdomain.Application, int64, error) {
			gotQuery = query
			return []*appdomain.Application{{ID: "app-org-1", OrganizationID: impersonationCallerOrgID}}, 1, nil
		},
	}
	svc := impersonationNoSignupAppFixture(apps, &createdToken)

	result, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Token == "" {
		t.Error("expected non-empty token value")
	}
	if createdToken == nil || createdToken.ApplicationID != "app-org-1" {
		t.Fatalf("expected token bound to org application, got %+v", createdToken)
	}
	if gotQuery.OrganizationID != impersonationCallerOrgID {
		t.Errorf("fallback List OrganizationID = %q, want %q", gotQuery.OrganizationID, impersonationCallerOrgID)
	}
}

func TestImpersonateUser_NoApplicationRejected(t *testing.T) {
	var createdToken *tokendomain.Token
	apps := &impersonationAppsRepo{
		listFn: func(_ context.Context, _ appdomain.ListQuery) ([]*appdomain.Application, int64, error) {
			return nil, 0, nil
		},
	}
	svc := impersonationNoSignupAppFixture(apps, &createdToken)

	_, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
	if err == nil {
		t.Fatal("expected rejection when organization has no applications")
	}
	if apperrors.FromError(err).Code != apperrors.CodeInvalidArgument {
		t.Errorf("error code = %q, want %q", apperrors.FromError(err).Code, apperrors.CodeInvalidArgument)
	}
	if createdToken != nil {
		t.Error("no token should be created when application binding is missing")
	}
}

func impersonationAuthorizationFixture(createdToken **tokendomain.Token, callerID, callerOrgID, targetOrgID string) Service {
	caller := &userdomain.User{
		ID: callerID, OrganizationID: callerOrgID, Username: "admin", IsAdmin: true,
	}
	target := &userdomain.User{
		ID: impersonationTargetID, OrganizationID: targetOrgID, Username: "target-user",
		SignupApplicationID: "app-signup",
	}
	userRepo := &mockUserRepo{
		getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return caller, nil
		},
		getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return target, nil
		},
	}
	tokenRepo := &mockTokenRepo{
		createFn: func(_ context.Context, token *tokendomain.Token) error {
			*createdToken = token
			return nil
		},
	}
	return Service{
		Clock:           fakeClock{fixedTime: time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)},
		UUID:            fakeUUIDGenerator{fixedID: "token-uuid"},
		UOW:             &testUnitOfWork{users: userRepo, tokens: tokenRepo},
		ScopeAuthorizer: allowImpersonation(),
	}
}

func TestImpersonateUser_MissingScopeAuthorizerRejected(t *testing.T) {
	var createdToken *tokendomain.Token
	svc := impersonationAuthorizationFixture(&createdToken, impersonationCallerID, impersonationCallerOrgID, impersonationCallerOrgID)
	svc.ScopeAuthorizer = nil

	_, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
	if err == nil {
		t.Fatal("expected rejection when scope authorizer is missing")
	}
	if apperrors.FromError(err).Code != apperrors.CodeUnavailable {
		t.Errorf("error code = %q, want %q", apperrors.FromError(err).Code, apperrors.CodeUnavailable)
	}
	if createdToken != nil {
		t.Error("no token should be created without scope authorization")
	}
}

func TestImpersonateUser_MissingCallerIdentityRejected(t *testing.T) {
	tests := []struct {
		name           string
		username       string
		organizationID string
	}{
		{name: "username", organizationID: impersonationCallerOrgID},
		{name: "organization", username: "admin"},
		{name: "both"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var createdToken *tokendomain.Token
			svc := impersonationAuthorizationFixture(&createdToken, impersonationCallerID, impersonationCallerOrgID, impersonationCallerOrgID)

			_, err := svc.ImpersonateUser(context.Background(), tt.username, tt.organizationID, impersonationCallerOrgID, impersonationTargetID)
			if err == nil {
				t.Fatal("expected rejection when caller identity is incomplete")
			}
			if apperrors.FromError(err).Code != apperrors.CodeUnauthorized {
				t.Errorf("error code = %q, want %q", apperrors.FromError(err).Code, apperrors.CodeUnauthorized)
			}
			if createdToken != nil {
				t.Error("no token should be created without a caller identity")
			}
		})
	}
}

func TestImpersonateUser_InvalidCallerUUIDRejected(t *testing.T) {
	tests := []struct {
		name        string
		callerID    string
		callerOrgID string
	}{
		{name: "user", callerID: "not-a-uuid", callerOrgID: impersonationCallerOrgID},
		{name: "organization", callerID: impersonationCallerID, callerOrgID: "not-a-uuid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var createdToken *tokendomain.Token
			svc := impersonationAuthorizationFixture(&createdToken, tt.callerID, tt.callerOrgID, impersonationCallerOrgID)

			_, err := svc.ImpersonateUser(context.Background(), "admin", tt.callerOrgID, impersonationCallerOrgID, impersonationTargetID)
			if err == nil {
				t.Fatal("expected rejection when caller UUID is invalid")
			}
			if apperrors.FromError(err).Code != apperrors.CodeUnauthorized {
				t.Errorf("error code = %q, want %q", apperrors.FromError(err).Code, apperrors.CodeUnauthorized)
			}
			if createdToken != nil {
				t.Error("no token should be created with an invalid caller UUID")
			}
		})
	}
}

func TestImpersonateUser_InvalidTargetTenantUUIDRejected(t *testing.T) {
	for _, organizationID := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		t.Run(organizationID, func(t *testing.T) {
			var createdToken *tokendomain.Token
			callerLookupCalls := 0
			targetLookupCalls := 0
			authorizationCalls := 0
			userRepo := &mockUserRepo{
				getByUsernameFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
					callerLookupCalls++
					return &userdomain.User{
						ID: impersonationCallerID, OrganizationID: impersonationCallerOrgID, Username: "admin", IsAdmin: true,
					}, nil
				},
				getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
					targetLookupCalls++
					return &userdomain.User{ID: impersonationTargetID, OrganizationID: organizationID}, nil
				},
			}
			tokenRepo := &mockTokenRepo{
				createFn: func(_ context.Context, token *tokendomain.Token) error {
					createdToken = token
					return nil
				},
			}
			svc := Service{
				Clock: fakeClock{fixedTime: time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)},
				UUID:  fakeUUIDGenerator{fixedID: "token-uuid"},
				UOW:   &testUnitOfWork{users: userRepo, tokens: tokenRepo},
				ScopeAuthorizer: impersonationAuthorizerFunc(func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
					authorizationCalls++
					return scopeauth.AuthorizationResult{Allowed: true}, nil
				}),
			}

			_, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, organizationID, impersonationTargetID)
			if err == nil {
				t.Fatal("expected rejection when target tenant UUID is invalid")
			}
			if apperrors.FromError(err).Code != apperrors.CodeInvalidArgument {
				t.Errorf("error code = %q, want %q", apperrors.FromError(err).Code, apperrors.CodeInvalidArgument)
			}
			if callerLookupCalls != 0 || targetLookupCalls != 0 {
				t.Errorf("lookup calls = caller:%d target:%d, want 0/0", callerLookupCalls, targetLookupCalls)
			}
			if authorizationCalls != 0 {
				t.Errorf("authorizer calls = %d, want 0", authorizationCalls)
			}
			if createdToken != nil {
				t.Error("no token should be created with an invalid target tenant UUID")
			}
		})
	}
}

func TestImpersonateUser_AuthorizationFailureRejected(t *testing.T) {
	tests := []struct {
		name   string
		result scopeauth.AuthorizationResult
		err    error
	}{
		{name: "denied", result: scopeauth.AuthorizationResult{Allowed: false, Reason: "ticket required"}},
		{name: "error", err: apperrors.NewInternal("authorizer unavailable")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var createdToken *tokendomain.Token
			svc := impersonationAuthorizationFixture(&createdToken, impersonationCallerID, impersonationCallerOrgID, impersonationCallerOrgID)
			calls := 0
			svc.ScopeAuthorizer = impersonationAuthorizerFunc(func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
				calls++
				return tt.result, tt.err
			})

			_, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
			if err == nil {
				t.Fatal("expected authorization failure")
			}
			if calls != 1 {
				t.Errorf("authorizer calls = %d, want 1", calls)
			}
			if createdToken != nil {
				t.Error("no token should be created after authorization failure")
			}
		})
	}
}

type impersonationScopeUOW struct {
	*testUnitOfWork
	transactionScope tenantctx.TenantScope
}

func (u *impersonationScopeUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.transactionScope = tenantctx.TenantScopeFromContext(ctx)
	return fn(ctx, u)
}

func TestImpersonateUser_CrossTenantScopesCallerAndTargetSeparately(t *testing.T) {
	var createdToken *tokendomain.Token
	callerScope := tenantctx.TenantScope{OrganizationID: impersonationCallerOrgID, Mode: tenantctx.TenantFilterStrict}
	targetScope := tenantctx.TenantScope{OrganizationID: impersonationTargetOrgID, Mode: tenantctx.TenantFilterCross}
	userRepo := &mockUserRepo{
		getByUsernameFn: func(ctx context.Context, organizationID, username string) (*userdomain.User, error) {
			scope := tenantctx.TenantScopeFromContext(ctx)
			if scope != callerScope || organizationID != impersonationCallerOrgID || username != "admin" {
				return nil, apperrors.NewNotFound("caller hidden by tenant scope")
			}
			return &userdomain.User{ID: impersonationCallerID, OrganizationID: impersonationCallerOrgID, Username: "admin", IsAdmin: true}, nil
		},
		getByIDForOrganizationFn: func(ctx context.Context, id, organizationID string) (*userdomain.User, error) {
			if tenantctx.TenantScopeFromContext(ctx) != targetScope || id != impersonationTargetID || organizationID != impersonationTargetOrgID {
				return nil, apperrors.NewNotFound("target hidden by tenant scope")
			}
			return &userdomain.User{ID: impersonationTargetID, OrganizationID: impersonationTargetOrgID, Username: "target-user", SignupApplicationID: "app-signup"}, nil
		},
	}
	tokenRepo := &mockTokenRepo{
		createFn: func(ctx context.Context, token *tokendomain.Token) error {
			if tenantctx.TenantScopeFromContext(ctx) != targetScope {
				t.Errorf("token scope = %+v, want %+v", tenantctx.TenantScopeFromContext(ctx), targetScope)
			}
			createdToken = token
			return nil
		},
	}
	uow := &impersonationScopeUOW{testUnitOfWork: &testUnitOfWork{users: userRepo, tokens: tokenRepo}}
	svc := Service{
		Clock:           fakeClock{fixedTime: time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)},
		UUID:            fakeUUIDGenerator{fixedID: "token-uuid"},
		UOW:             uow,
		ScopeAuthorizer: allowImpersonation(),
	}
	ctx := tenantctx.WithTenantScope(context.Background(), impersonationTargetOrgID, "", tenantctx.TenantFilterCross)

	result, err := svc.ImpersonateUser(ctx, "admin", impersonationCallerOrgID, impersonationTargetOrgID, impersonationTargetID)
	if err != nil {
		t.Fatalf("cross-tenant impersonation failed: %v", err)
	}
	if result.Token == "" || createdToken == nil {
		t.Fatal("expected impersonation token to be created")
	}
	if uow.transactionScope != targetScope {
		t.Errorf("transaction scope = %+v, want %+v", uow.transactionScope, targetScope)
	}
}

func TestImpersonateUser_InvalidRepositoryTargetTenantRejected(t *testing.T) {
	for _, organizationID := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		t.Run(organizationID, func(t *testing.T) {
			var createdToken *tokendomain.Token
			authorizationCalls := 0
			svc := impersonationAuthorizationFixture(&createdToken, impersonationCallerID, impersonationCallerOrgID, organizationID)
			svc.ScopeAuthorizer = impersonationAuthorizerFunc(func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
				authorizationCalls++
				return scopeauth.AuthorizationResult{Allowed: true}, nil
			})

			_, err := svc.ImpersonateUser(context.Background(), "admin", impersonationCallerOrgID, impersonationCallerOrgID, impersonationTargetID)
			if err == nil {
				t.Fatal("expected invalid repository target tenant to be rejected")
			}
			if got := apperrors.FromError(err).Code; got != apperrors.CodeInvalidArgument {
				t.Errorf("error code = %q, want %q", got, apperrors.CodeInvalidArgument)
			}
			if authorizationCalls != 0 {
				t.Errorf("authorizer calls = %d, want 0", authorizationCalls)
			}
			if createdToken != nil {
				t.Error("no token should be created with an invalid repository target tenant")
			}
		})
	}
}
