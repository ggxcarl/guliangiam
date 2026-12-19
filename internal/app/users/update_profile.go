package users

import (
	"context"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/phonefmt"
)

type UpdateUserProfileCommand struct {
	OrganizationID string
	UserID         string
	DisplayName    string
	FirstName      string
	LastName       string
	AvatarURL      string
	Email          string
	Phone          string
	// VerificationCode optionally proves control of a changed email/phone.
	// When present, the contact_binding code must belong to this target user,
	// the exact new recipient and channel, and is consumed in the same
	// transaction as the profile write. Empty preserves the trusted admin edit
	// path; a changed contact still loses its verified flag.
	VerificationCode string
	// VerificationChannel disambiguates email vs phone when the submitted value
	// is semantically unchanged (for example re-verifying an already stored
	// phone or normalizing its formatting). It is optional when exactly one
	// contact changed and must agree with that changed channel.
	VerificationChannel   string
	CountryCode           string
	Region                string
	Location              string
	Birthday              string
	Gender                string
	Bio                   string
	RealName              string
	IDCardType            string
	IDCard                string
	PassportNo            string
	DriverLicenseNo       string
	IDCardExpiry          string
	IssueCountry          string
	IssuingAuthority      string
	PassportPhotoURL      string
	DriverLicenseFrontURL string
	DriverLicenseBackURL  string
	Properties            map[string]any
	// Revision is an optional optimistic-lock precondition. Zero preserves
	// the legacy full-profile replacement behavior for older callers; the
	// management UI supplies the revision it based its form on.
	Revision int64
	// ResultRevision is the optional post-write revision output slot.
	ResultRevision *int64
}

// normalizeProfileProperties 统一空值语义：PUT /profile 是全量替换，
// null 与空串都表示删除该键，避免空串穿透「必填/存在性」判定。
func normalizeProfileProperties(properties map[string]any) map[string]any {
	if properties == nil {
		return map[string]any{}
	}
	result := make(map[string]any, len(properties))
	for key, value := range properties {
		if value == nil {
			continue
		}
		if text, ok := value.(string); ok && text == "" {
			continue
		}
		result[key] = value
	}
	return result
}

