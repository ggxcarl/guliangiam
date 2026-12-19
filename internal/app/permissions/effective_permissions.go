package permissions

import (
	"context"
	"sort"
	"strings"

	"github.com/guliangiam/guliangiam/internal/app/uow"
	roledomain "github.com/guliangiam/guliangiam/internal/domain/roles"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// EffectivePermission is one resource/action grant a user receives through a
// bound role. Role names the binding the grant came from so the console can
// explain why the user holds it.
type EffectivePermission struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
	Role     string `json:"role"`
}

// ListUserEffectivePermissions expands every role bound to the user through the
// tenant's Casbin policies (role inheritance included) and returns the
// deduplicated grants. It is a read-only, tenant-scoped query: a user id from
// another organization is reported exactly like a missing one.
func (s *Service) ListUserEffectivePermissions(ctx context.Context, organizationID, userID string) ([]EffectivePermission, error) {
	orgID := strings.TrimSpace(organizationID)
	if orgID == "" {
		return nil, apperrors.NewInvalidArgument("organizationId is required")
	}
	if strings.TrimSpace(userID) == "" {
		return nil, apperrors.NewInvalidArgument("userId is required")
	}
	if s.CasbinManager == nil {
		return nil, apperrors.NewUnavailable("permission policy engine is not configured")
	}

	user, err := s.UOW.Users().GetByIDForOrganization(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	// MySQL aggregates do not eager-load role bindings, and JIT grants must
	// not be presented as ordinary effective role permissions. The snapshot
	// is exposed only by real UoW implementations; legacy/nil-embedded test
	// doubles retain their aggregate fixture behavior.
	excluded := make(map[string]struct{})
	if provider, ok := any(s.UOW).(interface {
		UserRoleBindingSnapshot(context.Context, string) ([]userdomain.UserRoleBinding, []string, error)
	}); ok {
		bindings, jitRoleIDs, err := provider.UserRoleBindingSnapshot(ctx, userID)
		if err != nil {
			return nil, err
		}
		user.RoleBindings = bindings
		for _, roleID := range jitRoleIDs {
			excluded[roleID] = struct{}{}
		}
	}

	grants := make([]EffectivePermission, 0)
	seen := make(map[string]struct{})
	collectRole := func(role *roledomain.Role) {
		if role == nil || role.Name == "" {
			return
		}
		policies, err := s.CasbinManager.GetOrgSubjectPolicies(orgID, role.Name)
		if err != nil || len(policies) == 0 {
			// casbin_rules usually stores the raw role name, but some deployments
			// normalize the subject ("<org>-<name>", lowercase). Mirror the login
			// resolver so both layouts expand to the same grants.
			actor := normalizedSubject(role.Name, orgID)
			if actor != role.Name {
				policies, err = s.CasbinManager.GetOrgSubjectPolicies(orgID, actor)
			}
		}
		if err != nil || len(policies) == 0 {
			return
		}
		for _, policy := range policies {
			if len(policy) < 4 {
				continue
			}
			resource, action := policy[2], policy[3]
			if resource == "" || action == "" {
				continue
			}
			// GetOrgSubjectPolicies expands ancestors and returns p[0] as the
			// role that actually owns the grant. Attribute and deduplicate by
			// that subject so querying child then parent does not emit the same
			// parent policy once under each role.
			sourceRole := role.Name
			if policy[0] != "" {
				sourceRole = policy[0]
			}
			key := resource + "\x00" + action + "\x00" + sourceRole
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			grants = append(grants, EffectivePermission{Resource: resource, Action: action, Role: sourceRole})
		}
	}

	if _, ok := s.UOW.Roles().(roledomain.GraphRepository); ok {
		// Expand the same DB role graph used by request-time grouping projection.
		// Parent grants are attributed to the role that owns the p policy; JIT
		// role IDs remain excluded from ordinary effective permissions. The
		// shared organization lock and all reads run in one transaction.
		err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx uow.UnitOfWork) error {
			roleRepo := tx.Roles()
			graphStore, ok := roleRepo.(roledomain.GraphRepository)
			if !ok {
				return nil
			}
			if err := graphStore.LockRoleGraphForOrganization(ctx, orgID); err != nil {
				return err
			}
			allRoles, err := graphStore.ListAllForOrganization(ctx, orgID)
			if err != nil {
				return err
			}
			directIDs := make([]string, 0, len(user.RoleBindings))
			for _, binding := range user.RoleBindings {
				if _, skip := excluded[binding.RoleID]; skip {
					continue
				}
				directIDs = append(directIDs, binding.RoleID)
			}
			for _, role := range roledomain.NewGraph(allRoles).ExpandEnabledRoles(directIDs) {
				collectRole(role)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		for _, binding := range user.RoleBindings {
			if _, skip := excluded[binding.RoleID]; skip {
				continue
			}
			role, err := s.UOW.Roles().GetByIDForOrganization(ctx, binding.RoleID, orgID)
			if err != nil {
				// A binding can outlive the role row for a moment during deletion;
				// skip it rather than failing the whole read.
				continue
			}
			collectRole(role)
		}
	}

	sort.Slice(grants, func(i, j int) bool {
		if grants[i].Resource != grants[j].Resource {
			return grants[i].Resource < grants[j].Resource
		}
		if grants[i].Action != grants[j].Action {
			return grants[i].Action < grants[j].Action
		}
		return grants[i].Role < grants[j].Role
	})
	return grants, nil
}

// normalizedSubject mirrors the login-side Casbin subject normalization used
// when a deployment stores "<org>-<role>" lowercased instead of the raw name.
func normalizedSubject(slug, orgID string) string {
	actor := strings.TrimSpace(slug)
	actor = strings.TrimPrefix(actor, orgID+"-")
	actor = strings.TrimPrefix(actor, "built-in-")
	return strings.ToLower(actor)
}
