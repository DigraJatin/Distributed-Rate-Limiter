package limiter

import (
	"context"
	_ "embed" // Required to use //go:embed directive
	"time"

	"github.com/redis/go-redis/v9"
)

// Embed the Lua script at compile time. This script runs atomically inside Redis.
//
//go:embed scripts/token_bucket.lua
var tokenBucketScript string

// TokenBucket implements the token bucket rate limiting algorithm using Redis.
//
// How it works:
//   - Each user/IP has a "bucket" that holds tokens (stored in Redis as a hash).
//   - The bucket starts full (capacity tokens). Each request consumes 1 token.
//   - Tokens are refilled at a steady rate (e.g., 1 token/second) up to the max capacity.
//   - If the bucket is empty (0 tokens), the request is denied.
//
// Example with capacity=5, refill=1/sec:
//   t=0s: bucket=5 → request → bucket=4 → ALLOWED
//   t=0s: bucket=4 → request → bucket=3 → ALLOWED
//   ... (3 more requests) ...
//   t=0s: bucket=0 → request → DENIED (wait ~1s for a refill)
//   t=1s: bucket=1 (refilled) → request → bucket=0 → ALLOWED
//
// Token Bucket is good for allowing bursts — a user can use all tokens at once.
// Sliding Window is stricter — it spreads requests evenly over time.
type TokenBucket struct {
	rdb      *redis.Client  // Redis client connection
	capacity int64          // Maximum tokens the bucket can hold
	rate     int64          // Tokens added per second (refill rate)
	script   *redis.Script  // Precompiled Lua script for atomic check-and-update
}

// NewTokenBucket creates a new token bucket limiter.
// Parameters:
//   - rdb: Redis client for storing bucket state
//   - capacity: maximum tokens (= max burst size)
//   - ratePerSecond: how many tokens are added each second
func NewTokenBucket(rdb *redis.Client, capacity, ratePerSecond int) *TokenBucket {
	return &TokenBucket{
		rdb:      rdb,
		capacity: int64(capacity),
		rate:     int64(ratePerSecond),
		script:   redis.NewScript(tokenBucketScript),
	}
}

// Name returns the algorithm name. Satisfies the RateLimiter interface.
func (tb *TokenBucket) Name() string {
	return "token_bucket"
}

// Allow checks whether a request for the given key is permitted.
// Runs an atomic Lua script in Redis that:
//  1. Reads the current token count and last refill time
//  2. Calculates how many tokens to add based on elapsed time
//  3. Tries to consume one token
//  4. Saves the updated state back to Redis
func (tb *TokenBucket) Allow(ctx context.Context, key string) (*Result, error) {
	now := time.Now().UnixMilli() // Current time in milliseconds

	// Execute the Lua script atomically in Redis.
	// "Atomic" means no other request can read/write this key while the script runs.
	// This prevents race conditions like two requests both seeing 1 token and both succeeding.
	vals, err := tb.script.Run(ctx, tb.rdb,
		[]string{"rate_limit:tb:" + key}, // KEYS[1]: Redis key for this user/IP
		tb.capacity,                       // ARGV[1]: bucket capacity
		tb.rate,                           // ARGV[2]: refill rate (tokens/sec)
		now,                               // ARGV[3]: current timestamp in ms
	).Int64Slice()
	if err != nil {
		return nil, err
	}

	allowed := vals[0] == 1  // 1 = allowed, 0 = denied
	remaining := vals[1]     // Tokens remaining after this request

	result := &Result{
		Allowed:   allowed,
		Remaining: remaining,
		Limit:     tb.capacity,
	}

	if !allowed {
		// Calculate time until next token is available.
		// If rate is 2 tokens/sec, one token appears every 500ms.
		msPerToken := int64(1000) / tb.rate
		result.RetryAfter = msPerToken
	}

	return result, nil
}
