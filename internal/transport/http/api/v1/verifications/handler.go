package verifications

import (
	"context"
	"strings"

	appverifications "github.com/guliangiam/guliangiam/internal/app/verifications"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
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
	result, err := h.Service.SendVerification(ctx, appverifications.SendVerificationCommand{
		OrganizationID: request.OrganizationID,
		ApplicationID:  request.ApplicationID,
		Type:           request.Type,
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
func trustedVerificationOrganization(ctx context.Context) (string, bool) {
	scope := tenantctx.TenantScopeFromContext(ctx)
	orgID := strings.TrimSpace(scope.OrganizationID)
	return orgID, orgID != ""
}

func (h Handler) VerifyCode(ctx context.Context, request VerifyCodeRequest) error {
	// The request body's organizationId is caller-controlled and must never
	// widen or replace the tenant resolved by the authentication/tenant
	// middleware. When a trusted scope exists, pin verification to it. Only
	// embedders with no tenant context retain the legacy org-agnostic app
	// behavior (and the app still enforces a body org when one is explicitly
	// supplied by a trusted management caller).
	if orgID, ok := trustedVerificationOrganization(ctx); ok {
		request.OrganizationID = orgID
	}
	return h.Service.VerifyCode(ctx, appverifications.VerifyCodeCommand{
		Type:           request.Type,
		Recipient:      request.Recipient,
		Code:           request.Code,
		ClientIP:       request.ClientIP,
		OrganizationID: request.OrganizationID,
		ApplicationID:  request.ApplicationID,
	})
}
