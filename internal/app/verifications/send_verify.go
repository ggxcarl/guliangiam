package verifications

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/guliangiam/guliangiam/internal/app/uow"
	organizationdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/guliangiam/guliangiam/internal/platform/config"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

const (
	verificationCodeLength  = 6
	verificationCodeTimeout = 10 * time.Minute

	VerificationTypeEmail = "email"
	VerificationTypePhone = "phone"

	// VerificationPurposeContactBinding is exposed for the transport PEP that
	// requires an authenticated subject before issuing/consuming this purpose.
	VerificationPurposeContactBinding = verificationsdomain.PurposeContactBinding
)

// NormalizeVerificationPurpose keeps transport free of direct domain imports.
func NormalizeVerificationPurpose(value string) string {
	return verificationsdomain.NormalizePurpose(value)
}

// PublicVerificationPurpose applies the closed public send/verify allowlist.
func PublicVerificationPurpose(value string) string {
	return verificationsdomain.PublicSendPurpose(value)
}

// verificationTypes is the closed set accepted by send/verify; the switch and
// the 422 `allowed` metadata read the same list.
var verificationTypes = []string{VerificationTypeEmail, VerificationTypePhone}

// SendVerificationCommand contains parameters for sending a verification code.
type SendVerificationCommand struct {
	OrganizationID string
	// ApplicationID optionally scopes delivery to the provider bound to one
	// application (application binding > organization provider > deployment
	// fallback). Empty keeps the organization-level resolution.
	ApplicationID string
	Type          string // "email" or "phone"
	Purpose       string // login, mfa, mfa_setup, password_reset, signup, contact_binding, contact_verification, general
	UserID        string // optional trusted account binding; empty for anonymous flows
	Recipient     string // email address or phone number
	CaptchaToken  string
	CaptchaID     string
	ClientIP      string
}

