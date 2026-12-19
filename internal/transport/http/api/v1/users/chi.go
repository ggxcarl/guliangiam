package users

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

// RegisterChiRoutes registers both management and self-service routes for
// standalone/embedded routers. Production mounts the two groups on their
// respective faces via RegisterManagementChiRoutes and
// RegisterSelfServiceChiRoutes.
func RegisterChiRoutes(router chi.Router, handler Handler) {
	RegisterManagementChiRoutes(router, handler)
	RegisterSelfServiceChiRoutes(router, handler)
}

// RegisterManagementChiRoutes registers /api/v1/users/* management routes.
func RegisterManagementChiRoutes(router chi.Router, handler Handler) {
	registerCRUDRoutes(router, handler)
	registerCustomAttributeRoutes(router, handler)
	registerProfileRoutes(router, handler)
	registerMFARoutes(router, handler)
	registerRelationsRoutes(router, handler)
	registerAdminMFARoutes(router, handler)
	registerImportRoutes(router, handler)
	registerSessionsRoutes(router, handler)
	registerCollectionsRoutes(router, handler)
	registerContactVerificationRoutes(router, handler)
	registerIdentityDocumentRoutes(router, handler)
	registerFaceIDRoutes(router, handler)
}

// RegisterSelfServiceChiRoutes mounts session-bound /api/v1/auth/* user routes
// on the authentication face. They must not inherit management idempotency-key
// enforcement: browser auth clients intentionally omit that private header,
// and these operations already have their own one-time proof/revocation rules.
func RegisterSelfServiceChiRoutes(router chi.Router, handler Handler) {
	registerSelfServiceRoutes(router, handler)
}

// RegisterGlobalChiRoutes registers cross-organization user listing routes.
// Every route is gated on the verified platform administrator principal.
func RegisterGlobalChiRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/global/users", authtransport.RequirePlatformAdmin(func(w http.ResponseWriter, r *http.Request) {
		ctx, organizationID, err := authtransport.GlobalListOrganizationFilter(r)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		req := ListUsersRequest{
			Page:           route.QueryInt(r, "page", 1),
			PageSize:       route.QueryInt(r, "pageSize", route.DefaultPageSize),
			OrganizationID: organizationID,
			Keyword:        r.URL.Query().Get("keyword"),
		}
		resp, err := handler.List(ctx, req)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, resp)
	}))
}
