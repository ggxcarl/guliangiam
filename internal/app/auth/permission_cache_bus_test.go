package auth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type recordingPermissionCacheBus struct {
	publishes int
}

func (b *recordingPermissionCacheBus) PublishPermissionCacheInvalidation(context.Context) error {
	b.publishes++
	return nil
}

func (b *recordingPermissionCacheBus) RunPermissionCacheInvalidationSubscriber(context.Context, func()) {
}

func TestInvalidateAllPermissionCachesPublishesAfterLocalClear(t *testing.T) {
	bus := &recordingPermissionCacheBus{}
	svc := NewService(nil)
	svc.PermissionCacheBus = bus
	svc.permissionCache.Store("org|alice", cachedPermission{
		expiresAt: time.Now().Add(time.Hour),
		set:       &UserPermissionSet{Actions: []string{"users:read"}},
	})

	svc.InvalidateAllPermissionCaches()

	assert.Equal(t, 1, bus.publishes)
	_, ok := svc.permissionCache.Load("org|alice")
	assert.False(t, ok)
}
