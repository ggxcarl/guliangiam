package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequirePlatformAdmin(t *testing.T) {
	cases := []struct {
		name       string
		ctx        context.Context
		wantStatus int
		wantNext   bool
	}{
		{
			name:       "missing session is denied",
			ctx:        context.Background(),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "ordinary user is denied",
			ctx:        WithSessionContext(context.Background(), SessionContext{PrincipalType: "user"}),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "super-admin tenant scope alone is denied",
			ctx:        tenantctx.WithTenantScope(context.Background(), "", "", tenantctx.TenantFilterSuperAdmin),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "platform admin is allowed",
			ctx:        WithSessionContext(context.Background(), SessionContext{PrincipalType: "platform_admin"}),
			wantStatus: http.StatusNoContent,
			wantNext:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nextCalls := 0
			handler := RequirePlatformAdmin(func(w http.ResponseWriter, _ *http.Request) {
				nextCalls++
				w.WriteHeader(http.StatusNoContent)
			})

			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/global/users", nil).WithContext(tc.ctx)
			handler(recorder, req)

			require.Equal(t, tc.wantStatus, recorder.Code)
			assert.Equal(t, tc.wantNext, nextCalls > 0)
			if !tc.wantNext {
				var body struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
				assert.Equal(t, "forbidden", body.Error.Code)
			}
		})
	}
}

func TestGlobalListOrganizationFilter(t *testing.T) {
	const sessionOrg = "22222222-2222-4222-8222-222222222222"
	baseSession := SessionContext{UserID: "admin", OrganizationID: sessionOrg, OrganizationSlug: "built-in", PrincipalType: "platform_admin"}
	tests := []struct {
		name     string
		ctx      context.Context
		wantOrg  string
		wantMode tenantctx.TenantFilterMode
		wantErr  bool
	}{
		{
			name: "all scope lists across tenants",
			ctx: scopeauthorizer.WithAdminScope(
				WithSessionContext(context.Background(), baseSession),
				scopeauthorizer.AdminScope{Class: scopeauthorizer.AdminScopeClassAll},
			),
			wantOrg: "",
		},
		{
			name: "targeted scope stays in session organization",
			ctx: scopeauthorizer.WithAdminScope(
				WithSessionContext(context.Background(), baseSession),
				scopeauthorizer.AdminScope{Class: scopeauthorizer.AdminScopeClassTargeted},
			),
			wantOrg: sessionOrg, wantMode: tenantctx.TenantFilterStrict,
		},
		{
			name: "explicit authorized target uses that exact organization",
			ctx: scopeauthorizer.WithAuthorizedTargetTenant(
				scopeauthorizer.WithAdminScope(
					WithSessionContext(context.Background(), baseSession),
					scopeauthorizer.AdminScope{Class: scopeauthorizer.AdminScopeClassTargeted, TargetTenants: []uuid.UUID{uuid.MustParse("44444444-4444-4444-8444-444444444444")}},
				), uuid.MustParse("44444444-4444-4444-8444-444444444444"),
			),
			wantOrg: "44444444-4444-4444-8444-444444444444", wantMode: tenantctx.TenantFilterCross,
		},
		{
			name: "authorized target outside resolved scope is ignored",
			ctx: scopeauthorizer.WithAuthorizedTargetTenant(
				scopeauthorizer.WithAdminScope(
					WithSessionContext(context.Background(), baseSession),
					scopeauthorizer.AdminScope{Class: scopeauthorizer.AdminScopeClassTargeted},
				), uuid.MustParse("44444444-4444-4444-8444-444444444444"),
			),
			wantOrg: sessionOrg, wantMode: tenantctx.TenantFilterStrict,
		},
		{
			name: "none scope stays in session organization",
			ctx: scopeauthorizer.WithAdminScope(
				WithSessionContext(context.Background(), baseSession),
				scopeauthorizer.AdminScope{Class: scopeauthorizer.AdminScopeClassNone},
			),
			wantOrg: sessionOrg, wantMode: tenantctx.TenantFilterStrict,
		},
		{
			name: "unknown scope stays in session organization",
			ctx: scopeauthorizer.WithAdminScope(
				WithSessionContext(context.Background(), baseSession),
				scopeauthorizer.AdminScope{Class: scopeauthorizer.AdminScopeClassUnknown},
			),
			wantOrg: sessionOrg, wantMode: tenantctx.TenantFilterStrict,
		},
		{
			name:     "unclassified platform session fails closed to its own organization",
			ctx:      WithSessionContext(context.Background(), baseSession),
			wantOrg:  sessionOrg,
			wantMode: tenantctx.TenantFilterStrict,
		},
		{
			name: "explicit super admin execution context remains cross tenant",
			ctx: tenantctx.WithTenantScope(
				WithSessionContext(context.Background(), baseSession), "", "", tenantctx.TenantFilterSuperAdmin,
			),
			wantOrg: "",
		},
		{
			name: "scoped principal without organization is rejected rather than listing all",
			ctx: scopeauthorizer.WithAdminScope(
				WithSessionContext(context.Background(), SessionContext{PrincipalType: "platform_admin"}),
				scopeauthorizer.AdminScope{Class: scopeauthorizer.AdminScopeClassTargeted},
			),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/global/users?organizationId=forged", nil).WithContext(tt.ctx)
			ctx, org, err := GlobalListOrganizationFilter(req)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantOrg, org)
			scope := tenantctx.TenantScopeFromContext(ctx)
			if tt.wantOrg == "" {
				assert.NotEqual(t, tenantctx.TenantFilterStrict, scope.Mode)
				return
			}
			assert.Equal(t, tt.wantOrg, scope.OrganizationID)
			assert.Equal(t, tt.wantMode, scope.Mode)
		})
	}
}
