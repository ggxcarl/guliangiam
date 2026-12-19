package users

import (
	"context"

	domain "github.com/guliangiam/guliangiam/internal/domain/users"
)

// JML (ADR-030) 精细化角色绑定能力：domain users.Repository 只有全量
// ReplaceRoleBindings，Joiner 逐条创建 / Leaver 清理需要单条语义。
// 这些方法不进入 domain 接口，由 app/jml 适配器做能力断言（MySQL 镜像
// 未实现，OPEN-API-37）。

func (r Repository) CreateRoleBinding(ctx context.Context, binding *domain.UserRoleBinding) error {
	_, err := r.db.Exec(ctx, queryInsertUserRoleBindingIgnore, binding.UserID, binding.RoleID)
	return err
}

func (r Repository) DeleteRoleBinding(ctx context.Context, userID, roleID string) error {
	_, err := r.db.Exec(ctx, queryDeleteSingleUserRoleBinding, userID, roleID)
	return err
}

func (r Repository) DeleteRoleBindingsByUser(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx, queryDeleteUserRoleBindings, userID)
	return err
}

// LockRoleBindingsByUser takes shared locks on every role currently bound to
// the user. Role deletion takes the corresponding exclusive role lock, so a
// projection cannot read an old name and write it after terminal cleanup.
func (r Repository) LockRoleBindingsByUser(ctx context.Context, userID string) error {
	rows, err := r.db.Query(ctx, queryLockRoleBindingsForUser, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var roleID string
		if err := rows.Scan(&roleID); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ListActiveUserIDsByRole returns direct, non-deleted binding subjects for
// role enable/disable fan-out. The projection itself reloads each user's
// current enabled role set, so no role list is embedded in the event.
func (r Repository) ListActiveUserIDsByRole(ctx context.Context, roleID string) ([]string, error) {
	rows, err := r.db.Query(ctx, queryListActiveUserIDsByRole, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListActiveUserIDsByRoleIDs returns distinct non-deleted users directly
// bound to any of roleIDs. Role-change fan-out first computes the affected
// descendant set in app and then asks for direct subjects of those roles.
func (r Repository) ListActiveUserIDsByRoleIDs(ctx context.Context, roleIDs []string) ([]string, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.Query(ctx, queryListActiveUserIDsByRoleIDs, roleIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListJITRoleBindingIDs returns role grants owned by IGA lifecycles. Ordinary
// role replacement must preserve them and must not report them as removed.
func (r Repository) ListJITRoleBindingIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.Query(ctx, queryListJITRoleBindingIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r Repository) ListRoleBindingsByUser(ctx context.Context, userID string) ([]domain.UserRoleBinding, error) {
	rows, err := r.db.Query(ctx, queryListRoleBindingsByUser, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bindings := make([]domain.UserRoleBinding, 0)
	for rows.Next() {
		var uid, roleID string
		if err := rows.Scan(&uid, &roleID); err != nil {
			return nil, err
		}
		bindings = append(bindings, domain.UserRoleBinding{UserID: uid, RoleID: roleID})
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}
	return bindings, nil
}