func (s *Service) UpdateUserProfile(ctx context.Context, command UpdateUserProfileCommand) error {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return err
	}
	if command.Revision < 0 {
		return apperrors.NewInvalidArgument("revision must be non-negative")
	}
	command.Properties = normalizeProfileProperties(command.Properties)
	var resultingRevision int64

	if err := runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Take the same organization contact lock used by account-level OTP/MFA/
		// reset ambiguity checks before reading the profile. This establishes a
		// consistent lock order and prevents a concurrent bind from committing
		// between ownership read, proof consumption and the profile write.
		if locker, ok := tx.Users().(userdomain.ContactMutationLocker); ok {
			if err := locker.LockContactMutations(ctx, command.OrganizationID); err != nil {
				return err
			}
		}
		// Resolve ownership first: a foreign user must leave profile untouched.
		user, err := tx.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
		if err != nil {
			return err
		}
		if command.Revision > 0 && user.Revision != command.Revision {
			return apperrors.NewWithMeta(apperrors.CodePreconditionFailed,
				"user profile revision mismatch", map[string]any{"revision": user.Revision})
		}

		// Admin PUT replaces the full profile. Country code is a text column and
		// may contain a legacy dial prefix; preserve and validate-as-unchanged
		// only the exact same raw value. Birthday is a DATE column, so it cannot
		// persist an arbitrary invalid string and must remain strictly validated.
		validationCommand := command
		if command.CountryCode == user.Profile.CountryCode {
			if err := phonefmt.ValidateCountryCode(command.CountryCode, "profile.countryCode"); err != nil {
				validationCommand.CountryCode = ""
			}
		}
		if err := validateUpdateUserProfileCommand(validationCommand); err != nil {
			return err
		}

		emailChanged := !strings.EqualFold(strings.TrimSpace(command.Email), strings.TrimSpace(user.Profile.Email))
		phoneHint := command.CountryCode
		if strings.TrimSpace(phoneHint) == "" {
			phoneHint = user.Profile.CountryCode
		}
		phoneChanged := !sameProfilePhone(command.Phone, user.Profile.Phone, phoneHint)
		emailProofAccepted, phoneProofAccepted := false, false
		if code := strings.TrimSpace(command.VerificationCode); code != "" {
			proofChannel, proofRecipient, err := selectContactProofTarget(
				command.VerificationChannel, emailChanged, phoneChanged, command.Email, command.Phone,
			)
			if err != nil {
				return err
			}
			if proofChannel == string(ContactChannelPhone) {
				proofRecipient, err = phonefmt.ToE164(proofRecipient, dialHintForPhone(phoneHint))
				if err != nil {
					return apperrors.WrapInvalidArgument(err, "invalid phone number")
				}
			}
			gateway, ok := s.ContactVerification.(interface {
				ConsumeContactBindingTx(ctx context.Context, tx appuow.AuthUoW, organizationID, userID, channel, recipient, code string) error
			})
			if !ok {
				return apperrors.NewUnavailable("contact binding verification is not configured")
			}
			if err := gateway.ConsumeContactBindingTx(ctx, tx, command.OrganizationID, command.UserID,
				proofChannel, proofRecipient, code); err != nil {
				return err
			}
			// Persist the exact recipient bound to the consumed proof. This
			// prevents formatting differences (notably local vs E.164 phone
			// numbers) from storing a value that no longer matches the code.
			if proofChannel == string(ContactChannelEmail) {
				command.Email = proofRecipient
				emailProofAccepted = true
			} else {
				command.Phone = proofRecipient
				phoneProofAccepted = true
			}
		}

		// 证件号永不返回原文（规范 9.5），客户端无法回传存储值：PUT 全量
		// 替换中空值 = 保持存储值（与凭据族「输入留空保持当前值」同口径）。
		// 代价是证件号不能再通过空串清除，清除需走独立的受控流程。
		if command.IDCard == "" {
			command.IDCard = user.Profile.IDCard
		}
		if command.PassportNo == "" {
			command.PassportNo = user.Profile.PassportNo
		}
		if command.DriverLicenseNo == "" {
			command.DriverLicenseNo = user.Profile.DriverLicenseNo
		}

		// 规范 9.3：已验证用户的实名字段后端锁定。
		if err := ensureVerifiedProfileFieldsLocked(user, command.RealName, command.IDCardType, command.IDCard, command.Properties); err != nil {
			return err
		}

		if err := s.validateCustomAttributeProperties(ctx, tx, command.OrganizationID, command.Properties); err != nil {
			return err
		}

		// 联系方式一旦变更，原验证结果立即失效：管理员或用户本人都必须先
		// 重新走验证码流程，不能把旧地址的验证状态带到新地址。
		emailVerified := user.Profile.EmailVerified || emailProofAccepted
		if emailChanged {
			emailVerified = emailProofAccepted
		}
		phoneVerified := user.Profile.PhoneVerified || phoneProofAccepted
		if phoneChanged {
			phoneVerified = phoneProofAccepted
		}

		profile := userdomain.UserProfile{
			UserID:                command.UserID,
			DisplayName:           command.DisplayName,
			FirstName:             command.FirstName,
			LastName:              command.LastName,
			AvatarURL:             command.AvatarURL,
			Email:                 command.Email,
			EmailVerified:         emailVerified,
			Phone:                 command.Phone,
			PhoneVerified:         phoneVerified,
			CountryCode:           command.CountryCode,
			Region:                command.Region,
			Location:              command.Location,
			Birthday:              command.Birthday,
			Gender:                command.Gender,
			Bio:                   command.Bio,
			RealName:              command.RealName,
			IDCardType:            command.IDCardType,
			IDCard:                command.IDCard,
			PassportNo:            command.PassportNo,
			DriverLicenseNo:       command.DriverLicenseNo,
			IDCardExpiry:          command.IDCardExpiry,
			IssueCountry:          command.IssueCountry,
			IssuingAuthority:      command.IssuingAuthority,
			PassportPhotoURL:      command.PassportPhotoURL,
			DriverLicenseFrontURL: command.DriverLicenseFrontURL,
			DriverLicenseBackURL:  command.DriverLicenseBackURL,
			Properties:            command.Properties,
		}

		if v, ok := command.Properties[profileKeyAffiliation]; ok {
			if s, ok := v.(string); ok {
				profile.Affiliation = s
			}
		}

		user.Profile = profile
		user.UpdatedAt = s.Clock.Now()
		user.Revision++
		resultingRevision = user.Revision

		if err := tx.Users().UpdateForOrganization(ctx, user, command.OrganizationID); err != nil {
			return err
		}

		if err := tx.Users().UpdateProfile(ctx, &profile); err != nil {
			return err
		}

		if err := s.embedAuditEvent(
			tx,
			ctx,
			user.OrganizationID,
			"",
			"user.updated",
			"User",
			user.ID,
			"user",
			"user.updated",
			map[string]any{},
		); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	if command.ResultRevision != nil {
		*command.ResultRevision = resultingRevision
	}
	return nil
}

