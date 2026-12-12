package organizations

import (
	"context"
	"database/sql"
	"encoding/json"

	domain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// queryLockOrganizationTree uses InnoDB row locks rather than GET_LOCK: the
// latter is connection-scoped and survives COMMIT/ROLLBACK, which would leak a
// global lock back into the pool. Locking every live organization serializes
// concurrent parent checks; a missing table row cannot bypass the lock because
// the organizations table itself is part of the same transaction.
const queryLockOrganizationTree = `
SELECT id FROM organizations WHERE deleted_at IS NULL ORDER BY id FOR UPDATE`

const queryListPolicyInheritance = `
SELECT policy_key, mode, COALESCE(source_organization_id, '')
FROM organization_policy_inheritance
WHERE organization_id = ?
ORDER BY policy_key`

const queryGetMFAPolicyOrganization = `
SELECT o.id, COALESCE(o.parent_id, ''), COALESCE(s.mfa_items, JSON_ARRAY())
FROM organizations AS o
LEFT JOIN organization_settings AS s ON s.organization_id = o.id
WHERE o.id = ? AND o.deleted_at IS NULL`

const queryListOrganizationTopology = `
SELECT id, COALESCE(parent_id, ''), slug, display_name
FROM organizations
WHERE deleted_at IS NULL
ORDER BY slug, id`

// LockOrganizationTreeForMutation locks existing organization rows for the
// lifetime of the current *sql.Tx. New-root creation by a concurrent transaction
// may not conflict with the gap predicate, but it cannot introduce a cycle: a
// new node has no children and is validated against a stable parent chain.
func (r Repository) LockOrganizationTreeForMutation(ctx context.Context) error {
	rows, err := r.db.QueryContext(ctx, queryLockOrganizationTree)
	if err != nil {
		return apperrors.WrapInternal(err, "lock organization tree for mutation")
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return apperrors.WrapInternal(err, "scan organization tree lock")
		}
	}
	if err := rows.Err(); err != nil {
		return apperrors.WrapInternal(err, "iterate organization tree lock")
	}
	return nil
}

// ListPolicyInheritance returns declared policy rules for one organization.
// The explicit organization predicate is mandatory because MySQL has no RLS;
// callers must resolve the organization through their trusted tenant scope.
func (r Repository) ListPolicyInheritance(ctx context.Context, organizationID string) ([]domain.PolicyInheritanceRule, error) {
	rows, err := r.db.QueryContext(ctx, queryListPolicyInheritance, organizationID)
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "list policy inheritance")
	}
	defer rows.Close()

	rules := make([]domain.PolicyInheritanceRule, 0)
	for rows.Next() {
		var rule domain.PolicyInheritanceRule
		var mode string
		var source sql.NullString
		if err := rows.Scan(&rule.PolicyKey, &mode, &source); err != nil {
			return nil, apperrors.WrapInternalf(err, "scan policy inheritance")
		}
		rule.Mode = domain.PolicyMode(mode)
		rule.SourceOrganizationID = source.String
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, apperrors.WrapInternalf(err, "iterate policy inheritance")
	}
	return rules, nil
}

// ListOrganizationTopology returns topology rows for application-level root
// filtering. MySQL has no RLS and this method is wired only as the policy
// reader behind an already-authorized parent-move endpoint; the service
// discards every node that does not reach the target's authorized root.
func (r Repository) ListOrganizationTopology(ctx context.Context, rootOrganizationID string) ([]domain.OrganizationTopologyNode, error) {
	rows, err := r.db.QueryContext(ctx, queryListOrganizationTopology)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "list organization topology")
	}
	defer rows.Close()
	nodes := make([]domain.OrganizationTopologyNode, 0)
	for rows.Next() {
		var node domain.OrganizationTopologyNode
		if err := rows.Scan(&node.ID, &node.ParentID, &node.Slug, &node.DisplayName); err != nil {
			return nil, apperrors.WrapInternal(err, "scan organization topology")
		}
		nodes = append(nodes, node)
	}
	if err := rows.Err(); err != nil {
		return nil, apperrors.WrapInternal(err, "iterate organization topology")
	}
	byID := make(map[string]domain.OrganizationTopologyNode, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	filtered := make([]domain.OrganizationTopologyNode, 0, len(nodes))
	for _, node := range nodes {
		if mysqlTopologyBelongsToRoot(node.ID, rootOrganizationID, byID) {
			filtered = append(filtered, node)
		}
	}
	return filtered, nil
}

func mysqlTopologyBelongsToRoot(id, rootID string, byID map[string]domain.OrganizationTopologyNode) bool {
	seen := make(map[string]struct{})
	for current := id; current != ""; {
		if current == rootID {
			return true
		}
		if _, exists := seen[current]; exists {
			return false
		}
		seen[current] = struct{}{}
		node, ok := byID[current]
		if !ok {
			return false
		}
		current = node.ParentID
	}
	return false
}

// GetMFAPolicyOrganization reads the narrow parent/policy snapshot by exact
// organization ID. MySQL has no RLS; the ID comes from the already-authorized
// target's parent chain, never directly from request input.
func (r Repository) GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*domain.MFAPolicyOrganization, error) {
	var snapshot domain.MFAPolicyOrganization
	var rawItems []byte
	err := r.db.QueryRowContext(ctx, queryGetMFAPolicyOrganization, organizationID).
		Scan(&snapshot.ID, &snapshot.ParentID, &rawItems)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, apperrors.NewNotFound("organization not found")
		}
		return nil, apperrors.WrapInternal(err, "read organization mfa policy")
	}
	if len(rawItems) > 0 {
		if err := json.Unmarshal(rawItems, &snapshot.MfaItems); err != nil {
			return nil, apperrors.WrapInternal(err, "decode organization mfaItems")
		}
	}
	return &snapshot, nil
}
