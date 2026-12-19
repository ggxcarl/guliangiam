package invitations

import (
	"context"
	"errors"
	"strings"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/invitations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func (s *Service) CreateInvitation(ctx context.Context, command CreateInvitationCommand) (*domain.Invitation, error) {
	// HTTP handlers replace the body organization with TrustedOrganizationID;
	// non-HTTP callers must likewise supply an already-authorized tenant.
	if err := validateCreateInvitationCommand(command); err != nil {
		return nil, err
	}

	id, err := s.UUID.NewString()
	if err != nil {
		return nil, err
	}

	// Independent CSPRNG secret for user-facing URLs (BE-A-01): never derived
	// from the UUIDv7 row id, whose first characters are a predictable
	// millisecond timestamp.
	code, err := generateInvitationCode()
	if err != nil {
		return nil, err
	}

	// append([]string(nil), x...) 当 x 为 nil 时返回 nil，
	// repo 显式 INSERT role_ids/group_ids（ARRAY NOT NULL）→ 触发约束。
	// 必须显式做 nil→空数组 转换，与 organizations.NewOrganization 同构。
	roleIDs := command.RoleIDs
	if roleIDs == nil {
		roleIDs = []string{}
	}
	groupIDs := command.GroupIDs
	if groupIDs == nil {
		groupIDs = []string{}
	}

	invitedBy := strings.TrimSpace(command.InvitedBy)
	actorID := strings.TrimSpace(command.ActorUserID)
	if command.ActorBound && !command.ActorPrivileged {
		if actorID == "" {
			return nil, apperrors.NewForbidden("authenticated actor is required")
		}
		if invitedBy == "" {
			invitedBy = actorID
		}
		if invitedBy != actorID {
			return nil, apperrors.NewForbidden("invitedBy must match the authenticated user")
		}
	}

	now := s.Clock.Now()
	// 有效期：command.ValidDays 为 0 时沿用默认 7 天（校验层已限定 1..365）。
	validDays := command.ValidDays
	if validDays == 0 {
		validDays = 7
	}
	invitation := &domain.Invitation{
		ID:             id,
		OrganizationID: command.OrganizationID,
		Email:          command.Email,
		Code:           code,
		RoleIDs:        roleIDs,
		GroupIDs:       groupIDs,
		Status:         domain.StatusPending,
		ExpiresAt:      now.Add(time.Duration(validDays) * 24 * time.Hour),
		InvitedBy:      invitedBy,
		CreatedAt:      now,
		UpdatedAt:      now,
		Revision:       1,
	}

	return invitation, runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// Invitation role/group IDs are persisted and later consumed by public
		// acceptance. Resolve every reference under the trusted organization
		// before inserting the invitation so a foreign or missing ID cannot
		// create a broken/privileged invitation. Nil repository accessors keep
		// legacy narrow test doubles compatible; production UoWs return stores.
		if len(roleIDs) > 0 {
			if roles := tx.Roles(); roles != nil {
				for _, roleID := range roleIDs {
					if _, err := roles.GetByIDForOrganization(ctx, roleID, command.OrganizationID); err != nil {
						return err
					}
				}
			}
		}
		if len(groupIDs) > 0 {
			if groups := tx.Groups(); groups != nil {
				for _, groupID := range groupIDs {
					if _, err := groups.GetByIDForOrganization(ctx, groupID, command.OrganizationID); err != nil {
						return err
					}
				}
			}
		}
		if invitedBy != "" {
			if _, err := tx.Users().GetByIDForOrganization(ctx, invitedBy, command.OrganizationID); err != nil {
				var appErr *apperrors.Error
				if errors.As(err, &appErr) && appErr.Code == apperrors.CodeNotFound {
					return apperrors.NewInvalidArgument("invitedBy must identify a user in the target organization")
				}
				return err
			}
		}
		if err := tx.Invitations().Create(ctx, invitation); err != nil {
			return err
		}
		if err := s.embedAuditEvent(
			tx,
			ctx,
			invitation.OrganizationID,
			"invitations.create",
			invitation.ID,
			"invitations.create",
			map[string]any{},
		); err != nil {
			return err
		}
		return nil
	})
}
