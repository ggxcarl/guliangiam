package auth

import (
	"context"
	"strings"

	appverifications "github.com/guliangiam/guliangiam/internal/app/verifications"
	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/phonefmt"
)

const (
	verificationTypeEmail = "email"
	verificationTypePhone = "phone"

	// Login verification requests use "sms" while the verification table uses
	// "phone"; the request-level channel never leaks into storage.
	loginVerificationChannelEmail = "email"
	loginVerificationChannelSMS   = "sms"
)

func isLoginVerificationType(value string) bool {
	switch strings.TrimSpace(value) {
	case loginVerificationChannelEmail, loginVerificationChannelSMS:
		return true
	default:
		return false
	}
}

func loginVerificationTableType(channel string) (string, bool) {
	switch strings.TrimSpace(channel) {
	case loginVerificationChannelEmail:
		return verificationTypeEmail, true
	case loginVerificationChannelSMS:
		return verificationTypePhone, true
	default:
		return "", false
	}
}

// consumeLoginVerificationCode validates and consumes a login one-time code.
// It is a function variable so tests can replace it; bootstrap wires it to the
// verification service, which enforces expiry, one-time consumption, recipient
// and per-IP rate limits. organizationID binds the code to the tenant resolved
// from the login request.
var consumeLoginVerificationCode = func(ctx context.Context, organizationID, verificationType, recipient, code, clientIP, purpose, applicationID string) error {
	_ = ctx
	_ = organizationID
	_ = verificationType
	_ = recipient
	_ = code
	_ = clientIP
	return apperrors.NewUnimplemented("login verification code check is not yet wired")
}

// WireLoginVerificationConsumer connects the login code consumer to the
// verification service. Call this once during bootstrap.
func WireLoginVerificationConsumer(consume func(ctx context.Context, organizationID, verificationType, recipient, code, clientIP, purpose, applicationID string) error) {
	consumeLoginVerificationCode = consume
}

// verifyEmailCode checks if the given email verification code is valid and consumes it.
// This is a function variable that can be replaced in tests.
var verifyEmailCode = func(ctx context.Context, organizationID, dest, passcode, purpose, applicationID string) error {
	// When not wired, returns unimplemented. The actual implementation is
	// called via (Service).verifyEmailCodeWithRepo when ctx and repo are available.
	_ = ctx
	_ = organizationID
	_ = dest
	_ = passcode
	return apperrors.NewUnimplemented("email verification code check is not yet wired")
}

// verifySmsCode checks if the given SMS verification code is valid and consumes it.
var verifySmsCode = func(ctx context.Context, organizationID, phone, countryCode, passcode, purpose, applicationID string) error {
	_ = ctx
	_ = organizationID
	_ = phone
	_ = countryCode
	_ = passcode
	return apperrors.NewUnimplemented("sms verification code check is not yet wired")
}

// WireVerificationAdapters connects the verification code function variables
// to the repository-based implementations. Call this once during bootstrap.
func WireVerificationAdapters(getRepo func() verificationsdomain.Repository) {
	verifyEmailCode = func(ctx context.Context, organizationID, dest, passcode, purpose, applicationID string) error {
		return verifyEmailCodeWithRepoForPurpose(ctx, getRepo(), organizationID, dest, passcode, purpose, applicationID)
	}
	verifySmsCode = func(ctx context.Context, organizationID, phone, countryCode, passcode, purpose, applicationID string) error {
		return verifySmsCodeWithRepoForPurpose(ctx, getRepo(), organizationID, phone, countryCode, passcode, purpose, applicationID)
	}
}

// matchVerificationCode keeps the legacy plaintext lookup first (so existing
// rows and repository expectations stay intact), then falls back to the digest
// path for rows written after verification-code hashing.
//
// organizationID binds the code to the tenant resolved by the calling flow: a
// code issued for another organization is rejected indistinguishably from an
// invalid code (BE-A-20，与 verifications.consumeVerificationCode 同口径)。
// Callers without tenant context pass "".
//
// Failed matches count against the recipient budget and an exhausted budget
// refuses matching before touching the repository（「失败 3 次即失效该码」，
// functional §1.2）；成功匹配即清零。
func matchVerificationCode(ctx context.Context, repo verificationsdomain.Repository,
	organizationID, recipient, verificationType, code string) (*verificationsdomain.Verification, error) {
	return matchVerificationCodeWithBudgetAndPurpose(ctx, repo, organizationID, recipient, verificationType, code, true, verificationsdomain.PurposeGeneral)
}

func matchVerificationCodeForPurpose(ctx context.Context, repo verificationsdomain.Repository,
	organizationID, recipient, verificationType, code, purpose string, bindings ...string) (*verificationsdomain.Verification, error) {
	return matchVerificationCodeWithBudgetAndPurpose(ctx, repo, organizationID, recipient, verificationType, code, true, purpose, bindings...)
}

