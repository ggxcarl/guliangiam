package auth

import (
	"context"
	"log/slog"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	"github.com/guliangiam/guliangiam/internal/platform/auditdenial"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/mfatotp"
	audit "github.com/guliangiam/guliangiam/internal/platform/outbox/providers/audit"
)

func enabledVerifiedMfaMethods(user *userdomain.User) []userdomain.UserMfaMethod {
	methods := make([]userdomain.UserMfaMethod, 0, len(user.MfaMethods))
	for _, method := range user.MfaMethods {
		if !method.Enabled || !method.Verified {
			continue
		}
		methods = append(methods, method)
	}

	return methods
}

func requiredMfaSetupTypes(organization *orgdomain.Organization, user *userdomain.User) []string {
	if !organizationRequiresMfa(organization) {
		return nil
	}
	if len(enabledVerifiedMfaMethods(user)) > 0 {
		return nil
	}

	preferred := normalizeSetupMfaType(user.PreferredMfaType)
	if preferred != "" {
		return []string{preferred}
	}

	return []string{keyApp}
}

func organizationRequiresMfa(organization *orgdomain.Organization) bool {
	if organization == nil || len(organization.Security.MfaPolicy) == 0 {
		return false
	}

	required, ok := organization.Security.MfaPolicy["required"]
	if !ok {
		return false
	}

	switch typed := required.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case float64:
		return typed != 0
	default:
		return false
	}
}

func normalizeSetupMfaType(methodType string) string {
	switch strings.TrimSpace(methodType) {
	case "totp":
		return keyApp
	case keyApp, contactEmail, contactSMS, "radius", contactPush:
		return strings.TrimSpace(methodType)
	default:
		return ""
	}
}

func requiresMfaVerification(now time.Time, user *userdomain.User) bool {
	if user.MfaRememberDeadline == nil {
		return true
	}

	return !user.MfaRememberDeadline.After(now)
}

func hasMfaVerificationAttempt(command LoginCommand) bool {
	return command.Passcode != "" || strings.TrimSpace(command.RecoveryCode) != "" || strings.TrimSpace(command.MfaType) == contactPush
}

type loginMfaVerificationResult struct {
	Completed bool
	Response  LoginResponse
	// Failure carries the rejected attempt that has to be committed after the
	// login transaction rolls back.
	Failure *mfaChallengeFailure
}

const maxMfaAttempts = 5

func verifyLoginMfa(ctx context.Context, tx appuow.UnitOfWork, command LoginCommand, organization *orgdomain.Organization, user *userdomain.User, challenge *mfachallengedomain.Challenge, methods []userdomain.UserMfaMethod, now time.Time, pushNotifier PushNotifier) (loginMfaVerificationResult, error) {
	return verifyLoginMfaInternal(ctx, tx, command, organization, user, challenge, methods, now, pushNotifier, nil)
}

func verifyLoginMfaWithRadiusProof(ctx context.Context, tx appuow.UnitOfWork, command LoginCommand, organization *orgdomain.Organization, user *userdomain.User, challenge *mfachallengedomain.Challenge, methods []userdomain.UserMfaMethod, now time.Time, pushNotifier PushNotifier, radiusProof *radiusLoginProof) (loginMfaVerificationResult, error) {
	return verifyLoginMfaInternal(ctx, tx, command, organization, user, challenge, methods, now, pushNotifier, radiusProof)
}