// SendVerificationResult contains the result of a verification code send operation.
type SendVerificationResult struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Recipient string    `json:"recipient"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// VerifyCodeCommand contains parameters for verifying a code.
type VerifyCodeCommand struct {
	Type      string // "email" or "phone"
	Recipient string // email address or phone number
	Code      string
	ClientIP  string // client IP for rate limiting
	// OrganizationID optionally binds verification to the tenant that issued
	// the code (BE-A-20). Empty keeps the legacy org-agnostic behaviour for
	// callers without tenant context (the public FE verify modal sends none).
	OrganizationID string
	// ApplicationID is the application context of the flow. Verification uses
	// the provider binding recorded at send time; when that is unavailable this
	// value scopes provider-managed checks.
	ApplicationID string
	// Purpose is the public flow being verified. Unknown values normalize to
	// general; privileged internal flows use their dedicated consume methods.
	Purpose string
}

// SendVerification generates a verification code, delivers it, and only then
// stores the pending row. A failed delivery must not leave a redeemable code
// behind, so the insert is deliberately after the sender call.
func (s Service) SendVerification(ctx context.Context, command SendVerificationCommand) (*SendVerificationResult, error) {
	if err := validateSendVerificationCommand(command); err != nil {
		return nil, err
	}

	organizationID, err := s.resolveOrganizationID(ctx, command.OrganizationID)
	if err != nil {
		return nil, err
	}
	command.OrganizationID = organizationID
	recipient := strings.TrimSpace(command.Recipient)

	// Human-check gate before delivery: limits code sends to verified humans
	// when the organization enables a captcha provider (anti SMS/mail bombing).
	if s.CaptchaVerifier != nil {
		if err := s.CaptchaVerifier(ctx, command.OrganizationID, command.CaptchaToken, command.CaptchaID, command.ClientIP); err != nil {
			return nil, err
		}
	}

	// Resend floor before anything is spent on delivery: the previous code is
	// still pending, so a second send inside the interval is refused without
	// contacting the provider. It runs after the captcha gate so a failed human
	// check never burns the window.
	if err := s.runInOrganization(ctx, command.OrganizationID, func(ctx context.Context, scoped Service) error {
		return scoped.enforceResendInterval(ctx, command.OrganizationID, recipient, command.Type)
	}); err != nil {
		return nil, err
	}

	// Resolve the channel sender before doing anything else: an organization
	// without a usable provider must get 503 instead of an undeliverable code.
	var emailSender verificationsdomain.EmailSender
	var smsSender verificationsdomain.SmsSender
	if err := s.runInOrganization(ctx, command.OrganizationID, func(ctx context.Context, scoped Service) error {
		var resolveErr error
		emailSender, smsSender, resolveErr = scoped.resolveSender(ctx, command.OrganizationID, command.ApplicationID, command.Type)
		return resolveErr
	}); err != nil {
		return nil, err
	}

	code, err := generateNumericCode(verificationCodeLength)
	if err != nil {
		return nil, apperrors.NewInternal("generate verification code")
	}

	now := s.Clock.Now().UTC()
	id, err := s.UUID.NewString()
	if err != nil {
		return nil, apperrors.NewInternal("generate verification id")
	}

	// Provider-managed senders (Twilio Verify) generate and check the code
	// themselves, so the stored code stays empty and verification delegates.
	storedCode := ""
	if _, ok := smsCodeVerifier(smsSender); !ok || command.Type != VerificationTypePhone {
		if err := s.runInOrganization(ctx, command.OrganizationID, func(ctx context.Context, scoped Service) error {
			var digestErr error
			storedCode, digestErr = scoped.digestVerificationCode(ctx, command.OrganizationID, command.Type, recipient, code)
			return digestErr
		}); err != nil {
			return nil, err
		}
	}

	if err := s.deliverVerification(ctx, command.Type, recipient, code, emailSender, smsSender); err != nil {
		return nil, err
	}

	verification := &verificationsdomain.Verification{
		ID:             id,
		OrganizationID: command.OrganizationID,
		Type:           command.Type,
		Purpose:        verificationsdomain.IssuedPurpose(command.Purpose),
		UserID:         strings.TrimSpace(command.UserID),
		Recipient:      recipient,
		Code:           storedCode,
		Status:         "pending",
		ExpiresAt:      now.Add(verificationCodeTimeout),
		CreatedAt:      now,
	}

	// A freshly delivered code supersedes old pending rows and inserts the new
	// one in the same tenant transaction. Both happen after provider delivery
	// so a failed send leaves the previous code usable.
	if err := s.runInOrganization(ctx, command.OrganizationID, func(ctx context.Context, scoped Service) error {
		if err := scoped.supersedePendingVerifications(ctx, command.OrganizationID, command.Type, recipient); err != nil {
			return err
		}
		if err := scoped.UOW.Verifications().Create(ctx, verification); err != nil {
			return err
		}
		// Traceability only: delivery already succeeded, so binding failure is
		// logged rather than turning the request into a retryable 5xx.
		scoped.recordApplicationBinding(ctx, verification.ID, command.ApplicationID, emailSender, smsSender)
		return nil
	}); err != nil {
		return nil, err
	}

	return &SendVerificationResult{
		ID:        verification.ID,
		Type:      verification.Type,
		Recipient: verification.Recipient,
		ExpiresAt: verification.ExpiresAt,
	}, nil
}

// VerifyCode validates a verification code against the stored pending verification.
// It enforces rate limiting: 3 failed attempts invalidate the code, and IP-level
// limits cap attempts at 10 per hour.
func (s Service) VerifyCode(ctx context.Context, command VerifyCodeCommand) error {
	return s.verifyCode(ctx, command, "")
}

// VerifyCodeForUser additionally requires the pending code's user_id to match
// expectedUserID. Unlike Consume...ForUser this preserves the public verify
// endpoint's "verified" (not consumed) status transition.
func (s Service) VerifyCodeForUser(ctx context.Context, command VerifyCodeCommand, expectedUserID string) error {
	if strings.TrimSpace(expectedUserID) == "" {
		return apperrors.NewUnauthorized("authenticated user context is required")
	}
	return s.verifyCode(ctx, command, strings.TrimSpace(expectedUserID))
}

func (s Service) verifyCode(ctx context.Context, command VerifyCodeCommand, expectedUserID string) error {
	if err := validateVerifyCodeCommand(command); err != nil {
		return err
	}

	recipient := strings.TrimSpace(command.Recipient)

	// Resolve the tenant before checking the recipient budget so equal
	// contacts in different organizations cannot exhaust each other's quota.
	// A slug
	// is public discovery input, not an authorization scope; the resolved ID
	// is also checked against the stored row below. Empty organization IDs
	// keep the embedded legacy path, but never silently widen a non-empty
	// caller tenant to all rows.
	organizationID := strings.TrimSpace(command.OrganizationID)
	if organizationID != "" {
		resolved, resolveErr := s.resolveOrganizationID(ctx, organizationID)
		if resolveErr != nil {
			return resolveErr
		}
		organizationID = resolved
		command.OrganizationID = resolved
	}

	// Check recipient-level rate limit (max 3 failed attempts).
	if s.RateLimiter != nil && !s.RateLimiter.CheckAttemptScoped(organizationID, command.Type, recipient) {
		return apperrors.NewTooManyRequests("too many failed attempts, please request a new code")
	}
	// Check IP-level rate limit (max 10 attempts per hour).
	if s.RateLimiter != nil && !s.RateLimiter.CheckIP(command.ClientIP) {
		return apperrors.NewTooManyRequests("too many verification attempts from this IP")
	}

	return s.runInOrganization(ctx, organizationID, func(ctx context.Context, scoped Service) error {
		return scoped.verifyCodeInScope(ctx, command, expectedUserID, organizationID)
	})
}

func (s Service) verifyCodeInScope(ctx context.Context, command VerifyCodeCommand, expectedUserID, organizationID string) error {
	recipient := strings.TrimSpace(command.Recipient)
	purpose := verificationsdomain.PublicSendPurpose(command.Purpose)
	verification, err := s.findActiveVerification(ctx, organizationID, command.Type, recipient, strings.TrimSpace(command.Code), purpose)
	if err == nil && expectedUserID != "" && verification.UserID != expectedUserID {
		err = apperrors.NewNotFound("verification not found or expired")
	}
	if err != nil {
		// Record the failed attempt
		if s.RateLimiter != nil {
			s.RateLimiter.RecordFailedAttemptScoped(organizationID, command.Type, recipient)
			s.RateLimiter.RecordIPAttempt(command.ClientIP)
		}
		return apperrors.NewInvalidArgument("verification code is invalid or expired")
	}

	// Tenant binding (BE-A-20), aligned with consumeVerificationCode: a code
	// issued for another organization is indistinguishable from an invalid
	// code. organizationID was resolved before the transaction.
	if organizationID != "" && !strings.EqualFold(verification.OrganizationID, organizationID) {
		if s.RateLimiter != nil {
			s.RateLimiter.RecordFailedAttemptScoped(organizationID, command.Type, recipient)
			s.RateLimiter.RecordIPAttempt(command.ClientIP)
		}
		return apperrors.NewInvalidArgument("verification code is invalid or expired")
	}
	if command.ApplicationID != "" && verification.ApplicationID != "" &&
		!strings.EqualFold(verification.ApplicationID, command.ApplicationID) {
		if s.RateLimiter != nil {
			s.RateLimiter.RecordFailedAttemptScoped(organizationID, command.Type, recipient)
			s.RateLimiter.RecordIPAttempt(command.ClientIP)
		}
		return apperrors.NewInvalidArgument("verification code is invalid or expired")
	}

	// "verified" is a terminal observation state for the standalone general
	// check, not an intermediate state accepted by business consumers. Moving
	// login/MFA/reset/signup/binding proofs here would make a harmless preflight
	// fail the subsequent consume query, which only accepts pending rows and
	// claims them with a conditional UPDATE. Keep those proofs pending until
	// their owning flow consumes them atomically.
	if purpose == verificationsdomain.PurposeGeneral {
		if err := s.UOW.Verifications().UpdateStatus(ctx, verification.ID, "verified"); err != nil {
			return err
		}
	}

	// Clear failed attempts on success
	if s.RateLimiter != nil {
		s.RateLimiter.ResetAttemptsScoped(organizationID, command.Type, recipient)
	}

	return nil
}

// resolveSender returns the sender for the requested channel. A nil resolver
// means the service was constructed without messaging; the channel send is
// then skipped, matching the previous behaviour for embedders that do not
// configure delivery.
//
// When applicationID is set and the resolver supports application-scoped
// bindings, the application's provider wins over the organization default.
func (s Service) resolveSender(ctx context.Context, organizationID, applicationID, verificationType string) (verificationsdomain.EmailSender, verificationsdomain.SmsSender, error) {
	if s.SenderResolver == nil {
		return nil, nil, nil
	}
	if applicationID != "" {
		if resolver, ok := s.SenderResolver.(verificationsdomain.ApplicationSenderResolver); ok {
			switch verificationType {
			case VerificationTypeEmail:
				sender, err := resolver.ResolveEmailSenderForApplication(ctx, organizationID, applicationID)
				return sender, nil, err
			case VerificationTypePhone:
				sender, err := resolver.ResolveSmsSenderForApplication(ctx, organizationID, applicationID)
				return nil, sender, err
			}
		}
	}
	switch verificationType {
	case VerificationTypeEmail:
		sender, err := s.SenderResolver.ResolveEmailSender(ctx, organizationID)
		return sender, nil, err
	case VerificationTypePhone:
		sender, err := s.SenderResolver.ResolveSmsSender(ctx, organizationID)
		return nil, sender, err
	}
	return nil, nil, nil
}

// smsCodeVerifier unwraps provider-id decorations before checking for the
// provider-managed verification capability.
func smsCodeVerifier(sender verificationsdomain.SmsSender) (verificationsdomain.SmsCodeVerifier, bool) {
	for i := 0; i < 3 && sender != nil; i++ {
		if verifier, ok := sender.(verificationsdomain.SmsCodeVerifier); ok {
			return verifier, true
		}
		decorated, ok := sender.(verificationsdomain.ProviderIDSmsSender)
		if !ok {
			return nil, false
		}
		sender = decorated.InnerSmsSender()
	}
	return nil, false
}

// verificationBindingRecorder persists the application/provider behind a code.
// Optional: repository implementations that predate application-scoped
// resolution simply omit the methods and the fields stay empty.
type verificationBindingRecorder interface {
	RecordApplicationBinding(ctx context.Context, id, applicationID, providerID string) error
}

// verificationBindingReader returns the binding recorded for a verification.
type verificationBindingReader interface {
	ApplicationBinding(ctx context.Context, id string) (applicationID, providerID string, err error)
}

func (s Service) recordApplicationBinding(ctx context.Context, id, applicationID string,
	emailSender verificationsdomain.EmailSender, smsSender verificationsdomain.SmsSender) {
	if id == "" {
		return
	}
	providerID := ""
	if decorated, ok := emailSender.(verificationsdomain.ProviderIDEmailSender); ok {
		providerID = decorated.ProviderID()
	}
	if decorated, ok := smsSender.(verificationsdomain.ProviderIDSmsSender); ok {
		providerID = decorated.ProviderID()
	}
	if applicationID == "" && providerID == "" {
		return
	}
	recorder, ok := s.UOW.Verifications().(verificationBindingRecorder)
	if !ok {
		return
	}
	if err := recorder.RecordApplicationBinding(ctx, id, applicationID, providerID); err != nil {
		slog.WarnContext(ctx, "failed to record verification application/provider binding",
			"verification_id", id, "application_id", applicationID, "provider_id", providerID, "error", err)
	}
}

// deliverVerification sends the plaintext code through the resolved channel.
func (s Service) deliverVerification(ctx context.Context, verificationType, recipient, code string,
	emailSender verificationsdomain.EmailSender, smsSender verificationsdomain.SmsSender) error {
	switch verificationType {
	case VerificationTypeEmail:
		if emailSender == nil {
			return nil
		}
		if err := emailSender.Send(ctx, recipient, "Verification Code",
			fmt.Sprintf("Your verification code is: %s", code)); err != nil {
			return verificationDeliveryError(err)
		}
	case VerificationTypePhone:
		if smsSender == nil {
			return nil
		}
		if err := smsSender.Send(ctx, recipient, code); err != nil {
			return verificationDeliveryError(err)
		}
	}
	return nil
}

// verificationDeliveryError preserves an already-classified application error
// and treats an unclassified sender failure as a dependency outage (503).
func verificationDeliveryError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	return apperrors.Wrap(apperrors.CodeUnavailable, err, "verification delivery is unavailable")
}

// digestVerificationCode returns "<algorithm>$<hex>" for the organization's
// configured derive algorithm. The plaintext code never reaches the database.
func (s Service) digestVerificationCode(ctx context.Context, organizationID, verificationType, recipient, code string) (string, error) {
	algorithm, err := s.verificationDeriveAlgorithm(ctx, organizationID)
	if err != nil {
		return "", err
	}
	pepper, err := s.verificationPepper()
	if err != nil {
		return "", err
	}
	return verificationCodeDigest(algorithm, pepper, organizationID, verificationType, recipient, code)
}

func verificationCodeDigest(algorithm string, pepper []byte, organizationID, verificationType, recipient, code string) (string, error) {
	input, err := json.Marshal(struct {
		Domain         string `json:"domain"`
		OrganizationID string `json:"organizationId"`
		Recipient      string `json:"recipient"`
		Type           string `json:"type"`
		Code           string `json:"code"`
	}{
		Domain:         "guliangiam:verification-code:v1",
		OrganizationID: organizationID,
		Recipient:      recipient,
		Type:           verificationType,
		Code:           code,
	})
	if err != nil {
		return "", apperrors.WrapInternal(err, "encode verification code digest input")
	}
	digest, err := platformcrypto.DeriveKey(algorithm, pepper, input)
	if err != nil {
		return "", err
	}
	return algorithm + "$" + hex.EncodeToString(digest), nil
}

func (s Service) verificationDeriveAlgorithm(ctx context.Context, organizationID string) (string, error) {
	if strings.TrimSpace(organizationID) == "" || s.UOW.Organizations() == nil {
		return organizationdomain.PasswordDeriveAlgorithmHMACSHA256, nil
	}
	organization, err := s.UOW.Organizations().GetByID(ctx, organizationID)
	if err != nil {
		return "", err
	}
	return organization.Security.EffectivePasswordDeriveAlgorithm(), nil
}

// verificationPepperGeneration identifies which root-key generation a
// verification digest was derived from. The value never leaves the process:
// stored digests carry only the algorithm prefix, so a rotation-window match
// trials the generations below instead of persisting a pepper id.
type verificationPepperGeneration int

const (
	verificationPepperCurrent verificationPepperGeneration = iota
	verificationPepperPrevious
	verificationPepperLegacy
)

func (generation verificationPepperGeneration) String() string {
	switch generation {
	case verificationPepperPrevious:
		return "previous"
	case verificationPepperLegacy:
		return "legacy"
	default:
		return "current"
	}
}

// verificationPepperCandidate pairs a derived pepper with the root-key
// generation it came from, so a hit outside the active generation can be
// attributed without persisting a key id.
type verificationPepperCandidate struct {
	generation verificationPepperGeneration
	pepper     []byte
}

// verificationPepper derives the pepper used to issue new digests. It reads
// CURRENT and falls back to LEGACY only; PREVIOUS is a verification fallback
// during rotation and must never bind a freshly issued code to a key that is
// about to be retired.
func (s Service) verificationPepper() ([]byte, error) {
	if s.pepper != nil {
		return s.pepper()
	}
	return verificationCodePepper()
}

// verificationPepperCandidates returns the peppers a stored digest may have
// been derived from, in CURRENT → PREVIOUS → LEGACY order.
func (s Service) verificationPepperCandidates() ([]verificationPepperCandidate, error) {
	if s.pepper != nil {
		pepper, err := s.pepper()
		if err != nil {
			return nil, err
		}
		return []verificationPepperCandidate{{generation: verificationPepperCurrent, pepper: pepper}}, nil
	}
	return verificationCodePepperCandidates()
}

// verificationCodePepperCandidates resolves the rotation-window sequence from
// the field-encryption root keys. Empty values are skipped and duplicate keys
// are collapsed (the earlier generation wins), so PREVIOUS equal to CURRENT
// cannot double-count or shift the reported generation.
//
// Exit criterion: verification codes expire after verificationCodeTimeout
// (10 minutes). Once a full TTL has elapsed with no
// guliangiam_verification_pepper_rotation_hit_total{generation="previous"|"legacy"}
// increments and no "verification code matched retired pepper generation"
// records, the operator can remove ENCRYPTION_KEY_PREVIOUS (or the legacy
// ENCRYPTION_KEY) and delete this fallback. No pepper_id column or new table is
// needed: the stored digest records the derive algorithm only, and the trial
// is bounded by the three environment generations.
func verificationCodePepperCandidates() ([]verificationPepperCandidate, error) {
	roots := []struct {
		generation verificationPepperGeneration
		root       string
	}{
		{verificationPepperCurrent, config.EncryptionKeyCurrent()},
		{verificationPepperPrevious, config.EncryptionKeyPrevious()},
		{verificationPepperLegacy, config.EncryptionKeyLegacy()},
	}
	seen := make(map[string]struct{}, len(roots))
	candidates := make([]verificationPepperCandidate, 0, len(roots))
	for _, candidate := range roots {
		if candidate.root == "" {
			continue
		}
		if _, duplicate := seen[candidate.root]; duplicate {
			continue
		}
		seen[candidate.root] = struct{}{}
		pepper, err := verificationPepperFromRoot(candidate.root)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, verificationPepperCandidate{
			generation: candidate.generation,
			pepper:     pepper,
		})
	}
	if len(candidates) == 0 {
		return nil, apperrors.NewUnavailable("verification code pepper is not configured")
	}
	return candidates, nil
}

func verificationCodePepper() ([]byte, error) {
	root := config.EncryptionKeyCurrent()
	if root == "" {
		root = config.EncryptionKeyLegacy()
	}
	if root == "" {
		return nil, apperrors.NewUnavailable("verification code pepper is not configured")
	}
	return verificationPepperFromRoot(root)
}

// verificationPepperFromRoot keeps one derivation context string for every
// generation, so candidates differ only by the root key.
func verificationPepperFromRoot(root string) ([]byte, error) {
	pepper, err := platformcrypto.DeriveKey(
		platformcrypto.DeriveAlgorithmHMACSHA256,
		[]byte(root),
		[]byte("guliangiam:verification-code:pepper:v1"),
	)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "derive verification code pepper")
	}
	return pepper, nil
}

// auditVerificationPepperRotation records a digest accepted by a retired
// generation. It deliberately omits the plaintext code, the recipient and all
// key material; the verification id and organization id are enough to correlate
// the event with the stored row.
func auditVerificationPepperRotation(ctx context.Context, verification *verificationsdomain.Verification,
	verificationType string, generation verificationPepperGeneration) {
	if generation == verificationPepperCurrent {
		return
	}
	slog.WarnContext(ctx, "verification code matched retired pepper generation",
		"verification_id", verification.ID,
		"verification_type", verificationType,
		"key_generation", generation.String(),
		"organization_id", verification.OrganizationID,
	)
}

func constantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func verificationDigestAlgorithm(stored string) (string, bool) {
	for _, algorithm := range []string{
		platformcrypto.DeriveAlgorithmHMACSHA256,
		platformcrypto.DeriveAlgorithmHMACSM3,
	} {
		if strings.HasPrefix(stored, algorithm+"$") {
			return algorithm, true
		}
	}
	return "", false
}

// MatchActiveVerificationCode verifies a plaintext code against the newest
// pending row without consuming it. Rows written before digest storage still
// compare as plaintext; new rows carry their issue-time algorithm prefix, so
// transactional auth flows can verify them without an extra organization read.
func MatchActiveVerificationCode(ctx context.Context, repository verificationsdomain.Repository,
	recipient, verificationType, code string) (*verificationsdomain.Verification, error) {
	return MatchActiveVerificationCodeForOrganization(ctx, repository, "", recipient, verificationType, code)
}

// MatchActiveVerificationCodeForOrganization is the tenant-scoped form used
// by authentication flows. Empty organizationID preserves the legacy wrapper
// for embedders that do not carry tenant context.
func MatchActiveVerificationCodeForOrganization(ctx context.Context, repository verificationsdomain.Repository,
	organizationID, recipient, verificationType, code string, purposes ...string) (*verificationsdomain.Verification, error) {
	purpose := ""
	if len(purposes) > 0 {
		purpose = verificationsdomain.NormalizePurpose(purposes[0])
	}
	expectedUserID, expectedApplicationID := "", ""
	if len(purposes) > 1 {
		expectedUserID = strings.TrimSpace(purposes[1])
	}
	if len(purposes) > 2 {
		expectedApplicationID = strings.TrimSpace(purposes[2])
	}
	pending, err := GetActiveByRecipientForPurpose(ctx, repository, organizationID, recipient, verificationType, purpose)
	if err != nil {
		return nil, err
	}
	algorithm, isDigest := verificationDigestAlgorithm(pending.Code)
	if !isDigest {
		if strings.Contains(pending.Code, "$") {
			return nil, apperrors.NewNotFound("verification not found or expired")
		}
		if constantTimeEqual(pending.Code, code) &&
			verificationBindingMatches(pending, purpose, expectedUserID, expectedApplicationID) {
			return pending, nil
		}
		return nil, apperrors.NewNotFound("verification not found or expired")
	}
	pepperCandidates, err := verificationCodePepperCandidates()
	if err != nil {
		return nil, err
	}
	for _, candidate := range pepperCandidates {
		expected, digestErr := verificationCodeDigest(algorithm, candidate.pepper,
			pending.OrganizationID, verificationType, recipient, code)
		if digestErr != nil {
			return nil, digestErr
		}
		if !constantTimeEqual(pending.Code, expected) ||
			!verificationBindingMatches(pending, purpose, expectedUserID, expectedApplicationID) {
			continue
		}
		recordVerificationPepperRotationHit(candidate.generation, verificationType)
		auditVerificationPepperRotation(ctx, pending, verificationType, candidate.generation)
		return pending, nil
	}
	return nil, apperrors.NewNotFound("verification not found or expired")
}

func verificationBindingMatches(item *verificationsdomain.Verification, purpose, expectedUserID, expectedApplicationID string) bool {
	if item == nil || !verificationsdomain.PurposeMatches(item.Purpose, purpose) {
		return false
	}
	if expectedUserID = strings.TrimSpace(expectedUserID); expectedUserID != "" && item.UserID != expectedUserID {
		return false
	}
	if expectedApplicationID = strings.TrimSpace(expectedApplicationID); expectedApplicationID != "" {
		stored := strings.TrimSpace(item.ApplicationID)
		if stored != "" && !strings.EqualFold(stored, expectedApplicationID) {
			return false
		}
	}
	return true
}

func isVerificationNotFound(err error) bool {
	return apperrors.FromError(err).Code == apperrors.CodeNotFound
}

// PurposeScopedActiveRepository is the optional production capability that
// selects the newest pending code within one purpose. Without it, embedded and
// lightweight stores retain the legacy newest-row lookup.
type PurposeScopedActiveRepository interface {
	GetActiveByRecipientAndPurpose(ctx context.Context, organizationID, recipient, verificationType, purpose string) (*verificationsdomain.Verification, error)
}

// BoundActiveCodeRepository optionally filters direct code lookup by the
// expected subject/application before SQLite-style LIMIT 1 selection can mask
// the intended row with another account's identical code.
type BoundActiveCodeRepository interface {
	GetActiveBoundByRecipientAndCode(ctx context.Context, organizationID, recipient, code, verificationType, purpose, expectedUserID, expectedApplicationID string) (*verificationsdomain.Verification, error)
}

// GetActiveByRecipientAndCodeForBindings uses bound SQL lookup when available.
// Empty expectedUserID preserves anonymous flows; an explicit application
// accepts both that application and historical empty application rows.
func GetActiveByRecipientAndCodeForBindings(ctx context.Context, repository verificationsdomain.Repository, organizationID, recipient, code, verificationType, purpose, expectedUserID, expectedApplicationID string) (*verificationsdomain.Verification, error) {
	expectedUserID = strings.TrimSpace(expectedUserID)
	expectedApplicationID = strings.TrimSpace(expectedApplicationID)
	// Bound SQL uses UUID predicates. If either supplied binding is a slug or
	// legacy embedded ID, keep the original newest-row lookup and compare all
	// bindings in the application. Clearing just that predicate in SQL could
	// let a mismatched newer row mask the intended one before the app check.
	userBoundUUID := expectedUserID == "" || platformuuid.IsValid(expectedUserID)
	applicationBoundUUID := expectedApplicationID == "" || platformuuid.IsValid(expectedApplicationID)
	if userBoundUUID && applicationBoundUUID && (expectedUserID != "" || expectedApplicationID != "") {
		if bound, ok := repository.(BoundActiveCodeRepository); ok {
			return bound.GetActiveBoundByRecipientAndCode(ctx, organizationID, recipient, code, verificationType, purpose, expectedUserID, expectedApplicationID)
		}
	}
	return repository.GetActiveByRecipientAndCode(ctx, organizationID, recipient, code, verificationType)
}

// GetActiveByRecipientForPurpose prefers purpose-scoped selection so a code
// issued for another flow cannot determine the digest algorithm or mask an
// older matching proof. Returned rows still undergo explicit purpose, user
// and application checks by the caller.
func GetActiveByRecipientForPurpose(ctx context.Context, repository verificationsdomain.Repository, organizationID, recipient, verificationType, purpose string) (*verificationsdomain.Verification, error) {
	if purpose != "" {
		if scoped, ok := repository.(PurposeScopedActiveRepository); ok {
			return scoped.GetActiveByRecipientAndPurpose(ctx, organizationID, recipient, verificationType, purpose)
		}
	}
	return repository.GetActiveByRecipient(ctx, organizationID, recipient, verificationType)
}

// findActiveVerification returns the pending verification matched by code.
// New rows store a salted digest; legacy rows still carry the six-digit code
// and remain readable until their TTL expires. Provider-managed SMS senders
// store an empty code and check upstream; an approved code is then persisted
// as a digest so later checks take the normal path.
func (s Service) findActiveVerification(ctx context.Context, organizationID, verificationType, recipient, code, purpose string, bindings ...string) (verification *verificationsdomain.Verification, err error) {
	expectedUserID, expectedApplicationID := "", ""
	if len(bindings) > 0 {
		expectedUserID = strings.TrimSpace(bindings[0])
	}
	if len(bindings) > 1 {
		expectedApplicationID = strings.TrimSpace(bindings[1])
	}
	repository := s.UOW.Verifications()
	pending, err := GetActiveByRecipientForPurpose(ctx, repository, organizationID, recipient, verificationType, purpose)
	if err != nil {
		return nil, err
	}
	// Do not reject merely because the newest pending row belongs to another
	// flow: several valid codes for different purposes can coexist for one
	// recipient. Direct digest/legacy lookup below selects the row matching the
	// presented code, and this deferred guard enforces its purpose afterwards.
	defer func() {
		if err == nil && (verification == nil || !verificationsdomain.PurposeMatches(verification.Purpose, purpose)) {
			verification = nil
			err = apperrors.NewNotFound("verification not found or expired")
		}
	}()

	algorithm, err := s.verificationDeriveAlgorithm(ctx, pending.OrganizationID)
	if err != nil {
		return nil, err
	}
	pepper, err := s.verificationPepper()
	if err != nil {
		return nil, err
	}
	expectedDigest, err := verificationCodeDigest(algorithm, pepper,
		pending.OrganizationID, verificationType, recipient, code)
	if err != nil {
		return nil, err
	}
	verification, err = GetActiveByRecipientAndCodeForBindings(ctx, repository, organizationID, recipient, expectedDigest, verificationType, purpose, expectedUserID, expectedApplicationID)
	if err == nil {
		if constantTimeEqual(verification.Code, expectedDigest) {
			return verification, nil
		}
		return nil, apperrors.NewNotFound("verification not found or expired")
	}
	if !isVerificationNotFound(err) {
		return nil, err
	}
	digestErr := err

	// Root-key rotation window: a digest issued moments before the rotation is
	// still inside its ten-minute TTL. Trial the retired generations in
	// CURRENT → PREVIOUS → LEGACY order. The issuance digest was already
	// queried above, so skip the candidate that reproduces it.
	candidates, candidatesErr := s.verificationPepperCandidates()
	if candidatesErr != nil {
		return nil, candidatesErr
	}
	for _, candidate := range candidates {
		rotatedDigest, digestBuildErr := verificationCodeDigest(algorithm, candidate.pepper,
			pending.OrganizationID, verificationType, recipient, code)
		if digestBuildErr != nil {
			return nil, digestBuildErr
		}
		if rotatedDigest == expectedDigest {
			continue
		}
		rotated, lookupErr := GetActiveByRecipientAndCodeForBindings(ctx, repository, organizationID, recipient, rotatedDigest, verificationType, purpose, expectedUserID, expectedApplicationID)
		if lookupErr != nil {
			if !isVerificationNotFound(lookupErr) {
				return nil, lookupErr
			}
			continue
		}
		if !constantTimeEqual(rotated.Code, rotatedDigest) {
			return nil, apperrors.NewNotFound("verification not found or expired")
		}
		recordVerificationPepperRotationHit(candidate.generation, verificationType)
		auditVerificationPepperRotation(ctx, rotated, verificationType, candidate.generation)
		return rotated, nil
	}

	// Compatibility for rows written before digest storage. Only values without
	// a known digest prefix can match here; expired rows fall out naturally.
	legacy, legacyErr := GetActiveByRecipientAndCodeForBindings(ctx, repository, organizationID, recipient, code, verificationType, purpose, expectedUserID, expectedApplicationID)
	if legacyErr == nil {
		if constantTimeEqual(legacy.Code, code) {
			return legacy, nil
		}
		return nil, apperrors.NewNotFound("verification not found or expired")
	}
	if !isVerificationNotFound(legacyErr) {
		return nil, legacyErr
	}

	if verificationType != VerificationTypePhone || s.SenderResolver == nil || pending.Code != "" {
		return nil, digestErr
	}
	// Provider-managed verification has no code to look up, so it necessarily
	// selects the newest pending row. Keep the flow check for that path only.
	if !verificationsdomain.PurposeMatches(pending.Purpose, purpose) {
		return nil, apperrors.NewNotFound("verification not found or expired")
	}
	// Provider-managed verification must query the same provider account that
	// delivered the code, so replay the application binding recorded at send
	// time instead of always using the organization default.
	applicationID := ""
	if reader, ok := repository.(verificationBindingReader); ok {
		if recorded, _, readErr := reader.ApplicationBinding(ctx, pending.ID); readErr == nil {
			applicationID = recorded
		}
	}
	_, sender, resolveErr := s.resolveSender(ctx, pending.OrganizationID, applicationID, VerificationTypePhone)
	if resolveErr != nil {
		return nil, digestErr
	}
	verifier, ok := smsCodeVerifier(sender)
	if !ok {
		return nil, digestErr
	}
	approved, checkErr := verifier.CheckCode(ctx, recipient, code)
	if checkErr != nil {
		return nil, checkErr
	}
	if !approved {
		return nil, digestErr
	}
	if updateErr := repository.UpdateCode(ctx, pending.ID, expectedDigest); updateErr != nil {
		return nil, apperrors.WrapInternal(updateErr, "persist provider-approved verification code")
	}
	pending.Code = expectedDigest
	return pending, nil
}

// resolveOrganizationID accepts either an organization UUID or a slug.
//
// The unauthenticated auth surface is addressed by slug — the login form holds
// `organization.slug` — while `verifications.organization_id` is a UUID column
// whose insert casts with `$N::uuid` (unlike the list queries, which go through
// `guliangiam.resolve_org_id`). Forwarding a slug therefore failed with
// `invalid input syntax for type uuid`. The sibling auth endpoints
// (`/api/v1/auth/captcha`, `/api/v1/auth/captcha-status`) accept either form, so
// this one has to match them.
func (s Service) resolveOrganizationID(ctx context.Context, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}

	if platformuuid.IsValid(trimmed) {
		return trimmed, nil
	}

	organization, err := s.UOW.Organizations().GetBySlugPublic(ctx, trimmed)
	if err != nil {
		return "", apperrors.NewInvalidArgumentf("unknown organization: %s", trimmed)
	}

	return organization.ID, nil
}

func validateSendVerificationCommand(command SendVerificationCommand) error {
	recipient := strings.TrimSpace(command.Recipient)
	if recipient == "" {
		return apperrors.NewInvalidArgument("recipient is required")
	}
	switch command.Type {
	case VerificationTypeEmail, VerificationTypePhone:
		// valid
	default:
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "type must be 'email' or 'phone'", map[string]any{"field": "type", "value": command.Type, "allowed": append([]string{}, verificationTypes...)})
	}
	return nil
}

func validateVerifyCodeCommand(command VerifyCodeCommand) error {
	recipient := strings.TrimSpace(command.Recipient)
	if recipient == "" {
		return apperrors.NewInvalidArgument("recipient is required")
	}
	if strings.TrimSpace(command.Code) == "" {
		return apperrors.NewInvalidArgument("code is required")
	}
	switch command.Type {
	case VerificationTypeEmail, VerificationTypePhone:
		// valid
	default:
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "type must be 'email' or 'phone'", map[string]any{"field": "type", "value": command.Type, "allowed": append([]string{}, verificationTypes...)})
	}
	return nil
}

// generateNumericCode generates a random numeric code of the specified length.
// Each digit is drawn with rejection sampling (crypto/rand.Int) so every digit
// 0-9 has exactly probability 1/10 — byte%10 biased 0-5 by 26/256 vs 25/256
// (BE-A-16).
func generateNumericCode(length int) (string, error) {
	digits := make([]byte, length)
	ten := big.NewInt(10)
	for i := range digits {
		n, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", err
		}
		digits[i] = '0' + byte(n.Int64())
	}
	return string(digits), nil
}

// minSendIntervalSeconds is the server-owned floor between two deliveries to the
// same recipient+channel. The console countdown is advisory; this is the guarantee.
const minSendIntervalSeconds = 60

// enforceResendInterval refuses a resend while the pending code for the recipient
// is younger than the floor. The pending row is the source of truth, so the rule
// holds across replicas and releases as soon as that row is consumed, superseded
// or expired.
func (s Service) enforceResendInterval(ctx context.Context, organizationID, recipient, verificationType string) error {
	pending, err := s.UOW.Verifications().GetActiveByRecipient(ctx, organizationID, recipient, verificationType)
	if err != nil {
		if isVerificationNotFound(err) {
			return nil
		}
		return err
	}
	if pending == nil || pending.CreatedAt.IsZero() {
		return nil
	}
	remaining := time.Duration(minSendIntervalSeconds)*time.Second - s.Clock.Now().UTC().Sub(pending.CreatedAt.UTC())
	if remaining <= 0 {
		return nil
	}
	seconds := int(remaining / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	return apperrors.WithRetryAfterSeconds(
		apperrors.NewTooManyRequests("verification code was sent too recently, please wait before requesting another"),
		seconds,
	)
}

// supersedePendingVerifications marks every still-pending code for the
// recipient+type as superseded before a new code is stored. The loop is
// bounded: each iteration retires one row, and a concurrent consumption
// (NotFound on the pending-guarded update) simply moves on.
func (s Service) supersedePendingVerifications(ctx context.Context, organizationID, verificationType, recipient string) error {
	const maxSupersedeIterations = 20
	for i := 0; i < maxSupersedeIterations; i++ {
		pending, err := s.UOW.Verifications().GetActiveByRecipient(ctx, organizationID, recipient, verificationType)
		if err != nil {
			if isVerificationNotFound(err) {
				return nil
			}
			return err
		}
		if pending == nil {
			return nil
		}
		if err := s.UOW.Verifications().UpdateStatus(ctx, pending.ID, "superseded"); err != nil {
			if isVerificationNotFound(err) {
				continue
			}
			return err
		}
	}
	return nil
}

// IsVerificationCodeValid checks if a verification code is valid without consuming it.
// This is used by the auth service for MFA and login flows.
func (s Service) IsVerificationCodeValid(ctx context.Context, verificationType, recipient, code string) bool {
	verification, err := s.findActiveVerification(ctx, "", verificationType, strings.TrimSpace(recipient), strings.TrimSpace(code), verificationsdomain.PurposeGeneral)
	if err != nil {
		return false
	}
	return verification != nil
}

// ConsumeVerificationCode validates and marks a verification code as used.
// It enforces rate limiting: 3 failed attempts invalidate the code.
func (s Service) ConsumeVerificationCode(ctx context.Context, verificationType, recipient, code string) error {
	return s.consumeVerificationCode(ctx, "", "", verificationType, recipient, code, "", verificationsdomain.PurposeGeneral)
}

// ConsumeVerificationCodeWithClientIP is the login entry point: it adds the
// per-IP budget and refuses a code that belongs to a different organization
// than the tenant resolved from the login request.
func (s Service) ConsumeVerificationCodeWithClientIP(ctx context.Context, organizationID, verificationType, recipient, code, clientIP string) error {
	return s.consumeVerificationCode(ctx, strings.TrimSpace(organizationID), "",
		verificationType, recipient, code, strings.TrimSpace(clientIP), verificationsdomain.PurposeGeneral)
}

// ConsumeVerificationCodeForPurpose is the internal entry for a fixed business
// flow. Callers must not derive purpose from an end-user request field.
func (s Service) ConsumeVerificationCodeForPurpose(ctx context.Context, organizationID, verificationType, recipient, code, clientIP, purpose string) error {
	return s.consumeVerificationCode(ctx, strings.TrimSpace(organizationID), "",
		verificationType, recipient, code, strings.TrimSpace(clientIP), purpose)
}

// ConsumeVerificationCodeForPurposeAndApplication additionally rejects a code
// issued for another explicit application. Empty applicationID preserves
// organization-level recovery compatibility.
func (s Service) ConsumeVerificationCodeForPurposeAndApplication(ctx context.Context, organizationID, applicationID, verificationType, recipient, code, clientIP, purpose string) error {
	return s.consumeVerificationCode(ctx, strings.TrimSpace(organizationID), "",
		verificationType, recipient, code, strings.TrimSpace(clientIP), purpose, applicationID)
}

// ConsumeVerificationCodeForPurposeAndUser additionally requires a non-empty
// stored user binding equal to expectedUserID. It is used by admin/user-specific
// ceremonies so a code for one account cannot verify another account's contact.
func (s Service) ConsumeVerificationCodeForPurposeAndUser(ctx context.Context, organizationID, expectedUserID, verificationType, recipient, code, clientIP, purpose string) error {
	if strings.TrimSpace(expectedUserID) == "" {
		return apperrors.NewInternal("verification user binding is required")
	}
	return s.consumeVerificationCode(ctx, strings.TrimSpace(organizationID), strings.TrimSpace(expectedUserID),
		verificationType, recipient, code, strings.TrimSpace(clientIP), purpose)
}

// ConsumeVerificationCodeForPurposeAndUserTx is the transaction-scoped form
// used by management contact verification, where the profile flag update must
// commit or roll back together with the code claim.
func (s Service) ConsumeVerificationCodeForPurposeAndUserTx(ctx context.Context, tx uow.AuthUoW, organizationID, expectedUserID, verificationType, recipient, code, clientIP, purpose string) error {
	if strings.TrimSpace(expectedUserID) == "" {
		return apperrors.NewInternal("verification user binding is required")
	}
	if tx == nil {
		return s.ConsumeVerificationCodeForPurposeAndUser(ctx, organizationID, expectedUserID, verificationType, recipient, code, clientIP, purpose)
	}
	scoped := s
	scoped.UOW = tx
	scoped.organizationTxActive = true
	verification, err := scoped.matchIssuedCode(ctx, strings.TrimSpace(organizationID), expectedUserID, verificationType, recipient, code, clientIP, purpose)
	if err != nil {
		return err
	}
	return tx.Verifications().UpdateStatus(ctx, verification.ID, "consumed")
}

func (s Service) consumeVerificationCode(ctx context.Context, organizationID, expectedUserID, verificationType, recipient, code, clientIP, purpose string, applicationIDs ...string) error {
	expectedApplicationID := ""
	if len(applicationIDs) > 0 {
		expectedApplicationID = applicationIDs[0]
	}
	return s.runInOrganization(ctx, organizationID, func(ctx context.Context, scoped Service) error {
		verification, err := scoped.matchIssuedCode(ctx, organizationID, expectedUserID, verificationType, recipient, code, clientIP, purpose, expectedApplicationID)
		if err != nil {
			return err
		}

		if err := scoped.UOW.Verifications().UpdateStatus(ctx, verification.ID, "consumed"); err != nil {
			return err
		}

		// Clear failed attempts on success
		if scoped.RateLimiter != nil {
			scoped.RateLimiter.ResetAttemptsScoped(organizationID, verificationType, strings.TrimSpace(recipient))
		}
		return nil
	})
}

// FormatVerificationCode is a helper to format code for display/debugging.
func FormatVerificationCode(code string) string {
	if len(code) == 6 {
		return fmt.Sprintf("%s-%s", code[:3], code[3:])
	}
	return code
}
