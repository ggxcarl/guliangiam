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
	VerificationCode      string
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
	if err := validateUpdateUserProfileCommand(command); err != nil {
		return err
	}
	command.Properties = normalizeProfileProperties(command.Properties)

	return runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Resolve ownership first: a foreign user must leave profile untouched.
		user, err := tx.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
		if err != nil {
			return err
		}

		emailChanged := !strings.EqualFold(strings.TrimSpace(command.Email), strings.TrimSpace(user.Profile.Email))
		phoneHint := command.CountryCode
		if strings.TrimSpace(phoneHint) == "" {
			phoneHint = user.Profile.CountryCode
		}
		phoneChanged := !sameProfilePhone(command.Phone, user.Profile.Phone, phoneHint)
		proofChannel, proofRecipient, changedContacts := changedContactProofTarget(
			emailChanged, phoneChanged, command.Email, command.Phone,
		)
		emailProofAccepted, phoneProofAccepted := false, false
		if code := strings.TrimSpace(command.VerificationCode); code != "" {
			if changedContacts != 1 {
				return apperrors.NewInvalidArgument("verificationCode must prove exactly one changed email or phone")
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
		emailVerified := user.Profile.EmailVerified
		if emailChanged {
			emailVerified = emailProofAccepted
		}
		phoneVerified := user.Profile.PhoneVerified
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
	})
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

// changedContactProofTarget selects the single channel a verification code may
// prove. The count covers actual changes; an unchanged contact cannot consume a
// code intended for another destination or the other channel.
func changedContactProofTarget(emailChanged, phoneChanged bool, email, phone string) (channel, recipient string, count int) {
	if emailChanged {
		count++
		channel = string(ContactChannelEmail)
		recipient = strings.TrimSpace(email)
	}
	if phoneChanged {
		count++
		channel = string(ContactChannelPhone)
		recipient = strings.TrimSpace(phone)
	}
	return channel, recipient, count
}
