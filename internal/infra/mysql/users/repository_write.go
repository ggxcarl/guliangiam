package users

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/users"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func (r Repository) Create(ctx context.Context, user *domain.User) error {
	// 与 PG 仓储一致：聚合持久化键以 User.ID 为准，避免 LDAP/social 自动注册
	// 漏填 Profile.UserID 时把空字符串写入 user_profiles.user_id。
	if user.Profile.UserID == "" {
		user.Profile.UserID = user.ID
	}
	if user.Credentials.UserID == "" && (user.Credentials.PasswordHash != "" || user.Credentials.AccessKey != "") {
		user.Credentials.UserID = user.ID
	}

	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		recoveryCodes, err := mysqlshared.MarshalJSON(user.RecoveryCodeHashes)
		if err != nil {
			return err
		}
		addresses, err := mysqlshared.MarshalJSON(user.Addresses)
		if err != nil {
			return err
		}
		managedAccounts, err := mysqlshared.MarshalJSON(user.ManagedAccounts)
		if err != nil {
			return err
		}
		faceIds, err := mysqlshared.MarshalJSON(user.FaceIds)
		if err != nil {
			return err
		}
		cart, err := mysqlshared.MarshalJSON(user.Cart)
		if err != nil {
			return err
		}
		mfaItems, err := mysqlshared.MarshalJSON(user.MfaItems)
		if err != nil {
			return err
		}
		mfaAccounts, err := mysqlshared.MarshalJSON(user.MfaAccounts)
		if err != nil {
			return err
		}
		applicationScopes, err := mysqlshared.MarshalJSON(user.ApplicationScopes)
		if err != nil {
			return err
		}

		// Take the organization contact-mutation lock before any user write so
		// concurrent creates cannot deadlock on the same unique key before they
		// reach the common serialization point.
		if strings.TrimSpace(user.OrganizationID) != "" {
			if err := r.lockContactMutationsTx(ctx, tx, user.OrganizationID); err != nil {
				return err
			}
		}

		if _, err := tx.ExecContext(ctx, queryInsertUserCore,
			user.ID, user.OrganizationID, user.Username, nullableString(user.ExternalID),
			user.UserType, user.Status, user.IsAdmin, user.IsForbidden, user.IsVerified, user.IsOnline,
			user.CreatedIp, nullableString(user.SignupApplicationID),
			user.RegisterType, nullableString(user.RegisterSource),
			user.Tag, user.Score,
			user.IsDeleted, user.IpWhitelist,
			user.CreatedAt, user.UpdatedAt, nullTimeArg(user.DeletedAt), user.Revision,
		); err != nil {
			return mapUserWriteConflict(err)
		}

		if err := r.upsertUserSubtables(ctx, tx, user, recoveryCodes, addresses, managedAccounts,
			faceIds, cart, mfaItems, mfaAccounts, applicationScopes); err != nil {
			return err
		}

		if err := r.createProfileTx(ctx, tx, &user.Profile); err != nil {
			return err
		}
		if err := r.createCredentialsTx(ctx, tx, &user.Credentials); err != nil {
			return err
		}
		for i := range user.Identities {
			if user.Identities[i].UserID == "" {
				user.Identities[i].UserID = user.ID
			}
			if err := r.createIdentityTx(ctx, tx, &user.Identities[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repository) Update(ctx context.Context, user *domain.User) error {
	return r.updateCore(ctx, user, queryUpdateUserCore, false, "")
}

// UpdateForOrganization persists the aggregate only when the row still belongs
// to organizationID. A missing, soft-deleted or foreign user is reported as
// not found; a same-tenant stale revision is 412 with the current revision.
func (r Repository) UpdateForOrganization(ctx context.Context, user *domain.User, organizationID string) error {
	return r.updateCore(ctx, user, queryUpdateUserCoreForOrganization, true, organizationID)
}

func (r Repository) updateCore(ctx context.Context, user *domain.User, updateQuery string, scoped bool, organizationID string) error {
	recoveryCodes, addresses, managedAccounts, faceIds, cart, mfaItems, mfaAccounts, applicationScopes, err := marshalUserAggregateJSON(user)
	if err != nil {
		return err
	}

	args := userUpdateCoreArgs(user)
	args = append(args, user.ID, user.Revision-1)

	// 乐观锁守卫与子表写入必须同一事务：主表 revision 不匹配时子表不得被改写。
	// 领域层在调用 Update 前已执行 Revision++，因此 WHERE 使用 Revision-1，
	// 与 PostgreSQL 的 REVISION-1 + RETURNING revision 语义一致。
	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		updateArgs := args
		currentRevisionQuery := queryUserRevisionByID
		revisionArgs := []any{user.ID}
		if scoped {
			updateArgs = append(updateArgs, organizationID)
			currentRevisionQuery = queryUserRevisionForOrganization
			revisionArgs = append(revisionArgs, organizationID)
		}

		affected, err := rowsAffected(tx.ExecContext(ctx, updateQuery, updateArgs...))
		if err != nil {
			return mapUserWriteConflict(err)
		}
		if affected == 0 {
			// A stale revision is 412 with the current revision. In the scoped
			// path the probe repeats the explicit organization and soft-delete
			// predicates, so foreign, deleted and missing ids all stay 404.
			// Equal expected/current revisions are a MySQL no-op, not a conflict.
			if err := mysqlshared.ClassifyRevisionZeroRows(
				ctx, tx, currentRevisionQuery, "user", "user not found",
				user.Revision-1, revisionArgs...,
			); err != nil {
				return err
			}
		}

		if err := r.upsertUserSubtables(ctx, tx, user, recoveryCodes, addresses, managedAccounts,
			faceIds, cart, mfaItems, mfaAccounts, applicationScopes); err != nil {
			return err
		}
		return nil
	})
}