// matchSyntheticResetCode performs the same lookup and digest handling as a
// real reset, but must not consume a contact's failure budget. The caller
// supplies a namespaced synthetic recipient; attempts are neither checked
// against nor written to the shared limiter.
func matchSyntheticResetCode(ctx context.Context, repo verificationsdomain.Repository,
	organizationID, recipient, verificationType, code string) (*verificationsdomain.Verification, error) {
	return matchVerificationCodeWithBudgetAndPurpose(ctx, repo, organizationID, recipient, verificationType, code, false, verificationsdomain.PurposePasswordReset)
}

func matchVerificationCodeWithBudget(ctx context.Context, repo verificationsdomain.Repository,
	organizationID, recipient, verificationType, code string, countFailure bool) (*verificationsdomain.Verification, error) {
	return matchVerificationCodeWithBudgetAndPurpose(ctx, repo, organizationID, recipient, verificationType, code, countFailure, verificationsdomain.PurposeGeneral)
}

func matchVerificationCodeWithBudgetAndPurpose(ctx context.Context, repo verificationsdomain.Repository,
	organizationID, recipient, verificationType, code string, countFailure bool, purpose string, bindings ...string) (*verificationsdomain.Verification, error) {
	expectedUserID, expectedApplicationID, clientIP := "", "", ""
	if len(bindings) > 0 {
		expectedUserID = strings.TrimSpace(bindings[0])
	}
	if len(bindings) > 1 {
		expectedApplicationID = strings.TrimSpace(bindings[1])
	}
	if len(bindings) > 2 {
		clientIP = strings.TrimSpace(bindings[2])
	}
	if countFailure && clientIP != "" && !verificationIPAllowed(clientIP) {
		return nil, apperrors.NewTooManyRequests("too many attempts from this address, please try again later")
	}
	if countFailure && !verificationAttemptAllowed(organizationID, verificationType, recipient) {
		return nil, apperrors.NewTooManyRequests("too many failed attempts, please request a new code")
	}

	verification, err := appverifications.GetActiveByRecipientAndCodeForBindings(
		ctx, repo, organizationID, recipient, code, verificationType, purpose, expectedUserID, expectedApplicationID)
	if err != nil && apperrors.FromError(err).Code == apperrors.CodeNotFound {
		// Only a missing direct code match may use the digest/legacy fallback.
		// A DB or other internal failure from the first query must not be masked
		// by a successful NotFound from the fallback lookup.
		verification, err = appverifications.MatchActiveVerificationCodeForOrganization(
			ctx, repo, organizationID, recipient, verificationType, code, purpose, expectedUserID, expectedApplicationID)
	}
	if err != nil {
		if countFailure {
			recordVerificationMatchFailure(organizationID, verificationType, recipient, clientIP)
		}
		return nil, err
	}

	if organizationID != "" && !strings.EqualFold(verification.OrganizationID, organizationID) {
		if countFailure {
			recordVerificationMatchFailure(organizationID, verificationType, recipient, clientIP)
		}
		return nil, apperrors.NewNotFound("verification not found or expired")
	}
	if !verificationsdomain.PurposeMatches(verification.Purpose, purpose) ||
		!verificationUserMatches(verification.UserID, []string{expectedUserID}) ||
		!verificationApplicationMatches(verification, expectedApplicationID) {
		if countFailure {
			recordVerificationMatchFailure(organizationID, verificationType, recipient, clientIP)
		}
		return nil, apperrors.NewNotFound("verification not found or expired")
	}

	if countFailure {
		resetVerificationAttempts(organizationID, verificationType, recipient)
	}
	return verification, nil
}

// verificationUserMatches enforces an exact subject binding only when the
// caller supplies expectedUserID. User-specific flows pass it; empty stored
// legacy rows therefore fail closed instead of matching an empty subject.
func verificationUserMatches(stored string, expected []string) bool {
	if len(expected) == 0 || strings.TrimSpace(expected[0]) == "" {
		return true
	}
	want := strings.TrimSpace(expected[0])
	return want != "" && stored == want
}

// verificationApplicationMatches prevents a code issued for application A
// from being redeemed in an explicit application B context. Organization-wide
// sends have no application binding and remain usable by recovery flows that
// predate application context; an empty expectedApplicationID asks for no
// application restriction (password reset/account update).
func verificationApplicationMatches(verification *verificationsdomain.Verification, expectedApplicationID string) bool {
	expectedApplicationID = strings.TrimSpace(expectedApplicationID)
	if expectedApplicationID == "" {
		return true
	}
	storedApplicationID := strings.TrimSpace(verification.ApplicationID)
	return storedApplicationID == "" || strings.EqualFold(storedApplicationID, expectedApplicationID)
}

// VerificationAttemptLimiter mirrors the recipient-level failure budget owned
// by the verifications service. *verifications.RateLimiter satisfies it;
// bootstrap wires the same instance the service-side consume path uses so both
// sides share one budget.
type VerificationAttemptLimiter interface {
	CheckAttempt(verificationType, recipient string) bool
	RecordFailedAttempt(verificationType, recipient string)
	ResetAttempts(verificationType, recipient string)
}

// VerificationIPAttemptLimiter is the optional per-source-IP capability of
// the same verification rate limiter. Keeping it separate preserves the small
// test fake surface while production wires both budgets.
type VerificationIPAttemptLimiter interface {
	CheckIP(ip string) bool
	RecordIPAttempt(ip string)
}

