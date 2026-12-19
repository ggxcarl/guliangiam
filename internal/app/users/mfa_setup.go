package users

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guliangiam/guliangiam/internal/app/mfa"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	sessionsdomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/mfatotp"
	"github.com/guliangiam/guliangiam/internal/platform/phonefmt"
)

type InitiateUserMfaSetupCommand struct {
	OrganizationID string
	UserID         string
	MfaType        string
	ProviderID     string
}

type InitiateUserMfaSetupResult struct {
	Secret             string
	URL                string
	RecoveryCodes      []string
	CountryCode        string
	MfaRememberInHours int64
}

type VerifyUserMfaSetupCommand struct {
	OrganizationID string
	UserID         string
	MfaType        string
	Passcode       string
	Secret         string
	Dest           string
	CountryCode    string
}

type EnableUserMfaSetupCommand struct {
	OrganizationID string
	UserID         string
	MfaType        string
	Secret         string
	Dest           string
	CountryCode    string
	RecoveryCodes  []string
	// Passcode is the proof of possession collected by the setup ceremony.
	// Enabling only flips Verified=true after this value is checked server-side.
	Passcode          string
	PreviousSessionID string // S9-sensitive: callers own opaque session, rotated on MFA enable
}

func (s *Service) InitiateUserMfaSetup(ctx context.Context, command InitiateUserMfaSetupCommand) (*InitiateUserMfaSetupResult, error) {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return nil, err
	}
	if err := validateInitiateUserMfaSetupCommand(command); err != nil {
		return nil, err
	}

	setupType, _, err := normalizeUserMfaSetupType(command.MfaType)
	if err != nil {
		return nil, err
	}

	user, err := s.UOW.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
	if err != nil {
		return nil, err
	}
	disabled, organization, err := s.resolveMfaPolicyWith(ctx, s.UOW.Organizations(), effectiveUserOrganizationID(user.OrganizationID, command.OrganizationID))
	if err != nil {
		return nil, err
	}
	if err := ensureMfaMethodNotDisabled(setupType, disabled); err != nil {
		return nil, err
	}

	issuer := ""
	accountName := user.Username
	if organization != nil {
		if strings.TrimSpace(organization.DisplayName) != "" {
			issuer = organization.DisplayName
		} else {
			issuer = organization.Slug
		}
		accountName = fmt.Sprintf("%s/%s", organization.Slug, user.Username)
	}

	props := &mfaSetupProps{MfaType: setupType}
	if setupType == mfaMethodRadius {
		providerID := strings.TrimSpace(command.ProviderID)
		if providerID == "" {
			return nil, apperrors.NewInvalidArgument("RADIUS provider is missing")
		}
		repository, err := s.providerRepository()
		if err != nil {
			return nil, err
		}
		if _, err := mfa.ResolveRadiusProvider(ctx, repository, providerID, user.OrganizationID); err != nil {
			return nil, err
		}
		props.Secret = providerID
	} else {
		mfaUtil := getMfaUtil(setupType, nil)
		if mfaUtil == nil {
			return nil, unsupportedMfaTypeError(command.MfaType)
		}
		props, err = mfaUtil.Initiate(accountName, issuer)
		if err != nil {
			return nil, err
		}
	}

	recoveryCode, err := s.UUID.NewString()
	if err != nil {
		return nil, err
	}

	rememberHours, _ := userMfaRememberHours(organization)
	return &InitiateUserMfaSetupResult{
		Secret:             strings.TrimSpace(props.Secret),
		URL:                strings.TrimSpace(props.URL),
		RecoveryCodes:      []string{recoveryCode},
		CountryCode:        user.Profile.CountryCode,
		MfaRememberInHours: rememberHours,
	}, nil
}