// userExistsForOrganization is the tenant-scoped existence probe used only
// after a scoped UPDATE affected zero rows. The explicit organization_id
// predicate keeps MySQL (which has no RLS) from leaking a foreign row.
func userExistsForOrganization(ctx context.Context, tx mysqlshared.DBTX, id, organizationID string) (bool, error) {
	var one int
	err := tx.QueryRowContext(ctx, queryUserExistsForOrganization, id, organizationID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func marshalUserAggregateJSON(user *domain.User) (recoveryCodes, addresses, managedAccounts, faceIds, cart, mfaItems, mfaAccounts, applicationScopes []byte, err error) {
	if recoveryCodes, err = mysqlshared.MarshalJSON(user.RecoveryCodeHashes); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	if addresses, err = mysqlshared.MarshalJSON(user.Addresses); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	if managedAccounts, err = mysqlshared.MarshalJSON(user.ManagedAccounts); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	if faceIds, err = mysqlshared.MarshalJSON(user.FaceIds); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	if cart, err = mysqlshared.MarshalJSON(user.Cart); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	if mfaItems, err = mysqlshared.MarshalJSON(user.MfaItems); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	if mfaAccounts, err = mysqlshared.MarshalJSON(user.MfaAccounts); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	if applicationScopes, err = mysqlshared.MarshalJSON(user.ApplicationScopes); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	return recoveryCodes, addresses, managedAccounts, faceIds, cart, mfaItems, mfaAccounts, applicationScopes, nil
}

func userUpdateCoreArgs(user *domain.User) []any {
	return []any{
		nullableString(user.ExternalID),
		user.UserType, user.Status, user.IsAdmin, user.IsForbidden, user.IsVerified, user.IsOnline,
		// created_ip / register_type 在生成 DDL 中是 NOT NULL DEFAULT ''；
		// 绑定 nil 会让每次登录后的用户聚合更新报 Error 1048。
		user.CreatedIp, nullableString(user.SignupApplicationID),
		user.RegisterType, nullableString(user.RegisterSource),
		user.Tag, user.Score,
		user.IsDeleted, user.IpWhitelist,
		user.UpdatedAt, nullTimeArg(user.DeletedAt),
	}
}

// upsertUserSubtables 写入 ADR-022 God Table 拆分出的 5 张子表。每条语句都是
// 以 user_id 为键的 upsert，使创建与更新共用一条路径；事务由调用方持有，保证聚合原子。
func (r Repository) upsertUserSubtables(ctx context.Context, tx mysqlshared.DBTX, user *domain.User,
	recoveryCodes, addresses, managedAccounts, faceIds, cart, mfaItems, mfaAccounts, applicationScopes []byte,
) error {
	if _, err := tx.ExecContext(ctx, queryUpsertUserSigninTracking,
		user.ID, user.SigninWrongTimes, nullTimeArg(user.LastSigninWrongTime),
		nullTimeArg(user.LastSigninAt), nullableString(user.LastSigninIP)); err != nil {
		return err
	}
	totpSecret, err := sealTotpSecret(user.ID, user.TotpSecret)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, queryUpsertUserMfaConfig,
		user.ID, nullableString(user.PreferredMfaType), recoveryCodes, nullableString(totpSecret),
		// mfa_radius_username/provider 同为 NOT NULL DEFAULT ''。
		user.MfaRadiusUsername, user.MfaRadiusProvider,
		user.MfaPushReceiver, user.MfaPushProvider, user.MfaPushEnabled,
		nullTimeArg(user.MfaRememberDeadline)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, queryUpsertUserFinancials,
		user.ID, user.Balance, user.BalanceCredit, user.BalanceCurrency); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, queryUpsertUserCollections,
		user.ID, addresses, managedAccounts, faceIds, cart, mfaItems, mfaAccounts, applicationScopes); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queryUpsertUserCustomAttributes,
		user.ID, user.Custom1, user.Custom2, user.Custom3, user.Custom4, user.Custom5,
		user.Custom6, user.Custom7, user.Custom8, user.Custom9, user.Custom10)
	return err
}

