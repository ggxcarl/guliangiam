package mysql

import (
	"context"
	"database/sql"
	"errors"
	"sync"
)

// NamespaceResolver resolves the default ReBAC namespace without assuming
// PostgreSQL RLS or session GUCs. Every lookup carries the organization ID;
// successful lookups are cached, while misses remain retryable because a
// namespace may be provisioned after the first authorized request.
type NamespaceResolver struct {
	repo    Repository
	mu      sync.RWMutex
	cache   map[string]string
	queried map[string]bool
}

func NewNamespaceResolver(db *sql.DB) *NamespaceResolver {
	if db == nil {
		return nil
	}
	return &NamespaceResolver{
		repo:    NewRepository(db),
		cache:   make(map[string]string),
		queried: make(map[string]bool),
	}
}

func (r *NamespaceResolver) Resolve(ctx context.Context, organizationID string) (string, error) {
	if r == nil {
		return "", errors.New("ReBAC namespace resolver unavailable")
	}

	r.mu.RLock()
	if r.queried[organizationID] {
		value := r.cache[organizationID]
		r.mu.RUnlock()
		return value, nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.queried[organizationID] {
		return r.cache[organizationID], nil
	}

	namespace, err := r.repo.GetNamespaceByName(ctx, organizationID, "default")
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if namespace == nil || namespace.ID == "" {
		return "", nil
	}
	r.queried[organizationID] = true
	r.cache[organizationID] = namespace.ID
	return namespace.ID, nil
}
