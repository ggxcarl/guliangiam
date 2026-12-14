package users

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// MfaSetupCodeGateway delivers an email/SMS setup code with a fixed
// mfa_setup purpose and the trusted target user binding.
type MfaSetupCodeGateway interface {
	SendMfaSetupCode(ctx context.Context, organizationID, userID, channel, recipient, captchaID, captchaToken string) (ContactVerificationTicket, error)
}

// The MFA setup ceremony proves a delivered code twice. Both checks go through
// the verification-code service so the digest match, the recipient failure
// budget, the tenant binding and the one-time consumption rule live in exactly
// one place (internal/app/verifications/mfa_code.go).
//
// The channel argument is the *verification* channel ("email" / "phone"), never
// the factor type ("sms"), and the recipient must already be E.164 for phone —
// the stored digest is derived from those two values.
var (
	// mfaCodeVerify matches without retiring the row (验证 step). The final
	// argument is the trusted target user ID; implementations must require a
	// matching stored subject and reject unbound legacy rows.
	mfaCodeVerify = func(context.Context, string, string, string, string, string) error {
		return apperrors.NewUnimplemented("mfa verification code check is not yet wired")
	}
	// mfaCodeConsume matches and retires the row (启用 step).
	mfaCodeConsume = func(context.Context, string, string, string, string, string) error {
		return apperrors.NewUnimplemented("mfa verification code consumption is not yet wired")
	}
	// mfaCodeConsumeTx is the optional transaction-scoped form used by Enable.
	// Nil preserves the legacy global-consumer path for embedders.
	mfaCodeConsumeTx func(context.Context, appuow.AuthUoW, string, string, string, string, string) error
)

// WireMfaCodeVerification connects the setup ceremony to the verification-code
// service. Call this once during bootstrap.
func WireMfaCodeVerification(verify, consume func(ctx context.Context, organizationID, verificationType, recipient, code, expectedUserID string) error) {
	if verify == nil || consume == nil {
		return
	}
	mfaCodeVerify = verify
	mfaCodeConsume = consume
}

// WireMfaCodeTransactionConsumer connects terminal enrollment consumption to
// the same UoW transaction as the user/factor update.
func WireMfaCodeTransactionConsumer(consume func(ctx context.Context, tx appuow.AuthUoW, organizationID, verificationType, recipient, code, expectedUserID string) error) {
	mfaCodeConsumeTx = consume
}
