package casbin

import (
	"context"
	"strings"

	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// RoleInheritanceMarker distinguishes role→parent edges from user→role rows
// even when a username equals a role name. It is stored in v3, outside the
// three fields loaded by the request matcher.
const RoleInheritanceMarker = "role-inheritance:v1"

// ReplaceRoleInheritance atomically replaces marked role→parent name edges.
// User g rows and p policies are never targeted.
func (s Store) ReplaceRoleInheritance(ctx context.Context, orgSlug string, edges [][2]string, legacyRoleIDs []string) error {
	if s.db == nil || s.enforcerID == "" || strings.TrimSpace(orgSlug) == "" {
		return nil
	}
	beginner, ok := s.db.(mysqlshared.Beginner)
	if !ok {
		return apperrors.NewInternal("casbin policy store requires a transaction-capable handle")
	}
	tx, err := beginner.BeginTx(ctx, nil)
	if err != nil {
		return apperrors.WrapInternal(err, "begin role inheritance transaction")
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM `casbin_rules` WHERE enforcer_id = ? AND ptype = 'g' AND v3 = ?",
		s.enforcerID, RoleInheritanceMarker); err != nil {
		return apperrors.WrapInternal(err, "delete role inheritance edges")
	}
	if len(legacyRoleIDs) > 0 {
		query := "DELETE FROM `casbin_rules` WHERE enforcer_id = ? AND ptype = 'g' AND v2 = '' AND (v0 IN (" +
			placeholders(len(legacyRoleIDs)) + ") OR v1 IN (" + placeholders(len(legacyRoleIDs)) + "))"
		args := make([]any, 0, 1+2*len(legacyRoleIDs))
		args = append(args, s.enforcerID)
		for _, id := range legacyRoleIDs {
			args = append(args, id)
		}
		for _, id := range legacyRoleIDs {
			args = append(args, id)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return apperrors.WrapInternal(err, "delete legacy role-id inheritance edges")
		}
	}
	for _, edge := range edges {
		child, parent := strings.TrimSpace(edge[0]), strings.TrimSpace(edge[1])
		if child == "" || parent == "" {
			continue
		}
		id, err := platformuuid.V7Generator{}.NewString()
		if err != nil {
			return apperrors.WrapInternal(err, "generate role inheritance id")
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO `casbin_rules` (id, enforcer_id, ptype, v0, v1, v2, v3) VALUES (?, ?, 'g', ?, ?, ?, ?) ON DUPLICATE KEY UPDATE id = id",
			id, s.enforcerID, child, parent, orgSlug, RoleInheritanceMarker); err != nil {
			return apperrors.WrapInternal(err, "insert role inheritance edge")
		}
	}
	if err := tx.Commit(); err != nil {
		return apperrors.WrapInternal(err, "commit role inheritance edges")
	}
	return nil
}

// ReplaceUserGroupings 在事务内按 (username, orgSlug) 重写角色继承的 g-规则：
// 先删该用户全部 g 行，再逐条插入，重复行由唯一键的 ON DUPLICATE KEY 兜住。
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func (s Store) ReplaceUserGroupings(ctx context.Context, username, orgSlug string, roleNames []string) error {
	if strings.TrimSpace(username) == "" || strings.TrimSpace(orgSlug) == "" {
		return nil
	}
	beginner, ok := s.db.(mysqlshared.Beginner)
	if !ok {
		return apperrors.NewInternal("casbin policy store requires a transaction-capable handle")
	}
	tx, err := beginner.BeginTx(ctx, nil)
	if err != nil {
		return apperrors.WrapInternal(err, "begin casbin grouping transaction")
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, qDeleteGroupingsForUser, s.enforcerID, username); err != nil {
		return apperrors.WrapInternal(err, "delete casbin groupings")
	}
	for _, roleName := range roleNames {
		roleName = strings.TrimSpace(roleName)
		if roleName == "" {
			continue
		}
		id, err := platformuuid.V7Generator{}.NewString()
		if err != nil {
			return apperrors.WrapInternal(err, "generate casbin grouping id")
		}
		if _, err := tx.ExecContext(ctx, qInsertGrouping, id, s.enforcerID, username, roleName, orgSlug); err != nil {
			return apperrors.WrapInternal(err, "insert casbin grouping")
		}
	}
	if err := tx.Commit(); err != nil {
		return apperrors.WrapInternal(err, "commit casbin groupings")
	}
	return nil
}
