package users

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// UpdateSelfProfileCommand 是会话主体对**自己**档案的部分合并更新（PATCH
// /api/v1/auth/profile）。与管理员 PUT /users/{id}/profile 的全量替换不同：
// 指针字段 nil 表示「不改」，只有非 nil 字段覆盖现值；未传字段原样保留。
//
// 安全边界：
//   - 没有 Email/Phone 字段——联系方式必须走 /api/v1/auth/account 的验证码
//     绑定流程，自助档案编辑绝不改动联系方式及其验证状态。
//   - OrganizationID/UserID 由 transport 从可信会话注入，请求体永远不能
//     指定操作对象；仓储按 GetByIDForOrganization 做归属裁决。
type UpdateSelfProfileCommand struct {
	OrganizationID string
	UserID         string

	DisplayName           *string
	FirstName             *string
	LastName              *string
	AvatarURL             *string
	CountryCode           *string
	Region                *string
	Location              *string
	Birthday              *string
	Gender                *string
	Bio                   *string
	RealName              *string
	IDCardType            *string
	IDCard                *string
	PassportNo            *string
	DriverLicenseNo       *string
	IDCardExpiry          *string
	IssueCountry          *string
	IssuingAuthority      *string
	PassportPhotoURL      *string
	DriverLicenseFrontURL *string
	DriverLicenseBackURL  *string
	Affiliation           *string
	Homepage              *string
	Education             *string
	Title                 *string
	Language              *string
	IDCardFront           *string
	IDCardBack            *string
	IDCardWithPerson      *string
	Properties            map[string]any
}

// overrideSelfProfileField applies one optional (nil = keep) string field.
func overrideSelfProfileField(target *string, value *string) {
	if value != nil {
		*target = *value
	}
}

// mergeSelfProfileProperties copies the stored properties and overlays the
// request: a null or explicit empty string deletes the key (与管理员 PUT 的
// normalizeProfileProperties 空值语义一致)，其余键覆盖。无独立列的档案字段
// （affiliation/homepage/education/title/language/idCardFront/idCardBack/
// idCardWithPerson）随后按指针语义折叠进同一 map。
func mergeSelfProfileProperties(current map[string]any, command UpdateSelfProfileCommand) map[string]any {
	merged := make(map[string]any, len(current)+len(command.Properties))
	for key, value := range current {
		merged[key] = value
	}
	for key, value := range command.Properties {
		if value == nil {
			delete(merged, key)
			continue
		}
		if text, ok := value.(string); ok && text == "" {
			delete(merged, key)
			continue
		}
		merged[key] = value
	}
	for key, value := range map[string]*string{
		profileKeyAffiliation: command.Affiliation,
		profileKeyHomepage:    command.Homepage,
		profileKeyEducation:   command.Education,
		profileKeyTitle:       command.Title,
		profileKeyLanguage:    command.Language,
		"idCardFront":         command.IDCardFront,
		"idCardBack":          command.IDCardBack,
		"idCardWithPerson":    command.IDCardWithPerson,
	} {
		if value == nil {
			continue
		}
		if *value == "" {
			delete(merged, key)
			continue
		}
		merged[key] = *value
	}
	return merged
}