// sameProfilePhone treats equivalent E.164 spellings as the same contact so a
// proof is not required merely because an admin form normalized formatting.
func sameProfilePhone(incoming, stored, countryHint string) bool {
	incoming, stored = strings.TrimSpace(incoming), strings.TrimSpace(stored)
	if incoming == stored {
		return true
	}
	if incoming == "" || stored == "" {
		return false
	}
	hint := dialHintForPhone(countryHint)
	incomingNormalized, incomingErr := phonefmt.ToE164(incoming, hint)
	storedNormalized, storedErr := phonefmt.ToE164(stored, hint)
	return incomingErr == nil && storedErr == nil && incomingNormalized == storedNormalized
}

// selectContactProofTarget chooses the single channel a verification code may
// prove. An explicit channel is required only when neither contact changed and
// must agree with the unique changed channel otherwise. This supports both new
// contact binding and re-verification of an unchanged stored contact without
// allowing one code to attest the other channel.
func selectContactProofTarget(requested string, emailChanged, phoneChanged bool, email, phone string) (channel, recipient string, err error) {
	requested = strings.ToLower(strings.TrimSpace(requested))
	changed := 0
	if emailChanged {
		changed++
		channel = string(ContactChannelEmail)
		recipient = strings.TrimSpace(email)
	}
	if phoneChanged {
		changed++
		if channel == "" {
			channel = string(ContactChannelPhone)
			recipient = strings.TrimSpace(phone)
		}
	}
	switch requested {
	case "":
		if changed == 0 {
			return "", "", apperrors.NewInvalidArgument("verificationChannel is required when neither email nor phone changed")
		}
		if changed > 1 {
			return "", "", apperrors.NewInvalidArgument("verificationCode must prove exactly one changed email or phone")
		}
	case string(ContactChannelEmail):
		if changed > 1 || (changed == 1 && channel != requested) {
			return "", "", apperrors.NewInvalidArgument("verificationChannel does not match the changed contact")
		}
		channel, recipient = requested, strings.TrimSpace(email)
	case string(ContactChannelPhone):
		if changed > 1 || (changed == 1 && channel != requested) {
			return "", "", apperrors.NewInvalidArgument("verificationChannel does not match the changed contact")
		}
		channel, recipient = requested, strings.TrimSpace(phone)
	default:
		return "", "", apperrors.NewUnprocessableEntity("verificationChannel must be 'email' or 'phone'")
	}
	return channel, recipient, nil
}