func verifyLoginMfaInternal(ctx context.Context, tx appuow.UnitOfWork, command LoginCommand, organization *orgdomain.Organization, user *userdomain.User, challenge *mfachallengedomain.Challenge, methods []userdomain.UserMfaMethod, now time.Time, pushNotifier PushNotifier, radiusProof *radiusLoginProof) (loginMfaVerificationResult, error) {
	reservedAttempt := radiusProof != nil && challenge != nil &&
		challenge.FailedAttempts == radiusProof.reservedAttempts && challenge.Revision == radiusProof.reservationRevision
	applicationID := ""
	if challenge != nil {
		applicationID = challenge.ApplicationID
	}
	if challenge != nil && challenge.FailedAttempts >= maxMfaAttempts && !reservedAttempt {
		// The delete is applied after the rollback; the marker only records the
		// intent so the row cannot survive a rejected login transaction.
		return loginMfaVerificationResult{Failure: &mfaChallengeFailure{
			ChallengeID: challenge.ID,
			Now:         now,
			Exhausted:   true,
		}}, apperrors.NewForbidden("too many failed MFA attempts, please start a new login")
	}

	if recoveryCode := strings.TrimSpace(command.RecoveryCode); recoveryCode != "" {
		if err := verifyRecoveryCode(user, recoveryCode); err != nil {
			failure := mfaFailureOf(challenge, mfaTypeRecovery, now)
			recordMfaFailure(challenge, now)
			return loginMfaVerificationResult{Failure: failure}, err
		}
		applyMfaRememberDeadline(command, organization, user, now)
		return loginMfaVerificationResult{Completed: true}, nil
	}

	mfaType := resolveRequestedMfaType(command.MfaType, user.PreferredMfaType, methods)
	if mfaType == "" {
		return loginMfaVerificationResult{}, apperrors.NewInvalidArgument("mfaType is required when passcode is provided")
	}
	if !containsMethodType(methods, mfaType) {
		return loginMfaVerificationResult{}, apperrors.NewUnauthorized("requested mfaType is not available for the user")
	}

	if !isSupportedMfaType(mfaType) {
		return loginMfaVerificationResult{}, apperrors.NewInvalidArgumentf("unsupported mfa type %q", mfaType)
	}

	passcode := command.Passcode
	if mfaType != mfaTypeRadius {
		passcode = strings.TrimSpace(passcode)
	}
	if passcode == "" && mfaType != mfaTypePush {
		return loginMfaVerificationResult{}, apperrors.NewInvalidArgument("missing passcode or recoveryCode")
	}

	switch mfaType {
	case mfaTypeTotp:
		matchedAt, err := verifyTotpPasscodeStep(user.TotpSecret, passcode, now)
		if err != nil {
			return rejectMfaAttempt(challenge, mfaTypeTotp, now, err)
		}
		if totpCodeReplayed(userMfaMethod(user, mfaTypeTotp), matchedAt) {
			return rejectMfaAttempt(challenge, mfaTypeTotp, now, apperrors.NewUnauthorized("invalid mfa passcode"))
		}
		if totpResyncRequired(challenge, matchedAt) {
			return rejectMfaAttempt(challenge, mfaTypeTotp, now, apperrors.NewUnauthorized("invalid mfa passcode"))
		}
	case mfaTypeEmail:
		if err := verifyEmailPasscodeWithIP(ctx, tx.Users(), organization, user, passcode, applicationID, command.IPAddress, tx.Verifications()); err != nil {
			return rejectMfaAttempt(challenge, mfaTypeEmail, now, err)
		}
	case mfaTypeSms:
		if err := verifySmsPasscodeWithIP(ctx, tx.Users(), organization, user, passcode, applicationID, command.IPAddress, tx.Verifications()); err != nil {
			return rejectMfaAttempt(challenge, mfaTypeSms, now, err)
		}
	case mfaTypeRadius:
		if radiusProof == nil {
			return rejectMfaAttempt(challenge, mfaTypeRadius, now, apperrors.NewUnauthorized("radius mfa proof is missing"))
		}
		if err := verifyRadiusLoginProof(ctx, tx, radiusProof, user, challenge); err != nil {
			failure := mfaFailureOf(challenge, mfaTypeRadius, now)
			if failure != nil {
				failure.AlreadyReserved = true
			}
			return loginMfaVerificationResult{Failure: failure}, err
		}
	case mfaTypePush:
		result, err := verifyPushMfa(ctx, tx, organization, challenge, user, methods, now, pushNotifier, command.IPAddress)
		if err != nil {
			return loginMfaVerificationResult{}, err
		}
		if result.Completed {
			applyMfaRememberDeadline(command, organization, user, now)
		}
		return result, nil
	default:
		return loginMfaVerificationResult{}, apperrors.NewInvalidArgumentf("mfa passcode verification for type %q is not implemented", mfaType)
	}

	markMfaMethodUsed(user, mfaType, now)
	applyMfaRememberDeadline(command, organization, user, now)
	return loginMfaVerificationResult{Completed: true}, nil
}

func verifyEmailPasscode(ctx context.Context, users userdomain.Repository, organization *orgdomain.Organization, user *userdomain.User, passcode string, applicationID string, verificationRepos ...verificationsdomain.Repository) error {
	return verifyEmailPasscodeWithIP(ctx, users, organization, user, passcode, applicationID, "", verificationRepos...)
}

