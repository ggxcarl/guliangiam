package cache

import (
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	appverifications "github.com/guliangiam/guliangiam/internal/app/verifications"
)

func TestVerificationFailureCounterSharedAcrossInstances(t *testing.T) {
	server := miniredis.RunT(t)
	newLimiter := func() *appverifications.RateLimiter {
		client := redis.NewClient(&redis.Options{Addr: server.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		limiter := appverifications.NewRateLimiter()
		t.Cleanup(limiter.Stop)
		limiter.EnableSharedCounter(NewVerificationFailureCounter(client))
		return limiter
	}
	instanceA := newLimiter()
	instanceB := newLimiter()

	for i := 0; i < appverifications.MaxVerifyAttempts; i++ {
		require.True(t, instanceA.CheckAttempt("email", "alice@example.test"))
		instanceA.RecordFailedAttempt("email", "alice@example.test")
	}
	require.False(t, instanceB.CheckAttempt("email", "alice@example.test"),
		"the second backend instance must observe the shared budget")
	require.True(t, instanceB.CheckAttempt("email", "other@example.test"))

	instanceB.ResetAttempts("email", "alice@example.test")
	require.True(t, instanceA.CheckAttempt("email", "alice@example.test"))

	for i := 0; i < appverifications.MaxIPVerifyAttempts; i++ {
		require.True(t, instanceB.CheckIP("192.0.2.10"))
		instanceB.RecordIPAttempt("192.0.2.10")
	}
	require.False(t, instanceA.CheckIP("192.0.2.10"))
}

func TestVerificationFailureBudgetIsTenantScoped(t *testing.T) {
	limiter := appverifications.NewRateLimiter()
	defer limiter.Stop()
	for i := 0; i < appverifications.MaxVerifyAttempts; i++ {
		require.True(t, limiter.CheckAttemptScoped("org-a", "email", "shared@example.test"))
		limiter.RecordFailedAttemptScoped("org-a", "email", "shared@example.test")
	}
	require.False(t, limiter.CheckAttemptScoped("org-a", "email", "shared@example.test"))
	require.True(t, limiter.CheckAttemptScoped("org-b", "email", "shared@example.test"),
		"failures in one tenant must not exhaust another tenant's budget")
}

func TestVerificationFailureCounterFallsBackWhenRedisUnavailable(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()
	counter := NewVerificationFailureCounter(client)
	limiter := appverifications.NewRateLimiter()
	defer limiter.Stop()
	limiter.EnableSharedCounter(counter)

	server.Close()
	for i := 0; i < appverifications.MaxVerifyAttempts; i++ {
		require.True(t, limiter.CheckAttempt("email", "fallback@example.test"))
		limiter.RecordFailedAttempt("email", "fallback@example.test")
	}
	require.False(t, limiter.CheckAttempt("email", "fallback@example.test"),
		"local accounting remains effective while shared storage is unavailable")
}

func TestVerificationFailureCounterRealRedisSharedBudget(t *testing.T) {
	addr := os.Getenv("VERIFICATION_REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("VERIFICATION_REDIS_TEST_ADDR is required for real Redis evidence")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	ctx := t.Context()
	require.NoError(t, client.Ping(ctx).Err())
	marker := "real-redis-" + uuid.NewString()
	counterA := NewVerificationFailureCounter(client)
	counterB := NewVerificationFailureCounter(client)
	t.Cleanup(func() { counterA.Delete(marker) })

	for i := 0; i < appverifications.MaxVerifyAttempts; i++ {
		require.True(t, counterA.Incr(marker, time.Minute))
	}
	allowed, available := counterB.Allow(marker, appverifications.MaxVerifyAttempts, time.Minute)
	require.True(t, available)
	require.False(t, allowed)
	require.True(t, counterB.Delete(marker))
	allowed, available = counterA.Allow(marker, appverifications.MaxVerifyAttempts, time.Minute)
	require.True(t, available)
	require.True(t, allowed)
}

func TestVerificationFailureCounterKeyDoesNotContainRecipient(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()
	counter := NewVerificationFailureCounter(client)
	require.True(t, counter.Incr("attempt:email:private@example.test", time.Minute))
	keys := server.Keys()
	require.Len(t, keys, 1)
	require.NotContains(t, keys[0], "private@example.test")
}