// UpdateSelfProfile atomically reads the caller's profile, overlays only the
// supplied fields and writes it back in one transaction. Email/Phone and their
// verified flags are carried over verbatim — the self-service face has no
// contact-binding capability. The merged profile is projected onto the admin
// UpdateUserProfileCommand so validateUpdateUserProfileCommand applies with
// exactly the same strictness (homepage URL, document lengths, date form,
// properties bounds); nothing is relaxed for the self-service caller.
//
// 审计只记录 selfService 标记，绝不携带 RealName/IDCard 等 PII 明文。
func (s *Service) UpdateSelfProfile(ctx context.Context, command UpdateSelfProfileCommand) error {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return err
	}

	return runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Resolve ownership first: a foreign user must leave profile untouched.
		user, err := tx.Users().GetByIDForOrganization(ctx, command.UserID, command.OrganizationID)
		if err != nil {
			return err
		}

		// 组织 accountItems 策略在服务端强制：前端的 disabled/regex 只是 UX，
		// 直接调用 PATCH /auth/profile 不能绕过 Immutable/Admin 编辑锁或正则。
		// 仅对「显式提供且相对存储值发生变化」的字段生效，因此前端回显被禁用
		// 字段的同值保存不会被误拒。
		if err := ensureSelfProfileAccountItemsPolicy(ctx, tx, command, &user.Profile); err != nil {
			return err
		}

		profile := user.Profile
		overrideSelfProfileField(&profile.DisplayName, command.DisplayName)
		overrideSelfProfileField(&profile.FirstName, command.FirstName)
		overrideSelfProfileField(&profile.LastName, command.LastName)
		overrideSelfProfileField(&profile.AvatarURL, command.AvatarURL)
		overrideSelfProfileField(&profile.CountryCode, command.CountryCode)
		overrideSelfProfileField(&profile.Region, command.Region)
		overrideSelfProfileField(&profile.Location, command.Location)
		overrideSelfProfileField(&profile.Birthday, command.Birthday)
		overrideSelfProfileField(&profile.Gender, command.Gender)
		overrideSelfProfileField(&profile.Bio, command.Bio)
		overrideSelfProfileField(&profile.RealName, command.RealName)
		overrideSelfProfileField(&profile.IDCardType, command.IDCardType)
		overrideSelfProfileField(&profile.IDCard, command.IDCard)
		overrideSelfProfileField(&profile.PassportNo, command.PassportNo)
		overrideSelfProfileField(&profile.DriverLicenseNo, command.DriverLicenseNo)
		overrideSelfProfileField(&profile.IDCardExpiry, command.IDCardExpiry)
		overrideSelfProfileField(&profile.IssueCountry, command.IssueCountry)
		overrideSelfProfileField(&profile.IssuingAuthority, command.IssuingAuthority)
		overrideSelfProfileField(&profile.PassportPhotoURL, command.PassportPhotoURL)
		overrideSelfProfileField(&profile.DriverLicenseFrontURL, command.DriverLicenseFrontURL)
		overrideSelfProfileField(&profile.DriverLicenseBackURL, command.DriverLicenseBackURL)
		// Email/Phone/EmailVerified/PhoneVerified 一律保持原值：自助面没有
		// 联系方式绑定能力，验证状态只能由验证码流程改写。

		properties := mergeSelfProfileProperties(profile.Properties, command)
		// 规范 9.3：已验证用户的实名字段后端锁定（nil=不改已折叠回存储值，
		// 只有显式改动才会触发拒绝）。
		if err := ensureVerifiedProfileFieldsLocked(user, profile.RealName, profile.IDCardType, profile.IDCard, properties); err != nil {
			return err
		}
		// Affiliation 与管理员 PUT 同口径：从合并后的 properties 派生，
		// 键被删除时列值随之清空。
		profile.Affiliation = ""
		if value, ok := properties[profileKeyAffiliation]; ok {
			if text, ok := value.(string); ok {
				profile.Affiliation = text
			}
		}
		profile.Properties = properties
		profile.UserID = user.ID

		// 校验不放宽：把合并后的完整档案投影成管理员命令，复用同一校验。
		merged := UpdateUserProfileCommand{
			OrganizationID:        command.OrganizationID,
			UserID:                command.UserID,
			DisplayName:           profile.DisplayName,
			FirstName:             profile.FirstName,
			LastName:              profile.LastName,
			AvatarURL:             profile.AvatarURL,
			Email:                 profile.Email,
			Phone:                 profile.Phone,
			CountryCode:           profile.CountryCode,
			Region:                profile.Region,
			Location:              profile.Location,
			Birthday:              profile.Birthday,
			Gender:                profile.Gender,
			Bio:                   profile.Bio,
			RealName:              profile.RealName,
			IDCardType:            profile.IDCardType,
			IDCard:                profile.IDCard,
			PassportNo:            profile.PassportNo,
			DriverLicenseNo:       profile.DriverLicenseNo,
			IDCardExpiry:          profile.IDCardExpiry,
			IssueCountry:          profile.IssueCountry,
			IssuingAuthority:      profile.IssuingAuthority,
			PassportPhotoURL:      profile.PassportPhotoURL,
			DriverLicenseFrontURL: profile.DriverLicenseFrontURL,
			DriverLicenseBackURL:  profile.DriverLicenseBackURL,
			Properties:            properties,
		}
		// A PATCH that does not mention countryCode preserves a pre-existing
		// legacy dial prefix. Do not reject every unrelated profile edit just
		// because that historical value predates ISO validation. An explicitly
		// supplied value (including "") remains strictly validated.
		if command.CountryCode == nil {
			preservedCountryCode := merged.CountryCode
			merged.CountryCode = ""
			if err := validateUpdateUserProfileCommand(merged); err != nil {
				return err
			}
			merged.CountryCode = preservedCountryCode
		} else if err := validateUpdateUserProfileCommand(merged); err != nil {
			return err
		}
		if err := s.validateCustomAttributeProperties(ctx, tx, command.OrganizationID, properties); err != nil {
			return err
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

		return s.embedAuditEvent(
			tx,
			ctx,
			user.OrganizationID,
			command.UserID,
			"user.updated",
			"User",
			user.ID,
			"user",
			"user.updated",
			map[string]any{"selfService": true},
		)
	})
}