func verifyEmailPasscodeWithIP(ctx context.Context, users userdomain.Repository, organization *orgdomain.Organization, user *userdomain.User, passcode, applicationID, clientIP string, verificationRepos ...verificationsdomain.Repository) error {
	dest := strings.TrimSpace(user.Profile.Email)
	if dest == "" {
		return apperrors.NewUnauthorized("email mfa is not configured for the user")
	}
	organizationID := ""
	if organization != nil {
		organizationID = organization.ID
	}
	if !verificationIPAllowed(clientIP) || !verificationAttemptAllowed(organizationID, verificationTypeEmail, dest) {
		return apperrors.NewTooManyRequests("too many failed attempts, please request a new code")
	}
	unique, err := loginContactIsUnique(ctx, users, organizationID, verificationTypeEmail, dest, user)
	if err != nil {
		return err
	}
	if !unique {
		recordVerificationMatchFailure(organizationID, verificationTypeEmail, dest, clientIP)
		return apperrors.NewUnauthorized("invalid mfa passcode")
	}
	if len(verificationRepos) > 0 && verificationRepos[0] != nil {
		return verifyEmailCodeWithRepoForPurpose(ctx, verificationRepos[0], organizationID, dest, passcode, verificationsdomain.PurposeMFA, applicationID)
	}
	return verifyEmailCode(ctx, organizationID, dest, passcode, verificationsdomain.PurposeMFA, applicationID)
}

func verifySmsPasscode(ctx context.Context, users userdomain.Repository, organization *orgdomain.Organization, user *userdomain.User, passcode string, applicationID string, verificationRepos ...verificationsdomain.Repository) error {
	return verifySmsPasscodeWithIP(ctx, users, organization, user, passcode, applicationID, "", verificationRepos...)
}

func verifySmsPasscodeWithIP(ctx context.Context, users userdomain.Repository, organization *orgdomain.Organization, user *userdomain.User, passcode, applicationID, clientIP string, verificationRepos ...verificationsdomain.Repository) error {
	phone := strings.TrimSpace(user.Profile.Phone)
	if phone == "" {
		return apperrors.NewUnauthorized("sms mfa is not configured for the user")
	}
	organizationID := ""
	if organization != nil {
		organizationID = organization.ID
	}
	if !verificationIPAllowed(clientIP) || !verificationAttemptAllowed(organizationID, verificationTypePhone, phone) {
		return apperrors.NewTooManyRequests("too many failed attempts, please request a new code")
	}
	unique, err := loginContactIsUnique(ctx, users, organizationID, verificationTypePhone, phone, user)
	if err != nil {
		return err
	}
	if !unique {
		recordVerificationMatchFailure(organizationID, verificationTypePhone, phone, clientIP)
		return apperrors.NewUnauthorized("invalid mfa passcode")
	}
	if len(verificationRepos) > 0 && verificationRepos[0] != nil {
		return verifySmsCodeWithRepoForPurpose(ctx, verificationRepos[0], organizationID, phone, user.Profile.CountryCode, passcode, verificationsdomain.PurposeMFA, applicationID)
	}
	return verifySmsCode(ctx, organizationID, phone, user.Profile.CountryCode, passcode, verificationsdomain.PurposeMFA, applicationID)
}

