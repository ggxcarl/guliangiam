package users

import (
	"context"
	"strings"

	"github.com/google/uuid"
	platformaudit "github.com/guliangiam/guliangiam/internal/platform/auditdenial"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
)

// AdminFlagOrganization is only the trusted identity projection needed to
// select a target Casbin domain. Transport must not depend on a domain entity.
type AdminFlagOrganization struct {
	ID   string
	Slug string
}

// AdminFlagOrganizationReader is the narrow organization-directory capability
// needed to select the correct Casbin domain for an explicit cross-tenant
// platform operation. app/users.Service already exposes this through its UOW;
// bootstrap adapts the domain repository to this transport projection.
type AdminFlagOrganizationReader interface {
	GetByID(ctx context.Context, id string) (*AdminFlagOrganization, error)
	GetBySlug(ctx context.Context, slug string) (*AdminFlagOrganization, error)
}

// authorizeAdminFlag is the field-level PEP for is_admin. The route-level
// users:write grant has already run; this second decision intentionally uses
// the exact-grant model so users:* or users/write cannot also administer the
// legacy compatibility flag. A missing engine fails closed.
func (h Handler) authorizeAdminFlag(ctx context.Context, organizationID string, targetUserID ...string) error {
	if h.Authorization == nil {
		return apperrors.NewUnavailable("users:admin authorization is not configured")
	}
	session, ok := authtransport.SessionContextFromContext(ctx)
	if !ok || strings.TrimSpace(session.Username) == "" {
		return apperrors.NewUnauthorized("authentication required")
	}
	organizationID = strings.TrimSpace(organizationID)
	if organizationID == "" {
		organizationID = strings.TrimSpace(session.OrganizationID)
	}
	if organizationID == "" {
		return apperrors.NewForbidden("insufficient permissions")
	}
	targetOrganizationSlug := strings.TrimSpace(session.OrganizationSlug)
	targetOrganizationID := organizationID
	if organizationID != strings.TrimSpace(session.OrganizationID) {
		if h.AdminFlagOrganizations == nil {
			return apperrors.NewUnavailable("target organization directory is not configured")
		}
		var organization *AdminFlagOrganization
		var err error
		if _, parseErr := uuid.Parse(organizationID); parseErr == nil {
			organization, err = h.AdminFlagOrganizations.GetByID(ctx, organizationID)
		} else {
			organization, err = h.AdminFlagOrganizations.GetBySlug(ctx, organizationID)
		}
		if err != nil || organization == nil {
			return apperrors.NewUnavailable("target organization unavailable")
		}
		targetOrganizationSlug = strings.TrimSpace(organization.Slug)
		targetOrganizationID = strings.TrimSpace(organization.ID)
	}
	if targetOrganizationSlug == "" || targetOrganizationID == "" {
		return apperrors.NewForbidden("insufficient permissions")
	}
	enforcerID, err := h.Authorization.ResolveEnforcerUUID(ctx, targetOrganizationID)
	if err != nil {
		return apperrors.NewUnavailable("authorization engine unavailable")
	}
	model := authtransport.RestrictedPrincipalModel(session.PrincipalType)
	var allowed bool
	if session.IsPrivileged {
		privileged, ok := h.Authorization.(authtransport.PrivilegedAuthorizationPDP)
		if !ok {
			return apperrors.NewUnavailable("privileged authorization is not configured")
		}
		allowed, err = privileged.EnforcePrivileged(ctx, enforcerID, model, session.LifecycleID,
			session.Username, targetOrganizationSlug, "users", "admin")
	} else {
		allowed, err = h.Authorization.Enforce(ctx, enforcerID, model,
			session.Username, targetOrganizationSlug, "users", "admin")
	}
	if err != nil {
		return apperrors.NewUnavailable("authorization engine unavailable")
	}
	if !allowed {
		resourceID := ""
		if len(targetUserID) > 0 {
			resourceID = targetUserID[0]
		}
		platformaudit.Record(ctx, platformaudit.Event{
			OrganizationID: session.OrganizationID,
			ActorID:        session.UserID,
			TargetTenant:   targetOrganizationID,
			Action:         "authz.users_admin_denied",
			ResourceType:   "users",
			ResourceID:     resourceID,
			Reason:         "missing_users_admin",
			Metadata:       map[string]any{"field": "isAdmin"},
		})
		return apperrors.NewForbidden("users:admin permission required to change isAdmin")
	}
	return nil
}

// authorizeCreateAdminFlag guards the only create-time privilege path. A
// false/omitted flag needs no extra permission and remains available to
// ordinary users:write callers.
func (h Handler) authorizeCreateAdminFlag(ctx context.Context, organizationID string, isAdmin bool) error {
	if !isAdmin {
		return nil
	}
	return h.authorizeAdminFlag(ctx, organizationID)
}

// authorizePatchAdminFlag runs whenever the patch carries isAdmin. It must not
// skip the check after reading the current value outside the write transaction:
// a concurrent flag change between that read and PatchUser would turn an
// "unchanged echo" into an unauthorized grant or revocation. The frontend
// includes this field only when the operator actually changed the switch.
func (h Handler) authorizePatchAdminFlag(ctx context.Context, organizationID, userID string, requested *bool) error {
	if requested == nil {
		return nil
	}
	return h.authorizeAdminFlag(ctx, organizationID, userID)
}