// selfProfilePolicyField is one explicitly supplied profile mutation evaluated
// against the organization's account-item policy.
type selfProfilePolicyField struct {
	field     string   // stable request/meta field key (camelCase JSON)
	itemNames []string // normalized account-item names that may govern this field
	current   string   // stored scalar value ("" when absent/non-string)
	next      string   // incoming scalar value when supplied as a string
	changed   bool     // supplied and different from the stored value
}

// normalizeAccountItemName canonicalizes catalog labels and historical
// camelCase aliases to one comparable token. "Display name", "displayName" and
// "display-name" all become "displayname".
func normalizeAccountItemName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSpace(name))
}

// selfProfilePolicyBindings lists every self-editable scalar/folded field that
// the account-items catalog can govern, paired with its catalog item names.
// Only fields the self PATCH can actually persist are listed: email/phone have
// no DTO path (contact binding flow only), the many identity-document columns
// have no exact catalog item, and arbitrary custom properties are not governed
// by the umbrella "Properties" row (the web form likewise keys by exact name).
func selfProfilePolicyBindings(command UpdateSelfProfileCommand, stored *userdomain.UserProfile) []selfProfilePolicyField {
	propString := func(key string) string {
		if stored.Properties == nil {
			return ""
		}
		if value, ok := stored.Properties[key].(string); ok {
			return value
		}
		return ""
	}

	fields := make([]selfProfilePolicyField, 0, 24)
	addColumn := func(field, current string, next *string, names ...string) {
		if next == nil {
			return
		}
		fields = append(fields, selfProfilePolicyField{
			field:     field,
			itemNames: names,
			current:   current,
			next:      *next,
			changed:   *next != current,
		})
	}
	addFolded := func(field, propKey string, pointer *string, names ...string) {
		var (
			next      string
			supplied  bool
			nonString bool
		)
		switch {
		case pointer != nil:
			// Dedicated pointer fields take precedence, matching
			// mergeSelfProfileProperties.
			supplied = true
			next = *pointer
		case command.Properties != nil:
			if raw, ok := command.Properties[propKey]; ok {
				supplied = true
				if text, ok := raw.(string); ok {
					next = text
				} else {
					nonString = true
				}
			}
		}
		if !supplied {
			return
		}
		current := propString(propKey)
		fields = append(fields, selfProfilePolicyField{
			field:     field,
			itemNames: names,
			current:   current,
			next:      next,
			changed:   nonString || next != current,
		})
	}

	addColumn("displayName", stored.DisplayName, command.DisplayName, "displayname")
	addColumn("firstName", stored.FirstName, command.FirstName, "firstname")
	addColumn("lastName", stored.LastName, command.LastName, "lastname")
	addColumn("avatarUrl", stored.AvatarURL, command.AvatarURL, "avatar")
	addColumn("countryCode", stored.CountryCode, command.CountryCode, "countryregion", "countrycode")
	addColumn("location", stored.Location, command.Location, "location")
	addColumn("birthday", stored.Birthday, command.Birthday, "birthday")
	addColumn("gender", stored.Gender, command.Gender, "gender")
	addColumn("bio", stored.Bio, command.Bio, "bio")
	addColumn("realName", stored.RealName, command.RealName, "realname")
	addColumn("idCardType", stored.IDCardType, command.IDCardType, "idcardtype")
	addColumn("idCard", stored.IDCard, command.IDCard, "idcard")

	addFolded("affiliation", profileKeyAffiliation, command.Affiliation, "affiliation")
	addFolded("homepage", profileKeyHomepage, command.Homepage, "homepage")
	addFolded("education", profileKeyEducation, command.Education, "education")
	addFolded("title", profileKeyTitle, command.Title, "title")
	addFolded("language", profileKeyLanguage, command.Language, "language")

	return fields
}

