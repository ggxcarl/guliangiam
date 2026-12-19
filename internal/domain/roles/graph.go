package roles

import "sort"

// Graph is an immutable view of one organization's role hierarchy. RoleIDs
// point at parent roles: a user directly bound to a child also receives every
// enabled ancestor's policies. A disabled role breaks traversal at that node.
//
// The graph is keyed by role ID, never by role name. Names are emitted only
// after the closure has been computed so Casbin's user grouping rows keep the
// established (username, role.name, organization-slug) shape.
type Graph struct {
	byID map[string]*Role
}

func NewGraph(roles []*Role) *Graph {
	byID := make(map[string]*Role, len(roles))
	for _, role := range roles {
		if role != nil && role.ID != "" {
			byID[role.ID] = role
		}
	}
	return &Graph{byID: byID}
}

// Roles returns a snapshot of all graph nodes in ID order. Callers overlay a
// just-updated entity when their repository cannot read their own write back.
func (g *Graph) Roles() []*Role {
	if g == nil {
		return nil
	}
	ids := make([]string, 0, len(g.byID))
	for id := range g.byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	roles := make([]*Role, 0, len(ids))
	for _, id := range ids {
		roles = append(roles, g.byID[id])
	}
	return roles
}

func (g *Graph) Role(roleID string) (*Role, bool) {
	if g == nil {
		return nil, false
	}
	role, ok := g.byID[roleID]
	return role, ok
}

// ValidateParents checks that every requested parent exists in this tenant
// graph and that accepting roleID's proposed parent set would not create a
// cycle. Missing and cross-tenant IDs are intentionally indistinguishable to
// callers: the graph contains only the trusted organization.
func (g *Graph) ValidateParents(roleID string, parentIDs []string) (invalidParent bool, cycle bool) {
	if g == nil {
		return len(parentIDs) > 0, false
	}
	for _, parentID := range parentIDs {
		if _, ok := g.byID[parentID]; !ok {
			return true, false
		}
	}
	if roleID == "" {
		return false, false
	}
	// Walk upwards from each proposed parent. Reaching roleID means the new
	// edge closes a cycle. A visited set keeps legacy cycles finite.
	queue := append([]string(nil), parentIDs...)
	visited := make(map[string]struct{}, len(g.byID))
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == roleID {
			return false, true
		}
		if _, seen := visited[current]; seen {
			continue
		}
		visited[current] = struct{}{}
		role, ok := g.byID[current]
		if !ok {
			continue
		}
		queue = append(queue, role.RoleIDs...)
	}
	return false, false
}

// ExpandEnabledNames returns the sorted, deduplicated role names reachable
// from directRoleIDs. Missing parents (for example a legacy dangling ID after
// deletion) contribute no authority and stop that branch.
func (g *Graph) ExpandEnabledNames(directRoleIDs []string) []string {
	roles := g.ExpandEnabledRoles(directRoleIDs)
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, role.Name)
	}
	sort.Strings(names)
	return names
}

// ExpandEnabledRoles is ExpandEnabledNames with role identity preserved for
// effective-permission attribution and ancestor policy lookup.
func (g *Graph) ExpandEnabledRoles(directRoleIDs []string) []*Role {
	if g == nil {
		return nil
	}
	visited := make(map[string]struct{}, len(g.byID))
	queue := append([]string(nil), directRoleIDs...)
	roles := make([]*Role, 0)
	for len(queue) > 0 {
		roleID := queue[0]
		queue = queue[1:]
		if _, seen := visited[roleID]; seen {
			continue
		}
		role, ok := g.byID[roleID]
		if !ok || role == nil || !role.IsEnabled || role.Name == "" {
			continue
		}
		visited[roleID] = struct{}{}
		roles = append(roles, role)
		queue = append(queue, role.RoleIDs...)
	}
	sort.Slice(roles, func(i, j int) bool { return roles[i].Name < roles[j].Name })
	return roles
}

// InheritanceEdges returns enabled child→enabled parent name edges for the
// request-time Casbin graph. A disabled node has neither outgoing nor incoming
// edges, so no permission from that role or any higher ancestor can flow
// through it. Role names, not IDs, are the grouping subjects because request
// policies are written against role names.
func (g *Graph) InheritanceEdges() [][2]string {
	if g == nil {
		return nil
	}
	edges := make([][2]string, 0)
	for _, child := range g.byID {
		if child == nil || !child.IsEnabled || child.Name == "" {
			continue
		}
		for _, parentID := range child.RoleIDs {
			parent, ok := g.byID[parentID]
			if !ok || parent == nil || !parent.IsEnabled || parent.Name == "" {
				continue
			}
			edges = append(edges, [2]string{child.Name, parent.Name})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i][0] != edges[j][0] {
			return edges[i][0] < edges[j][0]
		}
		return edges[i][1] < edges[j][1]
	})
	return edges
}

// AffectedBy returns changedRoleID and every descendant whose effective role
// closure can contain it. Role enable/disable and parent-edge changes for the
// returned set require user reprojection.
func (g *Graph) AffectedBy(changedRoleID string) []string {
	if g == nil || changedRoleID == "" {
		return nil
	}
	affected := map[string]struct{}{changedRoleID: {}}
	queue := []string{changedRoleID}
	for len(queue) > 0 {
		parentID := queue[0]
		queue = queue[1:]
		for _, role := range g.byID {
			if _, already := affected[role.ID]; already {
				continue
			}
			for _, candidate := range role.RoleIDs {
				if candidate != parentID {
					continue
				}
				affected[role.ID] = struct{}{}
				queue = append(queue, role.ID)
				break
			}
		}
	}
	ids := make([]string, 0, len(affected))
	for id := range affected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// WithoutParent returns a copy of role with parentID removed. DeleteRole uses
// it to keep persisted child RoleIDs from retaining a dangling reference.
func WithoutParent(role *Role, parentID string) *Role {
	if role == nil {
		return nil
	}
	next := *role
	next.RoleIDs = make([]string, 0, len(role.RoleIDs))
	for _, candidate := range role.RoleIDs {
		if candidate != parentID {
			next.RoleIDs = append(next.RoleIDs, candidate)
		}
	}
	return &next
}
