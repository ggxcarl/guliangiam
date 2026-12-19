package users

import (
	"context"

	"github.com/guliangiam/guliangiam/internal/app/jml"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type PatchUserCommand struct {
	OrganizationID string
	ID             string
	// ActorID is the authenticated operator from the transport session. It is
	// used for self-demotion and platform-admin management guards; audit
	// attribution falls back to the trusted actor context when empty.
	ActorID string
	// ActorIsPlatformAdmin is derived only from the trusted session principal
	// by transport, never from a request body field.
	ActorIsPlatformAdmin bool
	ExternalID           *string
	SignupApplicationID  *string
	UserType             *string
	Status               *string
	IsAdmin              *bool
	IsForbidden          *bool
	IsDeleted            *bool
	IsOnline             *bool
	CreatedIp            *string
	Tag                  *string
	Score                *int
	Karma                *int
	Ranking              *int
	Language             *string
	Title                *string
	Balance              *float64
	BalanceCredit        *float64
	BalanceCurrency      *string
	IpWhitelist          *string
	Custom1              *string
	Custom2              *string
	Custom3              *string
	Custom4              *string
	Custom5              *string
	Custom6              *string
	Custom7              *string
	Custom8              *string
	Custom9              *string
	Custom10             *string
	Revision             int64
	// ResultRevision is an optional app-internal output slot. Transport may
	// pass a pointer to learn the persisted post-write revision without
	// changing the historical PatchUser error-only signature.
	ResultRevision *int64
}

func (s *Service) PatchUser(ctx context.Context, command PatchUserCommand) error {
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return err
	}
	if err := validatePatchUserCommand(command); err != nil {
		return err
	}
	// 规范 4.10：可编辑资源写路径必须携带乐观锁前提（本端点约定为 body
	// revision）；缺失不再默认最后写入获胜，直接 428。
	if command.Revision <= 0 {
		return apperrors.NewPreconditionRequired("user patch requires a revision precondition")
	}

	var adminAccessChanged bool
	var resultingRevision int64
	if err := runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Ownership is decided before any mutation, so a cross-tenant request
		// leaves no write and no audit record behind.
		user, err := tx.Users().GetByIDForOrganization(ctx, command.ID, command.OrganizationID)
		if err != nil {
			return err
		}

		if user.Revision != command.Revision {
			// 412 携带当前 revision（规范 4.10：响应体指明当前版本），客户端
			// 重取后可直接重试；409 仅保留给唯一约束等非版本冲突。
			return apperrors.NewWithMeta(apperrors.CodePreconditionFailed,
				"user revision mismatch", map[string]any{"revision": user.Revision})
		}

		// Status/deletion/admin mutations are destructive or privilege-changing
		// operations and need the same platform-target protection as DELETE and
		// password reset. Ordinary profile edits do not probe platform admin
		// tables and remain available to their existing authorized workflows.
		if command.Status != nil || command.IsForbidden != nil || command.IsDeleted != nil || command.IsAdmin != nil {
			if err := assertCanManagePlatformAdmin(ctx, tx, command.ActorIsPlatformAdmin, user.ID); err != nil {
				return err
			}
		}

		demotingAdmin := command.IsAdmin != nil && user.IsAdmin && !*command.IsAdmin
		deactivatingAdmin := patchDeactivatesActiveAdmin(user, command)
		if demotingAdmin && effectiveActorID(ctx, command.ActorID) == user.ID {
			return apperrors.NewForbidden("administrators cannot revoke their own admin flag")
		}
		if demotingAdmin || deactivatingAdmin {
			guard, err := lockAdminFlagMutation(ctx, tx, user.OrganizationID)
			if err != nil {
				return err
			}
			if err := rejectIfLastActiveAdmin(ctx, guard, user); err != nil {
				return err
			}
			adminAccessChanged = true
		} else if command.IsAdmin != nil && user.IsAdmin != *command.IsAdmin {
			// Granting admin also takes the same lock so a concurrent last-admin
			// count can never race with a newly granted administrator.
			if _, err := lockAdminFlagMutation(ctx, tx, user.OrganizationID); err != nil {
				return err
			}
			adminAccessChanged = true
		}

		wasDeactivated := userDeactivated(user)

		if command.ExternalID != nil {
			user.ExternalID = *command.ExternalID
		}
		if command.SignupApplicationID != nil {
			user.SignupApplicationID = *command.SignupApplicationID
		}
		if command.UserType != nil {
			user.UserType = *command.UserType
		}
		if command.Status != nil {
			user.Status = *command.Status
		}
		if command.IsAdmin != nil {
			user.IsAdmin = *command.IsAdmin
		}
		if command.IsForbidden != nil {
			user.IsForbidden = *command.IsForbidden
		}
		if command.IsDeleted != nil {
			if *command.IsDeleted {
				// is_deleted is generated from deleted_at on PostgreSQL and is
				// not sufficient by itself to hide the row from scoped reads.
				// Route the patch through the same soft-delete fact as
				// DeleteUser; restoring a deleted account has no supported
				// endpoint and must not silently clear deleted_at.
				now := s.Clock.Now()
				user.IsDeleted = true
				user.DeletedAt = &now
				if command.IsForbidden == nil {
					user.IsForbidden = true
				}
			} else if user.SoftDeleted() {
				return apperrors.NewUnprocessableEntity("deleted users cannot be restored through patch")
			}
		}
		if command.IsOnline != nil {
			user.IsOnline = *command.IsOnline
		}
		if command.CreatedIp != nil {
			user.CreatedIp = *command.CreatedIp
		}
		if command.Tag != nil {
			user.Tag = *command.Tag
		}
		if command.Score != nil {
			user.Score = *command.Score
		}
		profileChanged := false
		if command.Karma != nil || command.Ranking != nil || command.Language != nil || command.Title != nil {
			if user.Profile.Properties == nil {
				user.Profile.Properties = make(map[string]any)
			}
			if command.Karma != nil {
				user.Profile.Properties["karma"] = *command.Karma
			}
			if command.Ranking != nil {
				user.Profile.Properties["ranking"] = *command.Ranking
			}
			if command.Language != nil {
				user.Profile.Properties[profileKeyLanguage] = *command.Language
			}
			if command.Title != nil {
				user.Profile.Properties[profileKeyTitle] = *command.Title
			}
			profileChanged = true
		}
		if command.Balance != nil {
			user.Balance = *command.Balance
		}
		if command.BalanceCredit != nil {
			user.BalanceCredit = *command.BalanceCredit
		}
		if command.BalanceCurrency != nil {
			user.BalanceCurrency = *command.BalanceCurrency
		}
		if command.IpWhitelist != nil {
			user.IpWhitelist = *command.IpWhitelist
		}
		if command.Custom1 != nil {
			user.Custom1 = *command.Custom1
		}
		if command.Custom2 != nil {
			user.Custom2 = *command.Custom2
		}
		if command.Custom3 != nil {
			user.Custom3 = *command.Custom3
		}
		if command.Custom4 != nil {
			user.Custom4 = *command.Custom4
		}
		if command.Custom5 != nil {
			user.Custom5 = *command.Custom5
		}
		if command.Custom6 != nil {
			user.Custom6 = *command.Custom6
		}
		if command.Custom7 != nil {
			user.Custom7 = *command.Custom7
		}
		if command.Custom8 != nil {
			user.Custom8 = *command.Custom8
		}
		if command.Custom9 != nil {
			user.Custom9 = *command.Custom9
		}
		if command.Custom10 != nil {
			user.Custom10 = *command.Custom10
		}

		user.UpdatedAt = s.Clock.Now()
		user.Revision++
		resultingRevision = user.Revision

		if err := tx.Users().UpdateForOrganization(ctx, user, command.OrganizationID); err != nil {
			return err
		}
		if profileChanged {
			if err := tx.Users().UpdateProfile(ctx, &user.Profile); err != nil {
				return err
			}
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

		// Leaver（ADR-030）：任何由活动进入不可登录状态的转变（禁用、锁定、
		// forbidden、软删除）都必须同事务吊销会话/令牌并投递下游停用事件。
		// 只看 IsForbidden 会让 status=disabled/locked 的旧会话继续有效。
		if !wasDeactivated && userDeactivated(user) {
			if s.JML != nil {
				if err := s.JML.OnUserDeactivated(ctx, tx, user.ID, user.OrganizationID, jml.SafeUserPayload(user)); err != nil {
					return err
				}
			} else if err := jml.RevokeUserAccessWithoutLeaver(ctx, tx, user.ID, s.Clock.Now()); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}

	if command.ResultRevision != nil {
		*command.ResultRevision = resultingRevision
	}
	if adminAccessChanged && s.PermissionCacheInvalidator != nil {
		// The flag changes both frontend permissions and the auth service's
		// IsAdmin branch. A full invalidation also covers an operator changing
		// another account while avoiding a second organization lookup after
		// commit; the TTL remains the fallback for multi-process deployments.
		s.PermissionCacheInvalidator.InvalidateAllPermissionCaches()
	}
	return nil
}

// userDeactivated mirrors the login admission rule: empty/active may sign in;
// disabled, locked, pending verification, forbidden and deleted may not.
func userDeactivated(user *userdomain.User) bool {
	return user == nil || user.IsForbidden || user.SoftDeleted() || user.IsDeleted || !user.IsActiveDirectoryState()
}