var verificationAttemptLimiter VerificationAttemptLimiter

// WireVerificationAttemptLimiter connects the code failure budget to the
// verification service's rate limiter. Call this once during bootstrap.
func WireVerificationAttemptLimiter(limiter VerificationAttemptLimiter) {
	verificationAttemptLimiter = limiter
}

// VerificationScopedAttemptLimiter is implemented by the production limiter.
// Test/embedded limiters that do not know the tenant keep the legacy key.
type VerificationScopedAttemptLimiter interface {
	CheckAttemptScoped(organizationID, verificationType, recipient string) bool
	RecordFailedAttemptScoped(organizationID, verificationType, recipient string)
	ResetAttemptsScoped(organizationID, verificationType, recipient string)
}

func verificationAttemptAllowed(organizationID, verificationType, recipient string) bool {
	if verificationAttemptLimiter == nil {
		return true
	}
	if scoped, ok := verificationAttemptLimiter.(VerificationScopedAttemptLimiter); ok {
		return scoped.CheckAttemptScoped(organizationID, verificationType, recipient)
	}
	return verificationAttemptLimiter.CheckAttempt(verificationType, recipient)
}

func resetVerificationAttempts(organizationID, verificationType, recipient string) {
	if verificationAttemptLimiter == nil {
		return
	}
	if scoped, ok := verificationAttemptLimiter.(VerificationScopedAttemptLimiter); ok {
		scoped.ResetAttemptsScoped(organizationID, verificationType, recipient)
		return
	}
	verificationAttemptLimiter.ResetAttempts(verificationType, recipient)
}

func recordVerificationFailure(organizationID, verificationType, recipient string) {
	if verificationAttemptLimiter == nil {
		return
	}
	if scoped, ok := verificationAttemptLimiter.(VerificationScopedAttemptLimiter); ok {
		scoped.RecordFailedAttemptScoped(organizationID, verificationType, recipient)
		return
	}
	verificationAttemptLimiter.RecordFailedAttempt(verificationType, recipient)
}

func verificationIPAllowed(clientIP string) bool {
	limiter, ok := verificationAttemptLimiter.(VerificationIPAttemptLimiter)
	return !ok || limiter.CheckIP(clientIP)
}

func recordVerificationMatchFailure(organizationID, verificationType, recipient, clientIP string) {
	recordVerificationFailure(organizationID, verificationType, recipient)
	if clientIP != "" {
		if limiter, ok := verificationAttemptLimiter.(VerificationIPAttemptLimiter); ok {
			limiter.RecordIPAttempt(clientIP)
		}
	}
}

// verificationMatchError keeps an exhausted failure budget as 429 so the
// client learns to request a fresh code; every other match failure stays the
// generic invalid-code answer（不泄露失败原因差异）。
func verificationMatchError(err error, message string) error {
	if apperrors.FromError(err).Code == apperrors.CodeTooManyRequests {
		return err
	}
	return apperrors.NewInvalidArgument(message)
}

// verifyEmailCodeWithRepo performs the actual email verification using the repository.
func verifyEmailCodeWithRepo(ctx context.Context, repo verificationsdomain.Repository, organizationID, dest, passcode string) error {
	return verifyEmailCodeWithRepoForPurpose(ctx, repo, organizationID, dest, passcode, verificationsdomain.PurposeGeneral, "")
}

func verifyEmailCodeWithRepoForPurpose(ctx context.Context, repo verificationsdomain.Repository, organizationID, dest, passcode, purpose, applicationID string) error {
	verification, err := matchVerificationCodeForPurpose(ctx, repo, organizationID, strings.TrimSpace(dest), verificationTypeEmail, strings.TrimSpace(passcode), purpose, "", applicationID)
	if err != nil {
		return verificationMatchError(err, "email verification code is invalid or expired")
	}
	return repo.UpdateStatus(ctx, verification.ID, "consumed")
}

// verifySmsCodeWithRepo performs the actual SMS verification using the repository.
// Recipients are matched as E.164. `countryCode` is only a legacy dial-prefix
// hint; an ISO 3166-1 alpha-2 value is rejected rather than concatenated into
// the recipient (the old `CN138...` bug).
func verifySmsCodeWithRepo(ctx context.Context, repo verificationsdomain.Repository, organizationID, phone, countryCode, passcode string) error {
	return verifySmsCodeWithRepoForPurpose(ctx, repo, organizationID, phone, countryCode, passcode, verificationsdomain.PurposeGeneral, "")
}

func verifySmsCodeWithRepoForPurpose(ctx context.Context, repo verificationsdomain.Repository, organizationID, phone, countryCode, passcode, purpose, applicationID string) error {
	recipient, err := phonefmt.ToE164(phone, countryCode)
	if err != nil {
		return err
	}
	verification, err := matchVerificationCodeForPurpose(ctx, repo, organizationID, recipient, verificationTypePhone, strings.TrimSpace(passcode), purpose, "", applicationID)
	if err != nil {
		return verificationMatchError(err, "sms verification code is invalid or expired")
	}
	return repo.UpdateStatus(ctx, verification.ID, "consumed")
}
