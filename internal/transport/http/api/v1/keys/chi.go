package keys

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
)

func RegisterChiRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/keys", func(w http.ResponseWriter, r *http.Request) {
		var keyType *string
		if v := r.URL.Query().Get("keyType"); v != "" {
			keyType = &v
		}
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request := ListKeysRequest{
			Page: route.QueryInt(r, "page", 1), PageSize: route.QueryInt(r, "pageSize", route.DefaultPageSize),
			OrganizationID: organizationID, Keyword: r.URL.Query().Get("keyword"),
			KeyType: keyType, IsEnabled: route.QueryOptionalBool(r, "isEnabled"),
		}
		response, err := handler.List(r.Context(), request)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Post("/api/v1/keys", func(w http.ResponseWriter, r *http.Request) {
		var request CreateKeyRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		organizationID, err := trustedOrgID(r, request.OrganizationID)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		request.OrganizationID = organizationID
		if err := handler.Create(r.Context(), request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusCreated, presenter.NewActionResponse("created", "resource created"))
	})

	router.Get("/api/v1/keys/{id}", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		response, err := handler.Get(r.Context(), organizationID, chi.URLParam(r, "id"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	// Export returns the full unmasked key material (public + private key)
	// for copy/download. Gated on the dedicated keys:export permission point
	// pinned in bootstrap/chi.go — never on plain keys:read — and audited via
	// the key.exported event. no-store keeps secrets out of browser caches.
	router.Get("/api/v1/keys/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		response, err := handler.Export(r.Context(), organizationID, chi.URLParam(r, "id"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	})

	router.Patch("/api/v1/keys/{id}", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		var request PatchKeyRequest
		if err := route.DecodeJSON(r, &request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		if err := handler.Patch(r.Context(), organizationID, chi.URLParam(r, "id"), request); err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("updated", "resource updated"))
	})

	router.Delete("/api/v1/keys/{id}", func(w http.ResponseWriter, r *http.Request) {
		organizationID, err := trustedOrgID(r, r.URL.Query().Get("organizationId"))
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		if err := handler.Delete(r.Context(), organizationID, chi.URLParam(r, "id")); err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, presenter.NewActionResponse("deleted", "resource deleted"))
	})
}

// RegisterGlobalChiRoutes registers cross-organization global listing routes.
// Every route is gated on the verified platform administrator principal.
func RegisterGlobalChiRoutes(router chi.Router, handler Handler) {
	router.Get("/api/v1/global/keys", authtransport.RequirePlatformAdmin(func(w http.ResponseWriter, r *http.Request) {
		ctx, organizationID, err := authtransport.GlobalListOrganizationFilter(r)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		var keyType *string
		if v := r.URL.Query().Get("keyType"); v != "" {
			keyType = &v
		}
		request := ListKeysRequest{
			Page: route.QueryInt(r, "page", 1), PageSize: route.QueryInt(r, "pageSize", route.DefaultPageSize),
			OrganizationID: organizationID, Keyword: r.URL.Query().Get("keyword"),
			KeyType: keyType, IsEnabled: route.QueryOptionalBool(r, "isEnabled"),
		}
		response, err := handler.List(ctx, request)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		route.WriteJSON(w, http.StatusOK, response)
	}))
}

// trustedOrgID resolves the tenant a request may act on. A caller-supplied
// organizationId is honoured only for platform administrators; otherwise the
// authenticated tenant scope wins. An empty result is a client error: on
// dialects without RLS an empty organization_id degrades to "all tenants".
// The /api/v1/global/keys route deliberately bypasses this helper: it is the
// explicit cross-organization admin listing.
func trustedOrgID(r *http.Request, requested string) (string, error) {
	orgID := authtransport.TrustedOrganizationID(r, requested)
	if orgID == "" {
		return "", apperrors.NewInvalidArgument("organizationId is required")
	}
	return orgID, nil
}