func (r Repository) UpdateProfile(ctx context.Context, profile *domain.UserProfile) error {
	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		if err := r.lockContactMutationForUserTx(ctx, tx, profile.UserID); err != nil {
			return err
		}
		return r.updateProfileCtx(ctx, tx, profile)
	})
}

func (r Repository) createProfileTx(ctx context.Context, tx mysqlshared.DBTX, profile *domain.UserProfile) error {
	return r.updateProfileCtx(ctx, tx, profile)
}

func (r Repository) updateProfileCtx(ctx context.Context, tx mysqlshared.DBTX, profile *domain.UserProfile) error {
	profile.Email = domain.NormalizeEmail(profile.Email)
	properties, err := mysqlshared.MarshalJSON(profile.Properties)
	if err != nil {
		return err
	}
	args := []any{
		nullableString(profile.DisplayName), nullableString(profile.FirstName),
		nullableString(profile.LastName), nullableString(profile.AvatarURL),
		nullableString(profile.Email), profile.EmailVerified,
		nullableString(profile.Phone), profile.PhoneVerified,
		nullableString(profile.CountryCode), nullableString(profile.Region), nullableString(profile.Location),
		nullableString(profile.Birthday), nullableString(profile.Gender), nullableString(profile.Bio),
		nullableString(profile.RealName), nullableString(profile.IDCardType), nullableString(profile.IDCard),
		nullableString(profile.PassportNo), nullableString(profile.DriverLicenseNo), nullableString(profile.IDCardExpiry),
		nullableString(profile.IssueCountry), nullableString(profile.IssuingAuthority), nullableString(profile.PassportPhotoURL),
		nullableString(profile.DriverLicenseFrontURL), nullableString(profile.DriverLicenseBackURL),
		properties,
	}
	var existingID string
	err = tx.QueryRowContext(ctx, queryUserProfileExists, profile.UserID).Scan(&existingID)
	switch {
	case err == nil:
		_, err = tx.ExecContext(ctx, queryUpdateUserProfile, append(args, profile.UserID)...)
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, queryInsertUserProfile, append([]any{profile.UserID}, append(args, profile.UserID)...)...)
	default:
		return err
	}
	return mapUserWriteConflict(err)
}

