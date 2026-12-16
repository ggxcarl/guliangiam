package cache

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestRedisPermissionCacheBusFansOutToAnotherInstance(t *testing.T) {
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr()})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	busA := NewRedisPermissionCacheBus(clientA)
	busB := NewRedisPermissionCacheBus(clientB)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var invalidations atomic.Int32
	busB.RunPermissionCacheInvalidationSubscriber(ctx, func() { invalidations.Add(1) })
	// Publish retries briefly until the subscriber's SUBSCRIBE command has
	// reached miniredis; a publish with zero subscribers is intentionally not
	// queued by Redis.
	require.Eventually(t, func() bool {
		return busA.PublishPermissionCacheInvalidation(ctx) == nil
	}, 2*time.Second, 25*time.Millisecond)
	require.Eventually(t, func() bool {
		if invalidations.Load() > 0 {
			return true
		}
		_ = busA.PublishPermissionCacheInvalidation(ctx)
		return false
	}, 2*time.Second, 25*time.Millisecond)
	cancel()
}