func (s *Service) VerifyUserMfaSetup(ctx context.Context, command VerifyUserMfaSetupCommand) error {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return err
	}
	if err := validateVerifyUserMfaSetupCommand(command); err != nil {
		return err
	}

	setupType, _, err := normalizeUserMfaSetupType(command.MfaType)
	if err != nil {
		return err
	}

	user, err := s.UOW.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
	if err != nil {
		return err
	}
	if err := s.ensureMfaEnrollmentAllowedWith(ctx, s.UOW.Organizations(), effectiveUserOrganizationID(user.OrganizationID, command.OrganizationID), setupType); err != nil {
		return err
	}

	// The recipient the code was delivered to is resolved server-side, with the
	// same profile fallback the send endpoint offers. Trusting only the request
	// body made 验证 fail with "destination is missing" whenever the console left
	// 接收地址 empty and fell back to the profile address.
	recipient, err := resolveMfaSetupRecipient(user, setupType, command.Dest, command.CountryCode)
	if err != nil {
		return err
	}
	command.Dest = recipient

	config, err := buildUserMfaSetupConfig(setupType, command.Secret, recipient, command.CountryCode)
	if err != nil {
		return err
	}

	var repository providerdomain.Repository
	if setupType == mfaMethodRadius {
		repository, err = s.providerRepository()
		if err != nil {
			return err
		}
	}
	passcode := command.Passcode
	if setupType != mfaMethodRadius {
		passcode = strings.TrimSpace(passcode)
	}
	return s.verifyUserMfaSetupPasscode(ctx, repository, user, setupType, config, passcode, false)
}

func (s *Service) providerRepository() (providerdomain.Repository, error) {
	source, ok := s.UOW.(interface {
		Providers() providerdomain.Repository
	})
	if !ok {
		return nil, apperrors.NewInternal("provider registry repository is unavailable")
	}
	repository := source.Providers()
	if repository == nil {
		return nil, apperrors.NewInternal("provider registry repository is unavailable")
	}
	return repository, nil
}

// verifyUserMfaSetupPasscode dispatches the proof-of-possession check by factor.
// Email/SMS codes are owned by the verification-code service: 验证 matches the
// pending row and 启用 is the step that retires it. Radius proves against the
// provider, TOTP against the shared secret, push against the challenge.
func (s *Service) verifyUserMfaSetupPasscode(
	ctx context.Context,
	repository providerdomain.Repository,
	user *userdomain.User,
	setupType string,
	config *mfaSetupProps,
	passcode string,
	consume bool,
	tx ...appuow.UnitOfWork,
) error {
	organizationID := user.OrganizationID
	switch setupType {
	case mfaMethodRadius:
		resolved, err := mfa.ResolveRadiusProvider(ctx, repository, config.URL, organizationID)
		if err != nil {
			return err
		}
		return mfa.VerifyRadiusCredentials(ctx, resolved, config.Secret, passcode)
	case mfaMethodEmail, mfaMethodSMS:
		channel := verificationChannelForMfaType(setupType)
		check := mfaCodeVerify
		if consume {
			check = mfaCodeConsume
		}
		if user == nil || strings.TrimSpace(user.ID) == "" {
			return apperrors.NewInternal("mfa setup subject is required")
		}
		if consume && mfaCodeConsumeTx != nil && len(tx) > 0 && tx[0] != nil {
			return mfaCodeConsumeTx(ctx, tx[0], organizationID, channel, config.Secret, passcode, user.ID)
		}
		return check(ctx, organizationID, channel, config.Secret, passcode, user.ID)
	}

	verifier, ok := getMfaUtil(setupType, config).(mfaSetupVerifier)
	if !ok {
		return unsupportedMfaTypeError(setupType)
	}
	return verifier.SetupVerify(passcode)
}

// verificationChannelForMfaType maps the factor type to the stored verification
// channel. The table speaks "phone" while the factor is "sms"; forwarding the
// factor type would never match the issued digest.
func verificationChannelForMfaType(setupType string) string {
	if setupType == mfaMethodSMS {
		return "phone"
	}
	return setupType
}

// resolveMfaSetupRecipient returns the address the code must have been delivered
// to. An explicit destination wins; otherwise the profile value for that channel
// is used, matching the send endpoint's fallback, and a phone is normalized to
// E.164 because the stored digest is derived from that spelling.
func resolveMfaSetupRecipient(user *userdomain.User, setupType, dest, countryCode string) (string, error) {
	switch setupType {
	case mfaMethodEmail:
		if trimmed := strings.TrimSpace(dest); trimmed != "" {
			return trimmed, nil
		}
		if user == nil {
			return "", apperrors.NewInvalidArgument("destination is missing")
		}
		profile := strings.TrimSpace(user.Profile.Email)
		if profile == "" {
			return "", apperrors.NewInvalidArgument("destination is missing")
		}
		return profile, nil
	case mfaMethodSMS:
		number := strings.TrimSpace(dest)
		hint := countryCode
		if number == "" && user != nil {
			number = strings.TrimSpace(user.Profile.Phone)
			if strings.TrimSpace(hint) == "" {
				hint = user.Profile.CountryCode
			}
		}
		if number == "" {
			return "", apperrors.NewInvalidArgument("destination is missing")
		}
		return phonefmt.ToE164(number, dialHintForPhone(hint))
	}
	return strings.TrimSpace(dest), nil
}

