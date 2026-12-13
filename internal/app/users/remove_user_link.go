package users

import (
	"context"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// errUserLinkNotFound marks the specific "collection entry absent" outcome,
// as opposed to a missing user, role or database row during the transaction.
// Callers can safely use it to recover an idempotent post-commit side effect.
var errUserLinkNotFound = apperrors.NewNotFound("user link not found")

// mutateUserLinks 是「从用户的某个链接集合中移除一项」的共享实现：
// 取 scoped 聚合 → mutate 改写集合 → 乐观锁更新 → 替换子表 → 同事务写审计。
// 角色绑定与群组成员两个用例除类型、集合字段与审计动作外完全相同；
// 共享一份实现可保证事务边界与审计载荷只有一处定义。
//
// mutate 返回 false 表示目标子资源不存在：此时不写、不审计，统一 NotFound。
func (s *Service) mutateUserLinks(
	ctx context.Context,
	organizationID, userID string,
	auditAction string,
	mutate func(*userdomain.User) bool,
	replace func(context.Context, appuow.UnitOfWork, *userdomain.User) error,
) error {
	_, err := s.mutateUserLinksWithUser(ctx, organizationID, userID, auditAction, mutate, replace)
	return err
}

// mutateUserLinksWithUser is mutateUserLinks plus the authorized aggregate
// observed in the transaction. The returned user is nil when the target link
// is absent, allowing role deletion to distinguish an existing user's missing
// binding from a missing/cross-tenant user.
func (s *Service) mutateUserLinksWithUser(
	ctx context.Context,
	organizationID, userID string,
	auditAction string,
	mutate func(*userdomain.User) bool,
	replace func(context.Context, appuow.UnitOfWork, *userdomain.User) error,
	beforeMutate ...func(context.Context, appuow.UnitOfWork, *userdomain.User) error,
) (*userdomain.User, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(userID) == "" {
		return nil, apperrors.NewInvalidArgument("userID is required")
	}

	var authorizedUser *userdomain.User
	err := runInTx(ctx, s.UOW, func(ctx context.Context, tx appuow.UnitOfWork) error {
		// {id} comes from the URL: resolve the aggregate through the trusted
		// tenant before reading or mutating any child collection.
		user, err := tx.Users().GetByIDForOrganization(ctx, userID, organizationID)
		if err != nil {
			return err
		}
		authorizedUser = user
		for _, guard := range beforeMutate {
			if guard == nil {
				continue
			}
			if err := guard(ctx, tx, user); err != nil {
				return err
			}
		}

		if !mutate(user) {
			return errUserLinkNotFound
		}
		user.UpdatedAt = s.Clock.Now()
		user.Revision++

		if err := tx.Users().UpdateForOrganization(ctx, user, organizationID); err != nil {
			return err
		}

		if err := replace(ctx, tx, user); err != nil {
			return err
		}

		return s.embedAuditEvent(
			tx,
			ctx,
			user.OrganizationID,
			"",
			auditAction,
			"User",
			user.ID,
			auditAction,
			auditAction,
			map[string]any{},
		)
	})
	if err != nil {
		return authorizedUser, err
	}
	return authorizedUser, nil
}
