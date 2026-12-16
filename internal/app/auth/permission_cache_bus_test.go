package auth

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	infracache "github.com/guliangiam/guliangiam/internal/infra/cache"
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

func TestPermissionCacheInvalidationClearsPeerService(t *testing.T) {
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr()})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serviceA := NewService(nil)
	serviceB := NewService(nil)
	serviceA.PermissionCacheBus = infracache.NewRedisPermissionCacheBus(clientA)
	serviceB.PermissionCacheBus = infracache.NewRedisPermissionCacheBus(clientB)
	serviceB.StartPermissionCacheInvalidationSubscriber(ctx)

	cacheValue := cachedPermission{expiresAt: time.Now().Add(time.Hour), set: &UserPermissionSet{}}
	serviceA.permissionCache.Store("org|alice", cacheValue)
	serviceB.permissionCache.Store("org|alice", cacheValue)

	require.Eventually(t, func() bool {
		counts, err := clientB.PubSubNumSub(ctx, "guliangiam:permissions:invalidate").Result()
		return err == nil && counts["guliangiam:permissions:invalidate"] == 1
	}, 2*time.Second, 10*time.Millisecond, "peer subscription must be ready before invalidation")
	serviceA.InvalidateAllPermissionCaches()

	require.Eventually(t, func() bool {
		_, found := serviceB.permissionCache.Load("org|alice")
		return !found
	}, 2*time.Second, 25*time.Millisecond, "peer auth service must drop its local projection")
}

func TestPermissionCacheInvalidationRecoversAfterRedisRestart(t *testing.T) {
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{
		Addr:        server.Addr(),
		DialTimeout: 200 * time.Millisecond,
		MaxRetries:  -1,
	})
	clientB := redis.NewClient(&redis.Options{
		Addr:        server.Addr(),
		DialTimeout: 200 * time.Millisecond,
		MaxRetries:  -1,
	})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serviceA := NewService(nil)
	serviceB := NewService(nil)
	serviceA.PermissionCacheBus = infracache.NewRedisPermissionCacheBus(clientA)
	serviceB.PermissionCacheBus = infracache.NewRedisPermissionCacheBus(clientB)
	serviceB.StartPermissionCacheInvalidationSubscriber(ctx)
	cacheValue := cachedPermission{expiresAt: time.Now().Add(time.Hour), set: &UserPermissionSet{}}
	serviceA.permissionCache.Store("org|alice", cacheValue)
	serviceB.permissionCache.Store("org|alice", cacheValue)
	require.Eventually(t, func() bool {
		counts, err := clientB.PubSubNumSub(ctx, "guliangiam:permissions:invalidate").Result()
		return err == nil && counts["guliangiam:permissions:invalidate"] == 1
	}, 2*time.Second, 10*time.Millisecond)

	server.Close()
	serviceA.InvalidateAllPermissionCaches()
	_, found := serviceA.permissionCache.Load("org|alice")
	assert.False(t, found, "local invalidation must not wait for Redis")

	require.NoError(t, server.Restart())
	require.Eventually(t, func() bool {
		counts, err := clientB.PubSubNumSub(ctx, "guliangiam:permissions:invalidate").Result()
		return err == nil && counts["guliangiam:permissions:invalidate"] == 1
	}, 10*time.Second, 50*time.Millisecond, "subscriber must reconnect after the five-second backoff")

	serviceA.permissionCache.Store("org|alice", cacheValue)
	serviceB.permissionCache.Store("org|alice", cacheValue)
	serviceA.InvalidateAllPermissionCaches()
	require.Eventually(t, func() bool {
		_, found := serviceB.permissionCache.Load("org|alice")
		return !found
	}, 3*time.Second, 25*time.Millisecond, "post-reconnect invalidation must clear the peer projection")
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