// mapUserWriteConflict mirrors the PostgreSQL unique guards. MySQL duplicate
// entry text may contain schema/index details, so classify by the known index
// name but expose only the stable reason/field pair.
func mapUserWriteConflict(err error) error {
	if err == nil {
		return nil
	}
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		return err
	}
	var mysqlErr *mysqldriver.MySQLError
	if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1062 {
		return err
	}
	message := "resource conflicts with an existing record"
	var meta map[string]any
	switch {
	case strings.Contains(mysqlErr.Message, "uq_users_org_username_active"):
		message = "username already exists in this organization"
		meta = map[string]any{"reason": "username_conflict", "field": "username"}
	case strings.Contains(mysqlErr.Message, "uq_user_profiles_email_active"):
		message = "email already exists in this organization"
		meta = map[string]any{"reason": "email_conflict", "field": "email"}
	case strings.Contains(mysqlErr.Message, "uq_identity_provider_subject"):
		message = "external identity is already linked to another user"
		meta = map[string]any{"reason": "identity_conflict", "field": "identity"}
	}
	mapped := apperrors.Wrap(apperrors.CodeConflict, err, message)
	mapped.Meta = meta
	return mapped
}

func (r Repository) UpdateCredentials(ctx context.Context, credentials *domain.UserCredentials) error {
	return r.updateCredentialsCtx(ctx, r.db, credentials)
}

func (r Repository) createCredentialsTx(ctx context.Context, tx mysqlshared.DBTX, credentials *domain.UserCredentials) error {
	// Mirror PostgreSQL: NewUser has a zero-value Credentials and account
	// creation without a password must not insert user_id=''. The empty upsert
	// violates the users FK on strict MySQL schemas and rolls back the whole
	// create before the application can optionally set a password later.
	if credentials == nil || credentials.UserID == "" {
		return nil
	}
	return r.updateCredentialsCtx(ctx, tx, credentials)
}

func (r Repository) updateCredentialsCtx(ctx context.Context, tx mysqlshared.DBTX, credentials *domain.UserCredentials) error {
	_, err := tx.ExecContext(ctx, queryUpsertUserCredentials,
		credentials.UserID, credentials.PasswordHash, credentials.PasswordAlgo,
		nullTimeArg(credentials.PasswordUpdatedAt),
		credentials.AccessKey, credentials.AccessSecretHash,
		nullTimeArg(credentials.AccessSecretRotatedAt),
		credentials.NeedUpdatePassword,
		credentials.AccessSecretHashPrev,
		nullTimeArg(credentials.AccessSecretPrevExpiresAt),
	)
	return err
}

// UpdatePasswordCredential 只写口令列，保留 access_key/access_secret_hash。
// upsert 语义与 PG 镜像一致：无凭据行用户首次重置口令必须落库。
func (r Repository) UpdatePasswordCredential(ctx context.Context, credentials *domain.UserCredentials) error {
	_, err := r.db.ExecContext(ctx, queryUpdatePasswordCredential,
		credentials.PasswordHash, credentials.PasswordAlgo,
		nullTimeArg(credentials.PasswordUpdatedAt),
		credentials.NeedUpdatePassword, credentials.UserID,
	)
	return err
}

func (r Repository) Delete(ctx context.Context, id, organizationID string) error {
	affected, err := rowsAffected(r.db.ExecContext(ctx, queryDeleteUser, id, organizationID))
	if err != nil {
		return err
	}
	if affected == 0 {
		return apperrors.NewNotFound("user not found")
	}
	return nil
}