// dialHintForPhone bridges the profile's ISO 3166-1 selector to the numeric
// calling code phonefmt prefixes with. phonefmt deliberately refuses to
// concatenate an ISO value ("CN138…"), so without this bridge a local profile
// phone could never be re-derived at verify time.
func dialHintForPhone(hint string) string {
	trimmed := strings.TrimSpace(hint)
	if trimmed == "" || phonefmt.IsDialCode(trimmed) {
		return trimmed
	}
	if dial, ok := phonefmt.CallingCode(trimmed); ok {
		return dial
	}
	return trimmed
}

func (s *Service) EnableUserMfaSetup(ctx context.Context, command EnableUserMfaSetupCommand) (string, error) {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return "", err
	}
	if err := validateEnableUserMfaSetupCommand(command); err != nil {
		return "", err
	}

	setupType, storedMethodType, err := normalizeUserMfaSetupType(command.MfaType)
	if err != nil {
		return "", err
	}

	var radiusProof *mfa.RadiusProviderConfig
	if setupType == mfaMethodRadius {
		user, err := s.UOW.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
		if err != nil {
			return "", err
		}
		config, err := buildUserMfaSetupConfig(setupType, command.Secret, command.Dest, command.CountryCode)
		if err != nil {
			return "", err
		}
		repository, err := s.providerRepository()
		if err != nil {
			return "", err
		}
		resolved, err := mfa.ResolveRadiusProvider(ctx, repository, config.URL, user.OrganizationID)
		if err != nil {
			return "", err
		}
		if err := mfa.VerifyRadiusCredentials(ctx, resolved, config.Secret, command.Passcode); err != nil {
			return "", err
		}
		radiusProof = &resolved
	}

	sessionCredential := ""
	err = runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		user, err := tx.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
		if err != nil {
			return err
		}
		disabled, organization, err := s.resolveMfaPolicyWith(ctx, tx.Organizations(), effectiveUserOrganizationID(user.OrganizationID, command.OrganizationID))
		if err != nil {
			return err
		}
		if err := ensureMfaMethodNotDisabled(setupType, disabled); err != nil {
			return err
		}

		// Match the send/verify recipient resolution so 启用 proves the same
		// address the code was delivered to, then re-uses it for the profile
		// mirror below.
		recipient, err := resolveMfaSetupRecipient(user, setupType, command.Dest, command.CountryCode)
		if err != nil {
			return err
		}
		command.Dest = recipient

		// Proof of possession must succeed before any state changes: a failed
		// passcode leaves the factor's verified/enabled state untouched.
		proof, err := s.verifyUserMfaSetupProof(ctx, tx, setupType, storedMethodType, user, command, radiusProof)
		if err != nil {
			return err
		}

		profileChanged, err := applyUserMfaSetupProfile(&user.Profile, setupType, command.Dest, command.CountryCode)
		if err != nil {
			return err
		}

		updatedMethods, err := s.upsertUserMfaSetupMethod(user.MfaMethods, user.ID, storedMethodType, proof.LastUsedAt)
		if err != nil {
			return err
		}
		user.MfaMethods = updatedMethods

		if err := applyUserMfaSetupState(user, setupType, storedMethodType, command.Secret, command.Dest, command.RecoveryCodes); err != nil {
			return err
		}

		// Server-owned mirror: keep the collections MfaItems / MfaAccounts in
		// step with the real factor state so clients never hand-edit them.
		if err := deriveUserMfaCollectionsWithOrganization(ctx, tx, user, organization); err != nil {
			return err
		}

		user.UpdatedAt = s.Clock.Now()
		user.Revision++

		if err := tx.Users().UpdateForOrganization(ctx, user, command.OrganizationID); err != nil {
			return err
		}

		if err := s.embedAuditEvent(
			tx,
			ctx,
			user.OrganizationID,
			"",
			"user.mfa.updated",
			"User",
			user.ID,
			"user",
			"user.mfa.updated",
			map[string]any{},
		); err != nil {
			return err
		}
		if profileChanged {
			user.Profile.UserID = user.ID
			if err := tx.Users().UpdateProfile(ctx, &user.Profile); err != nil {
				return err
			}
		}

		if err := tx.Users().ReplaceMfaMethods(ctx, user.ID, user.MfaMethods); err != nil {
			return err
		}

		// S9-sensitive: enabling MFA elevates assurance — rotate caller session.
		if strings.TrimSpace(command.PreviousSessionID) != "" {
			now := s.Clock.Now().UTC()
			sess, getErr := tx.Sessions().GetByID(ctx, command.PreviousSessionID)
			if getErr != nil {
				// A missing/already unusable caller session has nothing to rotate.
				// Any other read failure means the revocation guarantee cannot be
				// established and must roll back the MFA mutation.
				code := apperrors.FromError(getErr).Code
				if code != apperrors.CodeNotFound && code != apperrors.CodeUnauthorized {
					return apperrors.WrapInternal(getErr, "read previous session for MFA rotation")
				}
			} else if sess != nil {
				if revokeErr := tx.Sessions().Revoke(ctx, command.PreviousSessionID, now); revokeErr != nil {
					code := apperrors.FromError(revokeErr).Code
					if code != apperrors.CodeNotFound && code != apperrors.CodeUnauthorized {
						return apperrors.WrapInternal(revokeErr, "revoke previous session during MFA rotation")
					}
				}
				sessID, idErr := s.UUID.NewString()
				if idErr != nil {
					return apperrors.NewInternal("generate rotated session id")
				}
				sid, sidErr := newSessionSid()
				if sidErr != nil {
					return apperrors.WrapInternal(sidErr, "generate rotated session sid")
				}
				fresh := &sessionsdomain.Session{
					ID:               sessID,
					Sid:              sid,
					UserID:           sess.UserID,
					Username:         sess.Username,
					OrganizationID:   sess.OrganizationID,
					OrganizationSlug: sess.OrganizationSlug,
					ApplicationID:    sess.ApplicationID,
					ApplicationSlug:  sess.ApplicationSlug,
					SessionState:     sessionsdomain.StateActive,
					DeviceInfo:       sess.DeviceInfo,
					IPAddress:        sess.IPAddress,
					UserAgent:        sess.UserAgent,
					ExpiresAt:        now.Add(30 * 24 * time.Hour),
					CreatedAt:        now,
					LastSeenAt:       now,
					UpdatedAt:        now,
					Revision:         1,
					// Rotation must not silently downgrade the caller's existing
					// authentication assurance; enabling the first factor does not
					// by itself imply a completed MFA authentication.
					AuthenticationLevel: sess.AuthenticationLevel,
					AssuranceLevel:      sess.AssuranceLevel,
				}
				credential, issueErr := sessionsdomain.IssueCredential(fresh)
				if issueErr != nil {
					return issueErr
				}
				if cErr := tx.Sessions().Create(ctx, fresh); cErr != nil {
					return cErr
				}
				sessionCredential = credential
			}
		}
		return nil
	})
	return sessionCredential, err
}

