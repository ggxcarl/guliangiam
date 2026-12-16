package cache

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

const permissionInvalidationChannel = "guliangiam:permissions:invalidate"

// RedisPermissionCacheBus broadcasts process-local permission-cache flushes.
// The message carries no tenant, user, policy or credential data: every
// instance clears its complete projection and rebuilds from authoritative
// storage on the next request.
type RedisPermissionCacheBus struct {
	client *redis.Client
}

func NewRedisPermissionCacheBus(client *redis.Client) *RedisPermissionCacheBus {
	if client == nil {
		return nil
	}
	return &RedisPermissionCacheBus{client: client}
}

func (b *RedisPermissionCacheBus) PublishPermissionCacheInvalidation(ctx context.Context) error {
	if b == nil || b.client == nil {
		return nil
	}
	return b.client.Publish(ctx, permissionInvalidationChannel, "all").Err()
}

func (b *RedisPermissionCacheBus) RunPermissionCacheInvalidationSubscriber(ctx context.Context, invalidate func()) {
	if b == nil || b.client == nil || invalidate == nil {
		return
	}
	go func() {
		for ctx.Err() == nil {
			pubsub := b.client.Subscribe(ctx, permissionInvalidationChannel)
			if err := pubsub.Ping(ctx); err == nil {
				messages := pubsub.Channel()
			consume:
				for {
					select {
					case <-ctx.Done():
						_ = pubsub.Close()
						return
					case _, ok := <-messages:
						if !ok {
							break consume
						}
						invalidate()
					}
				}
			} else if ctx.Err() == nil {
				slog.WarnContext(ctx, "permission invalidation subscription interrupted; TTL fallback remains", "error", err)
			}
			_ = pubsub.Close()
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				// Reconnect after Redis restarts or a dropped subscription. The
				// bounded permission TTL covers messages missed while offline.
			}
		}
	}()
}