func verifyPushMfa(ctx context.Context, tx appuow.UnitOfWork, organization *orgdomain.Organization, challenge *mfachallengedomain.Challenge, user *userdomain.User, methods []userdomain.UserMfaMethod, now time.Time, pushNotifier PushNotifier, ipAddress string) (loginMfaVerificationResult, error) {
	if challenge == nil {
		return loginMfaVerificationResult{}, apperrors.NewInvalidArgument("push mfa requires challengeId")
	}
	if (challenge.State == mfachallengedomain.StateApproved || challenge.State == mfachallengedomain.StatePushPending) && challenge.MethodType != mfaTypePush {
		return loginMfaVerificationResult{}, invalidChallengeError()
	}
	if challenge.State == mfachallengedomain.StateApproved {
		markMfaMethodUsed(user, contactPush, now)
		return loginMfaVerificationResult{Completed: true}, nil
	}
	if challenge.State == mfachallengedomain.StatePushPending {
		return loginMfaVerificationResult{Response: toMfaRequiredLoginResponse(organization, user, user.PreferredMfaType, methods, challenge.ID, challenge.State, challenge.ExpiresAt)}, nil
	}
	if challenge.State == mfachallengedomain.StateRejected {
		return loginMfaVerificationResult{}, apperrors.NewUnauthorized("push approval rejected")
	}

	receiver := strings.TrimSpace(user.MfaPushReceiver)
	if receiver == "" {
		return loginMfaVerificationResult{}, apperrors.NewUnauthorized("push mfa receiver is not configured for the user")
	}
	providerID := strings.TrimSpace(user.MfaPushProvider)
	if providerID == "" {
		return loginMfaVerificationResult{}, apperrors.NewUnauthorized("push mfa provider is not configured for the user")
	}

	if _, err := resolvePushProvider(ctx, tx, providerID, challenge.OrganizationID); err != nil {
		return loginMfaVerificationResult{}, err
	}

	challenge.State = mfachallengedomain.StatePushPending
	challenge.MethodType = contactPush
	challenge.UpdatedAt = now
	challenge.Revision++
	if err := tx.MfaChallenges().Update(ctx, challenge); err != nil {
		return loginMfaVerificationResult{}, err
	}
	if err := enqueuePushMfaNotification(ctx, tx, challenge, user, now, ipAddress); err != nil {
		return loginMfaVerificationResult{}, err
	}

	return loginMfaVerificationResult{Response: toMfaRequiredLoginResponse(organization, user, user.PreferredMfaType, methods, challenge.ID, challenge.State, challenge.ExpiresAt)}, nil
}

func resolveRequestedMfaType(requested, preferred string, methods []userdomain.UserMfaMethod) string {
	requested = strings.TrimSpace(requested)
	if requested != "" {
		return requested
	}
	if preferred != "" && containsMethodType(methods, preferred) {
		return preferred
	}
	if len(methods) == 0 {
		return ""
	}
	return methods[0].MethodType
}

func containsMethodType(methods []userdomain.UserMfaMethod, methodType string) bool {
	for _, method := range methods {
		if method.MethodType == methodType {
			return true
		}
	}
	return false
}

func isSupportedMfaType(methodType string) bool {
	switch methodType {
	case mfaTypeTotp, mfaTypeEmail, mfaTypeSms, mfaTypeRadius, mfaTypePush:
		return true
	default:
		return false
	}
}

const (
	totpPeriod              = mfatotp.Period
	totpResyncAfterFailures = 3
)

// verifyTotpPasscode keeps the historical signature for existing callers and
// tests; TOTP-specific replay/resync logic uses verifyTotpPasscodeStep.
func verifyTotpPasscode(secret, passcode string, now time.Time) error {
	_, err := verifyTotpPasscodeStep(secret, passcode, now)
	return err
}

// verifyTotpPasscodeStep validates the passcode against the current window and
// its two neighbours (skew 1) and returns the matched window start. Returning
// the window lets callers reject replayed codes without a new user-level column.
func verifyTotpPasscodeStep(secret, passcode string, now time.Time) (time.Time, error) {
	if strings.TrimSpace(secret) == "" {
		return time.Time{}, apperrors.NewUnauthorized("totp is not configured for the user")
	}

	step, ok, err := matchTotpStep(secret, passcode, now)
	if err != nil {
		return time.Time{}, err
	}
	if !ok {
		return time.Time{}, apperrors.NewUnauthorized("invalid mfa passcode")
	}
	return totpStepStart(step), nil
}

// matchTotpStep returns the time-step that produced the passcode. The shared
// mfatotp implementation is also used by enrollment, so both paths accept the
// same ±1 window.
func matchTotpStep(secret, passcode string, now time.Time) (int64, bool, error) {
	return mfatotp.MatchStep(secret, passcode, now)
}

func totpStepStart(step int64) time.Time {
	return mfatotp.StepStart(step)
}

func userMfaMethod(user *userdomain.User, methodType string) *userdomain.UserMfaMethod {
	for index := range user.MfaMethods {
		if user.MfaMethods[index].MethodType == methodType {
			return &user.MfaMethods[index]
		}
	}
	return nil
}

// totpCodeReplayed reports whether the matched window was already consumed.
// A code stays valid for its own window plus skew, so the check covers the
// matched window and the following one.
func totpCodeReplayed(method *userdomain.UserMfaMethod, matchedAt time.Time) bool {
	if method == nil {
		return false
	}
	return mfatotp.Replayed(method.LastUsedAt, matchedAt)
}

