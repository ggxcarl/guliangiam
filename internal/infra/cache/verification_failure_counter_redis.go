package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const verificationFailureKeyPrefix = "guliangiam:verification-failures:v1:"

// VerificationFailureCounter stores failed-code/IP budgets in Redis. Raw
// recipient and IP values are hashed so email addresses, phone numbers and IPs
// do not appear as Redis key names.
type VerificationFailureCounter struct {
	client       *redis.Client
	timeout      time.Duration
	circuitUntil atomic.Int64
}

const verificationCounterCircuitCooldown = 10 * time.Second

func (c *VerificationFailureCounter) sharedReady() bool {
	return c != nil && c.client != nil && time.Now().UnixNano() >= c.circuitUntil.Load()
}

func (c *VerificationFailureCounter) recordResult(available bool) {
	if available {
		c.circuitUntil.Store(0)
		return
	}
	c.circuitUntil.Store(time.Now().Add(verificationCounterCircuitCooldown).UnixNano())
}

func NewVerificationFailureCounter(client *redis.Client) *VerificationFailureCounter {
	if client == nil {
		return nil
	}
	return &VerificationFailureCounter{client: client, timeout: 750 * time.Millisecond}
}

func (c *VerificationFailureCounter) redisKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return verificationFailureKeyPrefix + hex.EncodeToString(sum[:])
}

func (c *VerificationFailureCounter) context() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), c.timeout)
}

func (c *VerificationFailureCounter) Allow(key string, limit int, _ time.Duration) (bool, bool) {
	if !c.sharedReady() {
		return false, false
	}
	ctx, cancel := c.context()
	defer cancel()
	value, err := c.client.Get(ctx, c.redisKey(key)).Result()
	if err == redis.Nil {
		c.recordResult(true)
		return true, true
	}
	if err != nil {
		c.recordResult(false)
		return false, false
	}
	count, err := strconv.Atoi(value)
	if err != nil {
		// Corrupt shared state must not silently grant unlimited attempts.
		// Falling back to this instance's local budget preserves availability
		// without treating the malformed value as an allow.
		c.recordResult(false)
		return false, false
	}
	c.recordResult(true)
	return count < limit, true
}

var incrVerificationFailureScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return count
`)

func (c *VerificationFailureCounter) Incr(key string, window time.Duration) bool {
	if !c.sharedReady() {
		return false
	}
	ctx, cancel := c.context()
	defer cancel()
	err := incrVerificationFailureScript.Run(ctx, c.client, []string{c.redisKey(key)}, window.Milliseconds()).Err()
	c.recordResult(err == nil)
	return err == nil
}

func (c *VerificationFailureCounter) Delete(key string) bool {
	if !c.sharedReady() {
		return false
	}
	ctx, cancel := c.context()
	defer cancel()
	err := c.client.Del(ctx, c.redisKey(key)).Err()
	c.recordResult(err == nil)
	return err == nil
}
