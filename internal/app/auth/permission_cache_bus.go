package auth

import (
	"context"
	"log/slog"
	"time"
)

// PermissionCacheInvalidationBus propagates permission-set invalidation to
// other backend instances. Implementations must treat delivery as best effort:
// the local cache is always cleared synchronously and the bounded TTL remains
// the fallback when Redis or the network is unavailable.
type PermissionCacheInvalidationBus interface {
	PublishPermissionCacheInvalidation(ctx context.Context) error
	RunPermissionCacheInvalidationSubscriber(ctx context.Context, invalidate func())
}

// StartPermissionCacheInvalidationSubscriber attaches the process-local cache
// to the configured bus. Nil bus keeps the single-instance behavior.
func (s *Service) StartPermissionCacheInvalidationSubscriber(ctx context.Context) {
	if s == nil || s.PermissionCacheBus == nil {
		return
	}
	s.PermissionCacheBus.RunPermissionCacheInvalidationSubscriber(ctx, s.clearLocalPermissionCache)
}

func (s *Service) clearLocalPermissionCache() {
	if s == nil || s.permissionCache == nil {
		return
	}
	s.permissionCache.Range(func(key, _ any) bool {
		s.permissionCache.Delete(key)
		return true
	})
}

// InvalidateAllPermissionCaches clears this instance immediately and asks peer
// instances to do the same. Publishing is deliberately not part of a business
// transaction: a bus outage must not roll back an already authorized role or
// admin mutation, and the five-minute TTL still bounds stale projections.
func (s *Service) invalidateAllPermissionCaches() {
	s.clearLocalPermissionCache()
	if s == nil || s.PermissionCacheBus == nil {
		return
	}
	publishCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.PermissionCacheBus.PublishPermissionCacheInvalidation(publishCtx); err != nil {
		slog.Warn("permission cache invalidation broadcast failed; local cache cleared and TTL fallback remains",
			"error", err)
	}
}
