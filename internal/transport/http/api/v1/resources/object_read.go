package resources

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/google/uuid"
	apprebac "github.com/guliangiam/guliangiam/internal/app/rebac"
	appresources "github.com/guliangiam/guliangiam/internal/app/resources"
	platformconfig "github.com/guliangiam/guliangiam/internal/platform/config"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/guliangiam/guliangiam/internal/transport/http/route"
	"github.com/guliangiam/guliangiam/internal/transport/http/util"
)

// ObjectReadAuthorizer is the minimal PEP dependency used by /uploads/*.
// Production wiring supplies the same Casbin manager, ReBAC engine and
// namespace resolver as the management middleware.
type ObjectReadAuthorizer struct {
	Casbin          authtransport.AuthorizationPDP
	Privileged      authtransport.PrivilegedAuthorizationPDP
	ReBAC           *apprebac.Engine
	Namespaces      authtransport.NamespaceResolver
	ScopeAuthorizer scopeauthorizer.ScopeAuthorizer
}

// ServeUploadedObject serves one exact stored object. Directory listings and
// prefix access never reach a filesystem handler. Public access is limited by
// the repository-computed branding reference; private access requires a live
// session and either the uploader or resources/read (Casbin + ReBAC).
func ServeUploadedObject(service appresources.Service, authorizer ObjectReadAuthorizer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// EscapedPath preserves %2F/%5C for validation. r.URL.Path has already
		// been decoded and can turn an encoded separator into an apparently
		// ordinary segment before this security boundary sees it.
		objectKey, ok := cleanUploadObjectKey(r.URL.EscapedPath())
		if !ok {
			http.NotFound(w, r)
			return
		}

		session, authenticated := authtransport.SessionContextFromContext(r.Context())
		keyOrg, keyOrgOK := organizationFromObjectKey(objectKey)
		if !keyOrgOK {
			http.NotFound(w, r)
			return
		}
		if !authenticated || strings.TrimSpace(session.Username) == "" {
			// Public branding objects live in the organization encoded in the
			// trusted object-key prefix; this is a lookup key, not a tenant grant.
			ctx := tenantctx.WithTenantScope(r.Context(), keyOrg, "", tenantctx.TenantFilterOptional)
			descriptor, err := service.AuthorizePublicObjectRead(ctx, keyOrg, objectKey)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			writeObject(w, r, descriptor)
			return
		}

		orgID := strings.TrimSpace(session.OrganizationID)
		ctx := r.Context()
		crossTenant := false
		if keyOrg != orgID {
			allowed, err := authorizer.authorizeCrossTenant(ctx, session, orgID, keyOrg)
			if err != nil {
				route.WriteError(w, r, err)
				return
			}
			if !allowed {
				route.WriteError(w, r, apperrors.NewForbidden("cross-tenant object access denied"))
				return
			}
			orgID = keyOrg
			crossTenant = true
			ctx = tenantctx.WithTenantScope(ctx, orgID, "", tenantctx.TenantFilterCross)
		} else if scope := tenantctx.TenantScopeFromContext(ctx); scope.OrganizationID == "" {
			ctx = tenantctx.WithTenantScope(ctx, orgID, session.OrganizationSlug, tenantctx.TenantFilterOptional)
		}

		descriptor, err := service.AuthorizeObjectRead(ctx, orgID, objectKey)
		if err != nil {
			route.WriteError(w, r, err)
			return
		}
		// Verified uploader attribution is an object-level grant, not a
		// login-only bypass. Legacy rows without created_by never use it.
		// Everyone else must pass the closed tag-to-business-read map and
		// ReBAC override; generic resources/read cannot cover another domain.
		isOwner := descriptor.Resource.CreatedBy != "" && descriptor.Resource.CreatedBy == session.UserID
		grant := "owner"
		if !isOwner {
			grant = "business_read"
			permission := objectReadPermission(descriptor.Resource.Tag)
			allowed, err := authorizer.canReadResource(ctx, session, orgID, permission)
			if err != nil {
				route.WriteError(w, r, err)
				return
			}
			if !allowed {
				route.WriteError(w, r, apperrors.NewForbidden("insufficient permissions"))
				return
			}
		}
		meta := route.RequestMetadataFrom(ctx)
		if err := service.RecordSensitiveObjectRead(ctx, descriptor, appresources.ObjectReadAudit{
			ActorID: session.UserID, IP: util.ClientIP(r), UserAgent: r.UserAgent(),
			Surface: string(meta.Surface), RequestID: meta.RequestID, TraceID: meta.TraceID,
			Method: r.Method, Grant: grant, CrossTenant: crossTenant,
		}); err != nil {
			route.WriteError(w, r, err)
			return
		}
		writeObject(w, r, descriptor)
	}
}

func (a ObjectReadAuthorizer) authorizeCrossTenant(ctx context.Context, session authtransport.SessionContext, sourceOrg, targetOrg string) (bool, error) {
	if a.ScopeAuthorizer == nil {
		return false, apperrors.NewForbidden("cross-tenant object access denied")
	}
	actorID, _ := uuid.Parse(session.UserID)
	sourceID, _ := uuid.Parse(sourceOrg)
	targetID, err := uuid.Parse(targetOrg)
	if err != nil || actorID == uuid.Nil || sourceID == uuid.Nil {
		return false, apperrors.NewForbidden("cross-tenant object access denied")
	}
	result, err := a.ScopeAuthorizer.Authorize(ctx, scopeauthorizer.AuthorizationRequest{
		ActorID:      actorID,
		ActorType:    scopeauthorizer.PrincipalType(session.PrincipalType),
		SourceTenant: sourceID,
		TargetTenant: targetID,
		ResourceType: "resources",
		Action:       "read",
		RiskLevel:    scopeauthorizer.RiskLow,
	})
	if err != nil {
		return false, apperrors.NewUnavailable("cross-tenant authorization unavailable")
	}
	return result.Allowed, nil
}

