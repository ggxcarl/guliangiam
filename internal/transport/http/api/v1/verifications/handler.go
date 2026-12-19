package verifications

import (
	"context"
	"strings"

	appverifications "github.com/guliangiam/guliangiam/internal/app/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
)

type Handler struct {
	Service appverifications.Service
}

func (h Handler) List(ctx context.Context, request ListVerificationsRequest) (ListVerificationsResponse, error) {
	items, total, err := h.Service.ListVerifications(ctx, appverifications.ListVerificationsQuery(request))
	if err != nil {
		return ListVerificationsResponse{}, err
	}

	return presenter.NewListResponse(items, request.Page, request.PageSize, total), nil
}

func (h Handler) Get(ctx context.Context, organizationID, id string) (*VerificationResponse, error) {
	verification, err := h.Service.GetVerification(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}

	return toResponse(verification), nil
}

func (h Handler) SendVerificationCode(ctx context.Context, request SendVerificationCodeRequest) (*SendVerificationCodeResponse, error) {
	// The request body's organizationId is caller-controlled and must never
	// widen or replace the tenant resolved by the authentication/tenant
	// middleware. When a trusted scope exists, pin verification to it. Only
	// embedders with no tenant context retain the legacy org-agnostic app
	// behavior (and the app still enforces a body org when one is explicitly
	// supplied by a trusted management caller).
	if orgID, ok := trustedVerificationOrganization(ctx, request.OrganizationID); ok {
		request.OrganizationID = orgID
	}

	// Authenticated self-service contact binding carries the trusted subject.
	// The public request DTO has no userId field, so a caller cannot choose a
	// different account. Anonymous signup/reset/login/MFA remains unbound.
	userID, err := trustedBindingUserID(ctx, request.Purpose)
	if err != nil {
		return nil, err
	}

	result, err := h.Service.SendVerification(ctx, appverifications.SendVerificationCommand{
		OrganizationID: request.OrganizationID,
		ApplicationID:  request.ApplicationID,
		Type:           request.Type,
		Purpose:        appverifications.PublicVerificationPurpose(request.Purpose),
		UserID:         userID,
		Recipient:      request.Recipient,
		CaptchaToken:   request.CaptchaToken,
		CaptchaID:      request.CaptchaID,
		ClientIP:       request.ClientIP,
	})
	if err != nil {
		return nil, err
	}

	return &SendVerificationCodeResponse{
		ID:        result.ID,
		Type:      result.Type,
		Recipient: result.Recipient,
		ExpiresAt: result.ExpiresAt,
	}, nil
}

// trustedVerificationOrganization returns the middleware-resolved tenant.
// The boolean is false only for embedded calls with no tenant scope.
func trustedVerificationOrganization(ctx context.Context, requested ...string) (string, bool) {
	scope := tenantctx.TenantScopeFromContext(ctx)
	orgID := strings.TrimSpace(scope.OrganizationID)
	if orgID == "" {
		return "", false
	}
	// The authentication face assigns anonymous pre-login requests a built-in
	// fallback scope so public discovery endpoints can read their baseline
	// rows. That fallback must not replace the organization explicitly chosen
	// by a signup/reset/login form. An authenticated session, or a request
	// already authorized for a cross-tenant scope, always wins over the body.
	if _, hasSession := authtransport.SessionContextFromContext(ctx); !hasSession &&
		len(requested) > 0 && strings.TrimSpace(requested[0]) != "" &&
		(scope.Mode == tenantctx.TenantFilterOptional || scope.Mode == "") {
		return "", false
	}
	return orgID, true
}

func (h Handler) VerifyCode(ctx context.Context, request VerifyCodeRequest) error {
	// See SendVerificationCode: body org is never trusted over TenantScope.
	if orgID, ok := trustedVerificationOrganization(ctx, request.OrganizationID); ok {
		request.OrganizationID = orgID
	}
	command := appverifications.VerifyCodeCommand{
		Type:           request.Type,
		Recipient:      request.Recipient,
		Code:           request.Code,
		ClientIP:       request.ClientIP,
		OrganizationID: request.OrganizationID,
		ApplicationID:  request.ApplicationID,
		Purpose:        appverifications.PublicVerificationPurpose(request.Purpose),
	}

	// A self-service binding requires an authenticated subject and may only
	// consume the code issued for that same user. This blocks cross-account
	// recipient reuse when the same address appears on two users.
	if appverifications.NormalizeVerificationPurpose(request.Purpose) == appverifications.VerificationPurposeContactBinding {
		userID, err := trustedBindingUserID(ctx, request.Purpose)
		if err != nil {
			return err
		}
		return h.Service.VerifyCodeForUser(ctx, command, userID)
	}
	return h.Service.VerifyCode(ctx, command)
}

// trustedBindingUserID makes contact_binding an authenticated-only public
// purpose. Other purposes return an empty subject. Unknown purposes normalize
// to general here and are deliberately not treated as binding attempts.
func trustedBindingUserID(ctx context.Context, purpose string) (string, error) {
	if appverifications.NormalizeVerificationPurpose(purpose) != appverifications.VerificationPurposeContactBinding {
		return "", nil
	}
	session, ok := authtransport.SessionContextFromContext(ctx)
	userID := ""
	if ok {
		userID = strings.TrimSpace(session.UserID)
	}
	if userID == "" {
		return "", apperrors.NewUnauthorized("authentication required for contact binding verification")
	}
	return userID, nil
}
