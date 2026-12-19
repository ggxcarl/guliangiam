package verifications

import (
	"context"

	"github.com/guliangiam/guliangiam/internal/app/uow"
	domainverifications "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// CaptchaVerifier gates code delivery on a human check. It is injected from the
// composition root (bound to the auth service's EnforceCaptcha) so this package
// does not import the auth app layer. A nil verifier skips the gate for
// embedders/tests that do not configure captcha; the injected implementation is
// fail-open for organizations without an enabled provider and fail-close once
// one is configured.
type CaptchaVerifier func(ctx context.Context, organizationID, captchaToken, captchaID, remoteIP string) error

type Service struct {
	Clock           clock.Clock
	UUID            platformuuid.Generator
	UOW             uow.AuthUoW
	SenderResolver  domainverifications.SenderResolver
	RateLimiter     *RateLimiter
	CaptchaVerifier CaptchaVerifier
	// WithOrganizationTransaction is injected only by the production
	// composition root. Public code verification otherwise reads through the
	// root UoW outside a transaction, which is rejected by forced RLS on
	// PostgreSQL. The callback must bind orgID as a member tenant; an empty
	// orgID retains the legacy org-agnostic/system compatibility path.
	WithOrganizationTransaction func(ctx context.Context, orgID string, fn func(context.Context, uow.AuthUoW) error) error
	// organizationTxActive prevents nested transactions when a scoped service
	// copy calls another public method internally.
	organizationTxActive bool
	// pepper is injected by tests; production derives it from the existing
	// field-encryption root key with a verification-specific label.
	pepper func() ([]byte, error)
}

// runInOrganization executes a verification database phase in the tenant
// transaction supplied by the composition root. Test/embedded UoWs without
// that capability keep their original repository behavior. The callback is
// never used for network delivery by SendVerification.
func (s Service) runInOrganization(ctx context.Context, orgID string, fn func(context.Context, Service) error) error {
	if s.WithOrganizationTransaction == nil || orgID == "" || s.organizationTxActive {
		return fn(ctx, s)
	}
	return s.WithOrganizationTransaction(ctx, orgID, func(txCtx context.Context, tx uow.AuthUoW) error {
		scoped := s
		scoped.UOW = tx
		scoped.organizationTxActive = true
		return fn(txCtx, scoped)
	})
}
