package organizations

import "context"

// PolicyInheritanceRepository reads the declared inheritance rules for one
// organization. Rules are tenant-scoped by the caller's transaction/session
// unless the implementation deliberately provides the system-scoped policy
// snapshot extension below.
type PolicyInheritanceRepository interface {
	ListPolicyInheritance(ctx context.Context, organizationID string) ([]PolicyInheritanceRule, error)
}

// MFAPolicyOrganization is the minimum organization snapshot needed to resolve
// mfaItems through a parent chain. It deliberately excludes credentials and
// unrelated security settings.
type MFAPolicyOrganization struct {
	ID       string
	ParentID string
	MfaItems []MfaItem
}

// MFAPolicyChainRepository resolves ancestor snapshots and inheritance rules
// for an already-authorized target organization. Implementations must restrict
// reads to the explicit organization IDs in the chain; PostgreSQL uses a
// system-scoped root connection so a member request can see ancestor policies
// without receiving any other ancestor organization data.
type MFAPolicyChainRepository interface {
	GetMFAPolicyOrganization(ctx context.Context, organizationID string) (*MFAPolicyOrganization, error)
	ListPolicyInheritance(ctx context.Context, organizationID string) ([]PolicyInheritanceRule, error)
}

// OrganizationTopologyLister enumerates id/parent_id for parent-move pickers.
// Implementations must only expose organizations in the authorized scope, or
// explicitly use a system-scoped connection after a platform authorization
// decision; this is not a general cross-tenant search port.
type OrganizationTopologyLister interface {
	ListOrganizationTopology(ctx context.Context, rootOrganizationID string) ([]OrganizationTopologyNode, error)
}

type OrganizationTopologyNode struct {
	ID          string
	ParentID    string
	Slug        string
	DisplayName string
}