// totpResyncRequired implements the controlled re-sync gate: once the login
// challenge has failed totpResyncAfterFailures times, only a code from a later
// window than the last failure is accepted. This forces the client clock/window
// to advance instead of replaying the same drifting code.
func totpResyncRequired(challenge *mfachallengedomain.Challenge, matchedAt time.Time) bool {
	if challenge == nil || challenge.FailedAttempts < totpResyncAfterFailures {
		return false
	}
	lastFailureStep := challenge.UpdatedAt.UTC().Unix() / int64(totpPeriod/time.Second)
	return !matchedAt.After(totpStepStart(lastFailureStep))
}

// rejectMfaAttempt counts one rejected attempt in memory and returns the error
// together with the sidecar that persistMfaChallengeFailure commits after the
// embed failure is compensated after the login transaction rolls back.
func rejectMfaAttempt(challenge *mfachallengedomain.Challenge, methodType string, now time.Time, cause error) (loginMfaVerificationResult, error) {
	failure := mfaFailureOf(challenge, methodType, now)
	recordMfaFailure(challenge, now)
	return loginMfaVerificationResult{Failure: failure}, cause
}

// emitTotpResyncAudit records the transition into controlled re-sync. The
// payload deliberately carries no passcode or secret material. When the
// transactional embed fails, the event is forwarded to the denial audit
// recorder so the transition is not lost with the rolled back transaction.
func emitTotpResyncAudit(ctx context.Context, tx appuow.UnitOfWork, challenge *mfachallengedomain.Challenge) {
	if tx == nil {
		return
	}
	if err := audit.EmbedAuditEvent(clock.SystemClock{}, tx, ctx,
		"", "", "auth", "", "",
		challenge.OrganizationID, challenge.UserID,
		"mfa.totp.resync_required", "mfa_challenge", challenge.ID,
		"mfa", "mfa.totp.resync_required",
		map[string]any{"challengeId": challenge.ID, "methodType": mfaTypeTotp},
	); err != nil {
		slog.WarnContext(ctx, "failed to embed totp resync audit", "challenge_id", challenge.ID, "error", err)
		auditdenial.Record(ctx, auditdenial.Event{
			OrganizationID: challenge.OrganizationID,
			ActorID:        challenge.UserID,
			Action:         "mfa.totp.resync_required",
			ResourceType:   "mfa_challenge",
			ResourceID:     challenge.ID,
			Reason:         "audit embed unavailable",
			Metadata:       map[string]any{"challengeId": challenge.ID, "methodType": mfaTypeTotp},
		})
	}
}

func verifyRecoveryCode(user *userdomain.User, recoveryCode string) error {
	for index, hash := range user.RecoveryCodeHashes {
		ok, err := crypto.VerifyClientSecret(recoveryCode, hash)
		if err != nil {
			return apperrors.WrapInternalf(err, "verify recovery code")
		}
		if !ok {
			continue
		}
		user.RecoveryCodeHashes = append(user.RecoveryCodeHashes[:index], user.RecoveryCodeHashes[index+1:]...)
		return nil
	}
	return apperrors.NewUnauthorized("invalid recovery code")
}

func markMfaMethodUsed(user *userdomain.User, methodType string, usedAt time.Time) {
	for index := range user.MfaMethods {
		if user.MfaMethods[index].MethodType == methodType && user.MfaMethods[index].Enabled && user.MfaMethods[index].Verified {
			user.MfaMethods[index].LastUsedAt = &usedAt
			return
		}
	}
}

func applyMfaRememberDeadline(command LoginCommand, organization *orgdomain.Organization, user *userdomain.User, now time.Time) {
	if !command.EnableMfaRemember {
		return
	}

	// 唯一来源是 organization_settings.mfa_remember_in_hours 列：组织管理详情页
	// 写它，Initiate 与 mfa_required 响应也读它，三条路径必须同源才能闭环。
	if hours := mfaRememberInHours(organization); hours > 0 {
		deadline := now.Add(time.Duration(hours) * time.Hour)
		user.MfaRememberDeadline = &deadline
	}
}

// mfaRememberInHours is the single reader of the organization remember window.
// Zero (or a missing organization) disables the remember-this-device grant.
func mfaRememberInHours(organization *orgdomain.Organization) int64 {
	if organization == nil {
		return 0
	}
	if hours := int64(organization.Settings.MfaRememberInHours); hours > 0 {
		return hours
	}
	return 0
}