func normalizeUserMfaSetupType(raw string) (setupType, method string, err error) {
	trimmed := strings.TrimSpace(raw)
	if !slices.Contains(allowedMfaSetupTypes, trimmed) {
		return "", "", unsupportedMfaTypeError(raw)
	}
	if trimmed == mfaMethodApp || trimmed == mfaMethodTOTP {
		return mfaMethodApp, mfaMethodTOTP, nil
	}
	return trimmed, trimmed, nil
}

// unsupportedMfaTypeError answers 422 for a value outside the MFA type closed
// set; `allowed` comes from the same slice the dispatcher checks.
func unsupportedMfaTypeError(raw string) error {
	return apperrors.NewWithMeta(
		apperrors.CodeUnprocessableEntity,
		"unsupported mfaType",
		map[string]any{
			metaKeyField: "mfaType",
			metaKeyValue: strings.TrimSpace(raw),
			"allowed":    append([]string{}, allowedMfaSetupTypes...),
		},
	)
}

func buildUserMfaSetupConfig(setupType, secret, dest, countryCode string) (*mfaSetupProps, error) {
	config := &mfaSetupProps{MfaType: setupType}
	trimmedSecret := strings.TrimSpace(secret)
	trimmedDest := strings.TrimSpace(dest)
	trimmedCountryCode := strings.TrimSpace(countryCode)

	switch setupType {
	case mfaMethodApp:
		if trimmedSecret == "" {
			return nil, apperrors.NewInvalidArgument("totp secret is missing")
		}
		config.Secret = trimmedSecret
	case mfaMethodEmail:
		if trimmedDest == "" {
			return nil, apperrors.NewInvalidArgument("destination is missing")
		}
		config.Secret = trimmedDest
	case mfaMethodSMS:
		if trimmedDest == "" {
			return nil, apperrors.NewInvalidArgument("destination is missing")
		}
		// An E.164 destination already carries its dial prefix, so the country
		// selector is only required to interpret a bare local number. Demanding
		// it always made 验证 fail with 422 whenever the console sent the
		// profile's E.164 value without a hint.
		if trimmedCountryCode == "" && !phonefmt.IsE164(trimmedDest) {
			return nil, apperrors.NewInvalidArgument("country code is missing")
		}
		config.Secret = trimmedDest
		config.CountryCode = trimmedCountryCode
	case mfaMethodRadius:
		if trimmedDest == "" {
			return nil, apperrors.NewInvalidArgument("RADIUS username is missing")
		}
		if trimmedSecret == "" {
			return nil, apperrors.NewInvalidArgument("RADIUS provider is missing")
		}
		config.Secret = trimmedDest
		config.URL = trimmedSecret
	case mfaMethodPush:
		if trimmedDest == "" {
			return nil, apperrors.NewInvalidArgument("push notification receiver is missing")
		}
		if trimmedSecret == "" {
			return nil, apperrors.NewInvalidArgument("push notification provider is missing")
		}
		config.Secret = trimmedDest
		config.URL = trimmedSecret
	}

	return config, nil
}