func (r Repository) MarkContactVerifiedForOrganization(ctx context.Context, userID, organizationID, channel, recipient string) error {
	updateQuery := queryMarkEmailContactVerified
	lookupQuery := queryEmailContactForVerification
	switch channel {
	case "email":
	case "phone":
		updateQuery = queryMarkPhoneContactVerified
		lookupQuery = queryPhoneContactForVerification
	default:
		return apperrors.NewInvalidArgument("unsupported contact channel")
	}
	result, err := r.db.ExecContext(ctx, updateQuery, userID, organizationID, recipient)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	// A zero change may simply mean this channel was already verified. Confirm
	// that the tenant and recipient predicates still match; otherwise this is
	// the same not-found result as a cross-tenant or concurrently changed contact.
	var one int
	if err := r.db.QueryRowContext(ctx, lookupQuery, userID, organizationID, recipient).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apperrors.NewNotFound("user profile or contact no longer matches verification")
		}
		return err
	}
	return nil
}

func (r Repository) UpdateCollectionsForOrganization(ctx context.Context, userID, organizationID string, collections domain.UserCollections) error {
	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		var exists int
		if err := tx.QueryRowContext(ctx, queryUserExistsForOrganization, userID, organizationID).Scan(&exists); err != nil {
			if err == sql.ErrNoRows {
				return apperrors.NewNotFound("user not found")
			}
			return err
		}
		addresses, err := mysqlshared.MarshalJSON(collections.Addresses)
		if err != nil {
			return err
		}
		managedAccounts, err := mysqlshared.MarshalJSON(collections.ManagedAccounts)
		if err != nil {
			return err
		}
		faceIds, err := mysqlshared.MarshalJSON(collections.FaceIds)
		if err != nil {
			return err
		}
		cart, err := mysqlshared.MarshalJSON(collections.Cart)
		if err != nil {
			return err
		}
		mfaItems, err := mysqlshared.MarshalJSON(collections.MfaItems)
		if err != nil {
			return err
		}
		mfaAccounts, err := mysqlshared.MarshalJSON(collections.MfaAccounts)
		if err != nil {
			return err
		}
		applicationScopes, err := mysqlshared.MarshalJSON(collections.ApplicationScopes)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, queryUpsertUserCollections, userID, addresses, managedAccounts, faceIds, cart, mfaItems, mfaAccounts, applicationScopes)
		return err
	})
}

func (r Repository) ReplaceIdentities(ctx context.Context, userID string, identities []domain.UserIdentity) error {
	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		if _, err := tx.ExecContext(ctx, queryDeleteUserIdentities, userID); err != nil {
			return err
		}
		for i := range identities {
			identity := &identities[i]
			profileSnapshot, err := mysqlshared.MarshalJSON(identity.ProfileSnapshot)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, queryInsertUserIdentity,
				identity.ID, userID, identity.ProviderID, identity.IdentityType,
				identity.Subject, identity.ProviderAccount, profileSnapshot, identity.LinkedAt,
			); err != nil {
				return mapUserWriteConflict(err)
			}
		}
		return nil
	})
}

