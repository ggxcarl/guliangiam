package auth

import (
	"context"
	"net/http"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

// IsPlatformAdmin reports whether the verified session belongs to an active
// platform administrator. PrincipalType is resolved from platform_admins by
// scopeauthorizer.PrincipalTypeResolver during SessionContextMiddleware, so
// request input can never promote a caller here.
func IsPlatformAdmin(ctx context.Context) bool {
	session, ok := SessionContextFromContext(ctx)
	if !ok {
		return false
	}
	return session.PrincipalType == string(scopeauthorizer.PrincipalPlatformAdmin)
}

// RequirePlatformAdmin makes a handler fail closed unless the verified session
// is a platform administrator. It proves principal type only; cross-tenant
// listing still requires GlobalListOrganizationFilter and an all-scope or an
// explicitly authorized target. PostgreSQL RLS and MySQL therefore receive the
// same tenant boundary instead of relying on dialect-specific empty-filter
// semantics.
func RequirePlatformAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !IsPlatformAdmin(r.Context()) {
			route.WriteError(w, r, apperrors.NewForbidden("platform administrator privileges required"))
			return
		}
		next(w, r)
	}
}

// RequireAllScopePlatformAdmin guards instance-level platform administration
// surfaces. Unlike RequirePlatformAdmin, principal membership is not enough:
// the request-time AdminScope must be explicitly all. targeted/none/unknown
// and requests that bypassed scope classification are rejected fail-closed.
func RequireAllScopePlatformAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := SessionContextFromContext(r.Context())
		if !ok || strings.TrimSpace(session.UserID) == "" {
			route.WriteError(w, r, apperrors.NewUnauthorized("authentication required"))
			return
		}
		if session.PrincipalType != string(scopeauthorizer.PrincipalPlatformAdmin) {
			route.WriteError(w, r, apperrors.NewForbidden("platform administrator privileges required"))
			return
		}
		scope, classified := scopeauthorizer.AdminScopeFromContext(r.Context())
		if !classified || !scope.GrantsAllTenants() {
			route.WriteError(w, r, apperrors.NewForbidden("all-scope platform administrator required"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// GlobalListOrganizationFilter returns the only organization filter a
// /api/v1/global/* list may use. Empty string means cross-tenant listing and is
// returned only for a verified all-scope administrator or an already elevated
// system/super-admin execution context.
//
// The principal type alone is not a tenant grant: targeted/none/unknown
// administrators stay within their session organization. This mirrors the PG
// RLS behaviour and prevents MySQL repositories, where an empty organization
// filter means "all rows", from broadening the result set. The returned context
// keeps the tenant mode aligned with the filter so repository scoped reads and
// post-load assertions see the same boundary.
func GlobalListOrganizationFilter(r *http.Request) (context.Context, string, error) {
	ctx := r.Context()
	session, _ := SessionContextFromContext(ctx)
	scope := tenantctx.TenantScopeFromContext(ctx)
	elevated := scope.Mode == tenantctx.TenantFilterSuperAdmin || scope.Mode == tenantctx.TenantFilterSystem
	if adminScope, classified := scopeauthorizer.AdminScopeFromContext(ctx); classified {
		// An explicit request-time classification is authoritative. A stale
		// elevated mode must not turn targeted/none/unknown back into all-tenant.
		elevated = adminScope.GrantsAllTenants()
		if !elevated {
			if target, ok := scopeauthorizer.AuthorizedTargetTenantFromContext(ctx); ok && adminScope.Covers(target) {
				organizationID := target.String()
				return tenantctx.WithTenantScope(ctx, organizationID, "", tenantctx.TenantFilterCross), organizationID, nil
			}
		}
	}
	if elevated {
		if scope.Mode != tenantctx.TenantFilterSuperAdmin && scope.Mode != tenantctx.TenantFilterSystem {
			ctx = tenantctx.WithTenantScope(ctx, "", "", tenantctx.TenantFilterSuperAdmin)
		}
		return ctx, "", nil
	}
	organizationID := strings.TrimSpace(session.OrganizationID)
	if organizationID == "" {
		// TenantFilter resolves legacy sessions whose UUID claim is absent.
		organizationID = strings.TrimSpace(scope.OrganizationID)
	}
	if organizationID == "" {
		return ctx, "", apperrors.NewInvalidArgument("organizationId is required for a scoped global listing")
	}
	return tenantctx.WithTenantScope(ctx, organizationID, session.OrganizationSlug, tenantctx.TenantFilterStrict), organizationID, nil
}
