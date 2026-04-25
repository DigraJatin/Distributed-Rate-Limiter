package limiter

import (
	"context"
	_ "embed" // embed: lets us embed file contents into Go variables at compile time
	"time"

	"github.com/redis/go-redis/v9" // Redis client library for Go
)

// go:embed is a compiler directive that reads the file at build time and stores
// its contents in the variable below. This avoids reading the file at runtime.
// The underscore import (_ "embed") is required to activate the embed package.
//
//go:embed scripts/sliding_window.lua
var slidingWindowScript string

// SlidingWindow implements the sliding window log rate limiting algorithm using Redis.
//
// How it works:
//   - Maintains a sorted set in Redis where each entry is a request timestamp.
//   - On each request, it removes timestamps older than the window (e.g., 60 seconds ago).
//   - Then counts remaining entries. If count < limit, the request is allowed.
//
// Example with limit=3, window=60s:
//   t=0s:  request → count=1 → ALLOWED (remaining: 2)
//   t=10s: request → count=2 → ALLOWED (remaining: 1)
//   t=20s: request → count=3 → ALLOWED (remaining: 0)
//   t=30s: request → count=3 → DENIED  (retry after ~30s when t=0 entry expires)
//   t=61s: request → t=0 entry expired, count=3 → ALLOWED
type SlidingWindow struct {
	rdb    *redis.Client  // Redis client connection
	limit  int64          // Maximum requests allowed per window
	window time.Duration  // Window size (e.g., 60 seconds)
	script *redis.Script  // Precompiled Lua script for atomic operations
}

// NewSlidingWindow creates a new sliding window limiter.
// Parameters:
//   - rdb: Redis client for storing request timestamps
//   - limit: max requests allowed per window
//   - window: duration of the sliding window
func NewSlidingWindow(rdb *redis.Client, limit int, window time.Duration) *SlidingWindow {
	return &SlidingWindow{
		rdb:    rdb,
		limit:  int64(limit),
		window: window,
		// redis.NewScript precompiles the Lua script. Redis caches the script by SHA hash,
		// so subsequent calls only send the hash, not the full script. This is efficient.
		script: redis.NewScript(slidingWindowScript),
	}
}

// Name returns the algorithm name. This satisfies the RateLimiter interface.
func (sw *SlidingWindow) Name() string {
	return "sliding_window"
}

// Allow checks whether a request for the given key is permitted.
// The entire check-and-update is done atomically via a Lua script in Redis,
// preventing race conditions when multiple servers check simultaneously.
func (sw *SlidingWindow) Allow(ctx context.Context, key string) (*Result, error) {
	now := time.Now().UnixMilli()         // Current time in milliseconds since epoch
	windowMs := sw.window.Milliseconds()  // Window duration in milliseconds

	// Execute the Lua script in Redis. The script:
	// 1. Removes expired entries outside the window
	// 2. Counts current entries
	// 3. Adds the new request if under the limit
	// 4. Returns [allowed, count, oldest_timestamp]
	vals, err := sw.script.Run(ctx, sw.rdb,
		[]string{"rate_limit:sw:" + key}, // KEYS[1]: Redis key (prefixed to avoid collisions)
		sw.limit,                          // ARGV[1]: max allowed requests
		windowMs,                          // ARGV[2]: window size in ms
		now,                               // ARGV[3]: current timestamp in ms
	).Int64Slice() // Parse the Lua return value as a slice of int64
	if err != nil {
		return nil, err
	}

	// Unpack the results from the Lua script
	allowed := vals[0] == 1  // 1 = allowed, 0 = denied
	count := vals[1]         // Current number of requests in the window
	remaining := sw.limit - count
	if remaining < 0 {
		remaining = 0
	}

	result := &Result{
		Allowed:   allowed,
		Remaining: remaining,
		Limit:     sw.limit,
	}

	// If denied, calculate how long the client should wait before retrying.
	// The oldest entry in the window determines when space opens up.
	if !allowed {
		oldestMs := vals[2] // Timestamp of the oldest request in the window
		if oldestMs > 0 {
			// When the oldest entry expires (oldest + window), a slot opens up.
			result.RetryAfter = (oldestMs + windowMs) - now
			if result.RetryAfter < 0 {
				result.RetryAfter = 0
			}
		}
	}

	return result, nil
}
