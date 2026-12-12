package organizations

import (
	"context"
	"encoding/json"

	domain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// queryLockOrganizationTree serializes every parent mutation through one
// transaction-scoped advisory lock. hashtextextended only chooses a lock key;
// a collision merely serializes independent trees, it cannot bypass the lock.
const queryLockOrganizationTree = `
SELECT pg_advisory_xact_lock(hashtextextended('guliangiam.organization-tree', 0))`

const queryListPolicyInheritance = `
SELECT policy_key, mode, COALESCE(source_organization_id::text, '')
FROM guliangiam.organization_policy_inheritance
WHERE organization_id = $1
ORDER BY policy_key`

const queryGetMFAPolicyOrganization = `
SELECT o.id::text,
       COALESCE(o.parent_id::text, ''),
       COALESCE(s.mfa_items, '[]'::jsonb)
FROM guliangiam.organizations AS o
LEFT JOIN guliangiam.organization_settings AS s ON s.organization_id = o.id
WHERE o.id = $1
  AND o.deleted_at IS NULL`

const queryListOrganizationTopology = `
WITH RECURSIVE tree AS (
    SELECT o.id, o.parent_id, o.slug, o.display_name, ARRAY[o.id] AS path
    FROM guliangiam.organizations AS o
    WHERE o.deleted_at IS NULL AND o.id = $1
    UNION ALL
    SELECT child.id, child.parent_id, child.slug, child.display_name, parent.path || child.id
    FROM guliangiam.organizations AS child
    JOIN tree AS parent ON child.parent_id = parent.id
    WHERE child.deleted_at IS NULL
      AND NOT child.id = ANY(parent.path)
)
SELECT id::text, COALESCE(parent_id::text, ''), slug, display_name
FROM tree
ORDER BY slug, id`

// LockOrganizationTreeForMutation takes a transaction-scoped global tree
// mutation lock. The repository is bound to the request transaction, so the
// lock releases on commit/rollback and cannot leak to another pooled session.
func (r Repository) LockOrganizationTreeForMutation(ctx context.Context) error {
	if _, err := r.db.Exec(ctx, queryLockOrganizationTree); err != nil {
		return apperrors.WrapInternal(err, "lock organization tree for mutation")
	}
	return nil
}

// ListPolicyInheritance returns the declared rules for one tenant organization.
// When the repository was constructed with a root pool, reads are system-scoped
// so child-enrollment policy resolution can see ancestor rules under RLS.
func (r Repository) ListPolicyInheritance(ctx context.Context, organizationID string) ([]domain.PolicyInheritanceRule, error) {
	if r.policyPool != nil {
		return withSystemPolicyConn(ctx, r.policyPool, func(ctx context.Context, q policyQuerier) ([]domain.PolicyInheritanceRule, error) {
			return queryPolicyInheritance(ctx, q, organizationID)
		})
	}
	return queryPolicyInheritance(ctx, r.db, organizationID)
}

type policyQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// mfaPolicyPool is intentionally narrow so the system-context acquisition and
// connection release contract can be tested without a real PostgreSQL server.
type mfaPolicyPool interface {
	Acquire(ctx context.Context) (mfaPolicyConn, error)
}

type mfaPolicyConn interface {
	policyQuerier
	Release()
}

type pgxMFAPolicyPool struct {
	pool *pgxpool.Pool
}

func (p pgxMFAPolicyPool) Acquire(ctx context.Context) (mfaPolicyConn, error) {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func withSystemPolicyConn[T any](
	ctx context.Context,
	pool mfaPolicyPool,
	fn func(context.Context, policyQuerier) (T, error),
) (T, error) {
	var zero T
	if pool == nil {
		return zero, apperrors.NewInternal("postgres mfa policy root pool is unavailable")
	}
	systemCtx := tenantctx.System(ctx)
	conn, err := pool.Acquire(systemCtx)
	if err != nil {
		return zero, apperrors.WrapInternal(err, "acquire postgres mfa policy connection")
	}
	defer conn.Release()
	return fn(systemCtx, conn)
}

func queryPolicyInheritance(ctx context.Context, q policyQuerier, organizationID string) ([]domain.PolicyInheritanceRule, error) {
	rows, err := q.Query(ctx, queryListPolicyInheritance, organizationID)
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "list policy inheritance")
	}
	defer rows.Close()
	rules := make([]domain.PolicyInheritanceRule, 0)
	for rows.Next() {
		var rule domain.PolicyInheritanceRule
		var mode string
		if err := rows.Scan(&rule.PolicyKey, &mode, &rule.SourceOrganizationID); err != nil {
			return nil, apperrors.WrapInternalf(err, "scan policy inheritance")
		}
		rule.Mode = domain.PolicyMode(mode)
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, apperrors.WrapInternalf(err, "iterate policy inheritance")
	}
	return rules, nil
}

// ListOrganizationTopology returns the authorized root's subtree. With a root
// pool the recursive query is system-scoped and bounded by the root ID plus a
// cycle path; without one it keeps the caller's RLS scope and may be partial.
func (r Repository) ListOrganizationTopology(ctx context.Context, rootOrganizationID string) ([]domain.OrganizationTopologyNode, error) {
	if r.policyPool != nil {
		return withSystemPolicyConn(ctx, r.policyPool, func(ctx context.Context, q policyQuerier) ([]domain.OrganizationTopologyNode, error) {
			return queryOrganizationTopology(ctx, q, rootOrganizationID)
		})
	}
	return queryOrganizationTopology(ctx, r.db, rootOrganizationID)
}

func queryOrganizationTopology(ctx context.Context, q policyQuerier, rootOrganizationID string) ([]domain.OrganizationTopologyNode, error) {
	rows, err := q.Query(ctx, queryListOrganizationTopology, rootOrganizationID)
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
	return nodes, nil
}

// GetMFAPolicyOrganization reads only id/parent_id/mfa_items for an exact
// organization ID. With a root pool it runs system-scoped to make ancestor
// policy visible under FORCE RLS; without one it deliberately inherits the
// caller's tenant scope and may fail closed for cross-tenant ancestors.
func (r Repository) GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*domain.MFAPolicyOrganization, error) {
	if r.policyPool != nil {
		return withSystemPolicyConn(ctx, r.policyPool, func(ctx context.Context, q policyQuerier) (*domain.MFAPolicyOrganization, error) {
			return queryMFAPolicyOrganization(ctx, q, organizationID)
		})
	}
	return queryMFAPolicyOrganization(ctx, r.db, organizationID)
}

func queryMFAPolicyOrganization(ctx context.Context, q policyQuerier, organizationID string) (*domain.MFAPolicyOrganization, error) {
	var snapshot domain.MFAPolicyOrganization
	var rawItems []byte
	err := q.QueryRow(ctx, queryGetMFAPolicyOrganization, organizationID).Scan(
		&snapshot.ID, &snapshot.ParentID, &rawItems,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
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