func objectReadPermission(tag string) string {
	return appresources.ObjectReadPermission(tag)
}

func (a ObjectReadAuthorizer) canReadResource(ctx context.Context, session authtransport.SessionContext, targetOrg, object string) (bool, error) {
	if a.Casbin == nil {
		return false, apperrors.NewUnavailable("authorization engine not configured")
	}
	enforcerID, err := a.Casbin.ResolveEnforcerUUID(ctx, targetOrg)
	if err != nil {
		return false, apperrors.NewUnavailable("authorization engine unavailable")
	}
	model := authtransport.PrincipalModel(session.PrincipalType)
	var allowed bool
	if session.IsPrivileged {
		if a.Privileged == nil {
			return false, apperrors.NewUnavailable("authorization engine unavailable")
		}
		allowed, err = a.Privileged.EnforcePrivileged(ctx, enforcerID, model, session.LifecycleID,
			session.Username, session.OrganizationSlug, object, "read")
	} else {
		allowed, err = a.Casbin.Enforce(ctx, enforcerID, model,
			session.Username, session.OrganizationSlug, object, "read")
	}
	if err != nil {
		return false, apperrors.NewUnavailable("authorization engine unavailable")
	}
	if !allowed {
		return false, nil
	}
	if a.ReBAC == nil || a.Namespaces == nil {
		return false, apperrors.NewUnavailable("authorization engine unavailable")
	}
	nsUUID, err := a.Namespaces.Resolve(ctx, targetOrg)
	if err != nil {
		return false, apperrors.NewUnavailable("authorization engine unavailable")
	}
	if nsUUID == "" {
		return true, nil
	}
	decision, err := a.ReBAC.Check(ctx, apprebac.CheckRequest{
		// Relation rows are keyed by organization UUID. After an authorized
		// cross-tenant scope check, evaluate the target tenant's graph, never
		// the source session slug/UUID.
		OrganizationID: targetOrg,
		NamespaceID:    nsUUID,
		Tuple: apprebac.TupleKey{
			Subject:  "user:" + session.Username,
			Relation: "read",
			Object:   object + ":*",
		},
		DepthLimit: 10,
	})
	if err != nil {
		return false, apperrors.NewUnavailable("authorization engine unavailable")
	}
	return decision.Allowed, nil
}

func writeObject(w http.ResponseWriter, r *http.Request, descriptor *appresources.ObjectDescriptor) {
	data, err := descriptor.ReadObjectBytes(r.Context())
	if err != nil {
		// Policy rejection (object larger than STORAGE_UPLOAD_MAX_BYTES) is a
		// deterministic 413 for an already-authorized read. Every other storage
		// failure stays a generic 404 so the read endpoint keeps its existing
		// non-disclosure behavior for missing/unreadable objects.
		var appErr *apperrors.Error
		if errors.As(err, &appErr) && appErr.Code == apperrors.CodeRequestEntityTooLarge {
			route.WriteError(w, r, err)
			return
		}
		http.NotFound(w, r)
		return
	}
	mimeType := descriptor.Resource.MimeType
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if platformconfig.IsAttachmentExtension(path.Ext(descriptor.Resource.FilePath)) ||
		platformconfig.IsActiveContentMimeType(mimeType) {
		name := path.Base(descriptor.Resource.FilePath)
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	// ServeContent provides the standard single/multi range, If-Range and
	// unsatisfiable-range semantics. Authorization and the sensitive-read
	// audit have already completed, so range parsing cannot become an
	// unauthenticated metadata oracle. Objects are still read through the
	// storage provider boundary; streaming storage remains an infra follow-up.
	modTime := descriptor.Resource.UpdatedAt
	if modTime.IsZero() {
		modTime = descriptor.Resource.CreatedAt
	}
	http.ServeContent(w, r, path.Base(descriptor.Resource.FilePath), modTime, bytes.NewReader(data))
}

func cleanUploadObjectKey(requestPath string) (string, bool) {
	escaped := strings.TrimPrefix(requestPath, "/uploads/")
	if escaped == "" || strings.Contains(escaped, "%") || strings.Contains(escaped, "\\") || strings.Contains(escaped, "\x00") {
		return "", false
	}
	// A generated upload key contains only UUIDs and a lowercase extension, so
	// any percent escape is unnecessary. Rejecting the whole class blocks
	// encoded separators, NUL and double-encoding before path normalization.
	decoded := escaped
	clean := path.Clean(decoded)
	if clean == "." || clean != decoded || strings.HasPrefix(clean, "../") || !strings.HasPrefix(clean, "organizations/") {
		return "", false
	}
	parts := strings.Split(clean, "/")
	if len(parts) != 4 || parts[0] != "organizations" || parts[2] != "uploads" || parts[3] == "" {
		return "", false
	}
	if !canonicalUploadUUID(parts[1]) {
		return "", false
	}
	extension := path.Ext(parts[3])
	if extension == "" || extension == "." {
		return "", false
	}
	objectID := strings.TrimSuffix(parts[3], extension)
	if !canonicalUploadUUID(objectID) {
		return "", false
	}
	return clean, true
}

func canonicalUploadUUID(value string) bool {
	parsed, err := uuid.Parse(value)
	return err == nil && parsed.String() == value
}

func organizationFromObjectKey(key string) (string, bool) {
	parts := strings.Split(key, "/")
	if len(parts) != 4 || parts[0] != "organizations" || parts[2] != "uploads" || !canonicalUploadUUID(parts[1]) {
		return "", false
	}
	return parts[1], true
}
