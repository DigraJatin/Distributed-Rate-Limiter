package limiter

import (
	"context"
	_ "embed"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed scripts/token_bucket.lua
var tokenBucketScript string

// TokenBucket implements the token bucket rate limiting algorithm using Redis.
// Tokens are added at a fixed refill rate up to a maximum capacity.
// Each request consumes one token; requests are denied when the bucket is empty.
type TokenBucket struct {
	rdb      *redis.Client
	capacity int64
	rate     int64 // tokens per second
	script   *redis.Script
}

// NewTokenBucket creates a new token bucket limiter.
func NewTokenBucket(rdb *redis.Client, capacity, ratePerSecond int) *TokenBucket {
	return &TokenBucket{
		rdb:      rdb,
		capacity: int64(capacity),
		rate:     int64(ratePerSecond),
		script:   redis.NewScript(tokenBucketScript),
	}
}

func (tb *TokenBucket) Name() string {
	return "token_bucket"
}

// Allow checks whether a request for the given key is permitted.
func (tb *TokenBucket) Allow(ctx context.Context, key string) (*Result, error) {
	now := time.Now().UnixMilli()

	vals, err := tb.script.Run(ctx, tb.rdb,
		[]string{"rate_limit:tb:" + key},
		tb.capacity,
		tb.rate,
		now,
	).Int64Slice()
	if err != nil {
		return nil, err
	}

	allowed := vals[0] == 1
	remaining := vals[1]

	result := &Result{
		Allowed:   allowed,
		Remaining: remaining,
		Limit:     tb.capacity,
	}

	if !allowed {
		// Calculate time until next token is available
		msPerToken := int64(1000) / tb.rate
		result.RetryAfter = msPerToken
	}

	return result, nil
}