// ensureSelfProfileAccountItemsPolicy enforces organization-configured
// modifyRule/regex on a self-service profile PATCH. The web counterpart is
// web/src/features/account-items/useAccountItems.ts (disabled inputs + pattern
// rules); this is the authoritative server enforcement so direct API callers
// cannot bypass the UX.
//
// Semantics:
//   - This endpoint always acts as viewerRole=self, so only an empty rule
//     (default Self) or explicit "Self" permits an effective change. "Admin",
//     "Immutable", legacy "None" and any unrecognized non-empty rule fail
//     closed. Unchanged echoes of disabled fields are not modifications.
//   - Regex validates only newly supplied non-empty values; an explicit clear
//     ("") skips the content pattern, mirroring optional client rules.
func ensureSelfProfileAccountItemsPolicy(ctx context.Context, tx appuow.UnitOfWork, command UpdateSelfProfileCommand, stored *userdomain.UserProfile) error {
	organization, err := tx.Organizations().GetByID(ctx, command.OrganizationID)
	if err != nil {
		return err
	}
	if organization == nil || len(organization.Settings.AccountItems) == 0 {
		return nil
	}

	byName := make(map[string][]orgdomain.AccountItem)
	for _, item := range organization.Settings.AccountItems {
		if key := normalizeAccountItemName(item.Name); key != "" {
			byName[key] = append(byName[key], item)
		}
	}

	for _, field := range selfProfilePolicyBindings(command, stored) {
		var governors []orgdomain.AccountItem
		for _, name := range field.itemNames {
			governors = append(governors, byName[normalizeAccountItemName(name)]...)
		}
		if len(governors) == 0 {
			continue
		}

		if field.changed {
			for _, item := range governors {
				rule := strings.TrimSpace(item.ModifyRule)
				if rule != "" && rule != "Self" {
					return apperrors.NewForbidden("profile field '" + field.field + "' is not self-service modifiable under the organization account item policy")
				}
			}
		}

		if !field.changed || field.next == "" {
			continue
		}
		for _, item := range governors {
			pattern := strings.TrimSpace(item.Regex)
			if pattern == "" {
				continue
			}
			matcher, compileErr := regexp.Compile(pattern)
			if compileErr != nil {
				// Settings write validation rejects invalid regex; an invalid
				// legacy/seed pattern is ignored the same way the web form
				// safely ignores it rather than failing every write.
				continue
			}
			if !matcher.MatchString(field.next) {
				return apperrors.NewWithMeta(
					apperrors.CodeUnprocessableEntity,
					"profile value does not match the organization account item pattern",
					map[string]any{
						metaKeyField:  field.field,
						"accountItem": item.Name,
						"pattern":     pattern,
					},
				)
			}
		}
	}
	return nil
}