// userMfaSetupProof is the server-side proof-of-possession required before a
// factor may be marked verified. LastUsedAt is set only for TOTP so the shared
// replay window used by login also covers enrollment.
type userMfaSetupProof struct {
	LastUsedAt *time.Time
}

// verifyUserMfaSetupProof checks the enrollment passcode with the same
// implementation used at login. It never mutates state, so a rejected passcode
// leaves the factor's verified/enabled flags untouched.
func (s *Service) verifyUserMfaSetupProof(
	ctx context.Context,
	tx appuow.UnitOfWork,
	setupType, storedMethodType string,
	user *userdomain.User,
	command EnableUserMfaSetupCommand,
	verifiedRadius *mfa.RadiusProviderConfig,
) (*userMfaSetupProof, error) {
	config, err := buildUserMfaSetupConfig(setupType, command.Secret, command.Dest, command.CountryCode)
	if err != nil {
		return nil, err
	}

	if setupType == mfaMethodRadius {
		current, err := mfa.ResolveRadiusProvider(ctx, tx.Providers(), config.URL, user.OrganizationID)
		if err != nil {
			return nil, err
		}
		if verifiedRadius == nil || current != *verifiedRadius {
			return nil, apperrors.NewUnauthorized("radius mfa provider configuration changed")
		}
		return &userMfaSetupProof{}, nil
	}

	passcode := strings.TrimSpace(command.Passcode)
	if setupType == mfaMethodApp {
		if passcode == "" {
			return nil, apperrors.NewInvalidArgument("passcode is required")
		}
		step, ok, err := mfatotp.MatchStep(config.Secret, passcode, s.Clock.Now().UTC())
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, apperrors.NewUnauthorized("invalid mfa passcode")
		}
		matchedAt := mfatotp.StepStart(step)
		if existing := findUserMfaMethodByType(user.MfaMethods, storedMethodType); existing != nil && mfatotp.Replayed(existing.LastUsedAt, matchedAt) {
			return nil, apperrors.NewUnauthorized("invalid mfa passcode")
		}
		return &userMfaSetupProof{LastUsedAt: &matchedAt}, nil
	}

	if passcode == "" && setupType != mfaMethodPush {
		return nil, apperrors.NewInvalidArgument("passcode is required")
	}
	if err := s.verifyUserMfaSetupPasscode(ctx, tx.Providers(), user, setupType, config, passcode, true, tx); err != nil {
		return nil, err
	}
	return &userMfaSetupProof{}, nil
}

func findUserMfaMethodByType(methods []userdomain.UserMfaMethod, storedMethodType string) *userdomain.UserMfaMethod {
	for index := range methods {
		if normalizeExistingUserMfaMethodType(methods[index].MethodType) == storedMethodType {
			return &methods[index]
		}
	}
	return nil
}