func (r Repository) UpdateIdentity(ctx context.Context, identity *domain.UserIdentity) error {
	if identity == nil || identity.ID == "" || identity.UserID == "" || identity.ProviderID == "" {
		return apperrors.NewInternal("identity id, user id and provider id are required")
	}
	profileSnapshot, err := mysqlshared.MarshalJSON(identity.ProfileSnapshot)
	if err != nil {
		return err
	}
	result, err := r.db.ExecContext(ctx, queryUpdateUserIdentity, identity.ProviderAccount, profileSnapshot, identity.ID, identity.UserID, identity.ProviderID)
	if err != nil {
		return mapUserWriteConflict(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		// MySQL reports 0 for a row whose values did not change as well as for
		// a missing row. Confirm existence before returning NotFound so an
		// idempotent profile refresh remains successful.
		var exists int
		if queryErr := r.db.QueryRowContext(ctx, `SELECT 1 FROM `+"`user_identities`"+` WHERE id = ? AND user_id = ? AND provider_id = ?`, identity.ID, identity.UserID, identity.ProviderID).Scan(&exists); queryErr != nil {
			if errors.Is(queryErr, sql.ErrNoRows) {
				return apperrors.NewNotFound("user identity not found")
			}
			return queryErr
		}
	}
	return nil
}

func (r Repository) CreateIdentity(ctx context.Context, identity *domain.UserIdentity) error {
	return r.createIdentityTx(ctx, r.db, identity)
}

func (r Repository) createIdentityTx(ctx context.Context, tx mysqlshared.DBTX, identity *domain.UserIdentity) error {
	if identity == nil {
		return apperrors.NewInternal("user identity is required")
	}
	if identity.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			return apperrors.WrapInternal(err, "generate user identity id")
		}
		identity.ID = id.String()
	}
	if identity.UserID == "" {
		return apperrors.NewInternal("user identity user id is required")
	}
	if identity.LinkedAt.IsZero() {
		identity.LinkedAt = time.Now().UTC()
	}
	profileSnapshot, err := mysqlshared.MarshalJSON(identity.ProfileSnapshot)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queryInsertUserIdentity,
		identity.ID, identity.UserID, identity.ProviderID, identity.IdentityType,
		identity.Subject, identity.ProviderAccount, profileSnapshot, identity.LinkedAt,
	)
	return mapUserWriteConflict(err)
}

func (r Repository) DeleteIdentity(ctx context.Context, userID, identityID string) error {
	_, err := r.db.ExecContext(ctx, queryDeleteSingleIdentity, userID, identityID)
	return err
}

func (r Repository) ReplaceMfaMethods(ctx context.Context, userID string, methods []domain.UserMfaMethod) error {
	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		if _, err := tx.ExecContext(ctx, queryDeleteUserMfaMethods, userID); err != nil {
			return err
		}
		for _, method := range methods {
			if _, err := tx.ExecContext(ctx, queryInsertUserMfaMethod,
				method.ID, userID, method.MethodType, method.Enabled, method.Verified,
				method.DisplayName, nullTimeArg(method.LastUsedAt),
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repository) ReplaceRoleBindings(ctx context.Context, userID string, bindings []domain.UserRoleBinding) error {
	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		// Preserve IGA JIT provenance and expiry during ordinary role edits.
		if _, err := tx.ExecContext(ctx, queryDeleteOrdinaryUserRoleBindings, userID); err != nil {
			return err
		}
		for _, binding := range bindings {
			if _, err := tx.ExecContext(ctx, queryInsertOrdinaryUserRoleBinding, userID, binding.RoleID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repository) ReplaceGroupMemberships(ctx context.Context, userID string, memberships []domain.UserGroupMembership) error {
	return r.withinTransaction(ctx, func(ctx context.Context, tx mysqlshared.DBTX) error {
		if _, err := tx.ExecContext(ctx, queryDeleteUserGroupMemberships, userID); err != nil {
			return err
		}
		for _, membership := range memberships {
			if _, err := tx.ExecContext(ctx, queryInsertUserGroupMembership, userID, membership.GroupID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repository) CreatePasswordHistory(ctx context.Context, entry *domain.PasswordHistoryEntry) error {
	_, err := r.db.ExecContext(ctx, queryInsertPasswordHistory,
		entry.ID, entry.UserID, entry.PasswordHash, entry.PasswordAlgo, entry.CreatedAt,
	)
	return err
}

func (r Repository) DeletePasswordHistoryBeyond(ctx context.Context, userID string, keepCount int) error {
	_, err := r.db.ExecContext(ctx, queryDeletePasswordHistoryBeyond, userID, userID, keepCount)
	return err
}

// ── List helpers for rebac ──────────────────────────────────────────────
