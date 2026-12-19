package organizations

import (
	"context"
	"errors"
	"strings"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

type ListOrganizationsQuery struct {
	Page     int
	PageSize int
	Keyword  string
	Status   string
}

func (s *Service) ListOrganizations(ctx context.Context, query ListOrganizationsQuery) ([]OrganizationListItem, int64, error) {
	// targeted/unknown 平台管理员在 RLS 提升后只能看见本次显式授权的租户；
	// 没有显式 target 时返回空集（不是全量目录）。
	if organizations, scoped, err := s.listOrganizationsInAdminScope(ctx); err != nil {
		return nil, 0, err
	} else if scoped {
		if len(organizations) == 0 || !matchesOrganizationListQuery(organizations[0], query) {
			return []OrganizationListItem{}, 0, nil
		}
		return []OrganizationListItem{toListItem(organizations[0])}, 1, nil
	}

	organizationID, err := s.organizationListBoundary(ctx)
	if err != nil {
		return nil, 0, err
	}

	// 管理后台与 OrganizationSelect 的数据源：普通/cross 会话显式携带可信
	// 组织谓词，不能只依赖 PG RLS；all-scope/system 才允许空值全量查询。
	organizations, total, err := s.UOW.Organizations().List(ctx, orgdomain.ListQuery{
		Page: query.Page, PageSize: query.PageSize, Keyword: query.Keyword,
		Status: query.Status, OrganizationID: organizationID,
	})
	if err != nil {
		return nil, 0, err
	}

	items := make([]OrganizationListItem, 0, len(organizations))
	for _, organization := range organizations {
		items = append(items, toListItem(organization))
	}

	return items, total, nil
}

// organizationListBoundary derives the only organization ID a collection may
// read without an all-scope decision. The request itself never supplies this
// value. A missing scope is rejected rather than interpreted as all tenants.
func (s *Service) organizationListBoundary(ctx context.Context) (string, error) {
	scope := tenantctx.TenantScopeFromContext(ctx)
	// An authorized explicit target is always a single-tenant boundary.
	if scope.Mode == tenantctx.TenantFilterCross {
		return s.normalizeOrganizationID(ctx, scope.OrganizationID)
	}
	// super_admin/system is the actual RLS/bypass decision. It intentionally
	// ignores the source organization ID carried by an all-scope session. A mere
	// AdminScopeAll annotation without this mode must not widen an optional
	// MySQL query to every tenant.
	if scope.Mode == tenantctx.TenantFilterSuperAdmin || scope.Mode == tenantctx.TenantFilterSystem {
		return "", nil
	}
	if organizationID := strings.TrimSpace(scope.OrganizationID); organizationID != "" {
		resolved, err := s.normalizeOrganizationID(ctx, organizationID)
		if err == nil || scope.Mode == tenantctx.TenantFilterCross {
			return resolved, err
		}
		// Synthetic/legacy test and embedded sessions can carry a non-UUID
		// organization ID while the same trusted scope carries its slug. Only
		// the home-tenant path gets this fallback; an explicit cross target
		// must never be replaced by the source organization name.
		if organizationName := strings.TrimSpace(scope.OrganizationName); organizationName != "" &&
			organizationName != organizationID {
			return s.normalizeOrganizationID(ctx, organizationName)
		}
		return "", err
	}
	return "", apperrors.NewForbidden("organization context is required")
}

// normalizeOrganizationID preserves UUID boundaries and resolves the legacy
// session fallback that carries an organization slug. MySQL cannot compare a
// UUID primary key to that slug directly.
func (s *Service) normalizeOrganizationID(ctx context.Context, organizationID string) (string, error) {
	if platformuuid.IsValid(organizationID) {
		return organizationID, nil
	}
	organization, err := s.UOW.Organizations().GetBySlug(ctx, organizationID)
	if err != nil {
		return "", err
	}
	if organization == nil || strings.TrimSpace(organization.ID) == "" {
		return "", apperrors.NewForbidden("organization context is invalid")
	}
	// The ID comes from the repository row selected by the trusted slug lookup,
	// not directly from request input. Requiring UUID here would reject valid
	// legacy/embedded organization keys even though the stored primary key is
	// the value the repository must compare.
	return organization.ID, nil
}

// listOrganizationsInAdminScope 返回本次请求允许平台管理员看到的组织集合。
//
//	scoped=false → 不是受限作用域（普通用户 / all / 未分类），调用方沿用原查询。
//	scoped=true  → 作用域为 targeted/none/unknown：有显式授权 target 时只返回该组织，
//	               没有显式 target 时返回空集。
func (s *Service) listOrganizationsInAdminScope(ctx context.Context) ([]*orgdomain.Organization, bool, error) {
	scope, ok := scopeauthorizer.AdminScopeFromContext(ctx)
	if !ok || scope.GrantsAllTenants() {
		return nil, false, nil
	}

	target, hasTarget := scopeauthorizer.AuthorizedTargetTenantFromContext(ctx)
	if !hasTarget {
		return nil, true, nil
	}

	organization, err := s.UOW.Organizations().GetByID(ctx, target.String())
	if err != nil {
		var appErr *apperrors.Error
		if errors.As(err, &appErr) && appErr.Code == apperrors.CodeNotFound {
			return nil, true, nil
		}
		return nil, true, err
	}
	if organization == nil {
		return nil, true, nil
	}
	return []*orgdomain.Organization{organization}, true, nil
}

// matchesOrganizationListQuery 复刻仓储 List 的过滤语义（slug/display_name 模糊、
// status 精确），用于受限作用域下只做单行读取时保持同一查询结果。
func matchesOrganizationListQuery(organization *orgdomain.Organization, query ListOrganizationsQuery) bool {
	if query.Status != "" && organization.Status != query.Status {
		return false
	}
	if query.Keyword == "" {
		return true
	}
	keyword := strings.ToLower(query.Keyword)
	return strings.Contains(strings.ToLower(organization.Slug), keyword) ||
		strings.Contains(strings.ToLower(organization.DisplayName), keyword)
}