func applyUserMfaSetupProfile(profile *userdomain.UserProfile, setupType, dest, countryCode string) (bool, error) {
	changed := false
	trimmedDest := strings.TrimSpace(dest)
	trimmedCountryCode := strings.TrimSpace(countryCode)

	switch setupType {
	case mfaMethodEmail:
		existingEmail := strings.TrimSpace(profile.Email)
		if existingEmail == "" {
			if trimmedDest == "" {
				return false, apperrors.NewInvalidArgument("destination is missing")
			}
			profile.Email = trimmedDest
			profile.EmailVerified = true
			changed = true
			break
		}
		// A setup code proves only the destination that received it. Enabling
		// MFA for a different address must not mark the pre-existing profile
		// address as verified; only an exact (case-insensitive) match may flip
		// the flag. The MFA method itself still retains its own proved dest.
		if strings.EqualFold(existingEmail, trimmedDest) && !profile.EmailVerified {
			profile.EmailVerified = true
			changed = true
		}
	case mfaMethodSMS:
		if strings.TrimSpace(profile.Phone) == "" {
			if trimmedDest == "" {
				return false, apperrors.NewInvalidArgument("destination is missing")
			}
			if trimmedCountryCode == "" && !phonefmt.IsE164(trimmedDest) {
				return false, apperrors.NewInvalidArgument("country code is missing")
			}
			profile.Phone = trimmedDest
			profile.CountryCode = trimmedCountryCode
			changed = true
		}
	}

	return changed, nil
}

func applyUserMfaSetupState(user *userdomain.User, setupType, storedMethodType, secret, dest string, recoveryCodes []string) error {
	for _, code := range recoveryCodes {
		trimmed := strings.TrimSpace(code)
		if trimmed == "" {
			continue
		}
		hash, err := crypto.HashClientSecret(trimmed)
		if err != nil {
			return apperrors.WrapInternalf(err, "hash recovery code")
		}
		user.RecoveryCodeHashes = append(user.RecoveryCodeHashes, hash)
	}

	if user.PreferredMfaType == "" {
		user.PreferredMfaType = storedMethodType
	}

	switch setupType {
	case mfaMethodApp:
		trimmedSecret := strings.TrimSpace(secret)
		if trimmedSecret == "" {
			return apperrors.NewInvalidArgument("totp secret is missing")
		}
		user.TotpSecret = trimmedSecret
	case mfaMethodRadius:
		user.MfaRadiusUsername = strings.TrimSpace(dest)
		user.MfaRadiusProvider = strings.TrimSpace(secret)
	case mfaMethodPush:
		user.MfaPushReceiver = strings.TrimSpace(dest)
		user.MfaPushProvider = strings.TrimSpace(secret)
	}

	return nil
}

func (s *Service) upsertUserMfaSetupMethod(methods []userdomain.UserMfaMethod, userID, storedMethodType string, lastUsedAt *time.Time) ([]userdomain.UserMfaMethod, error) {
	updated := make([]userdomain.UserMfaMethod, 0, len(methods)+1)
	replaced := false
	for _, method := range methods {
		if normalizeExistingUserMfaMethodType(method.MethodType) == storedMethodType {
			method.MethodType = storedMethodType
			method.Enabled = true
			method.Verified = true
			if lastUsedAt != nil {
				method.LastUsedAt = lastUsedAt
			}
			if strings.TrimSpace(method.DisplayName) == "" {
				method.DisplayName = userMfaMethodDisplayName(storedMethodType)
			}
			updated = append(updated, method)
			replaced = true
			continue
		}
		updated = append(updated, method)
	}

	if !replaced {
		methodID, err := s.UUID.NewString()
		if err != nil {
			return nil, err
		}
		updated = append(updated, userdomain.UserMfaMethod{
			ID:          methodID,
			UserID:      userID,
			MethodType:  storedMethodType,
			Enabled:     true,
			Verified:    true,
			DisplayName: userMfaMethodDisplayName(storedMethodType),
			LastUsedAt:  lastUsedAt,
		})
	}

	return updated, nil
}

func normalizeExistingUserMfaMethodType(methodType string) string {
	trimmed := strings.TrimSpace(methodType)
	if trimmed == mfaMethodApp {
		return mfaMethodTOTP
	}
	return trimmed
}

func userMfaMethodDisplayName(methodType string) string {
	switch methodType {
	case mfaMethodTOTP:
		return "Authenticator App"
	case mfaMethodEmail:
		return "Email"
	case mfaMethodSMS:
		return "SMS"
	case mfaMethodRadius:
		return "RADIUS"
	case mfaMethodPush:
		return "Push"
	default:
		return strings.ToUpper(methodType)
	}
}

func userMfaRememberHours(organization *orgdomain.Organization) (int64, bool) {
	if organization == nil {
		return 0, false
	}

	hours := int64(organization.Settings.MfaRememberInHours)
	return hours, hours > 0
}
