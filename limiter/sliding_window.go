package limiter

import (
	"context"
	_ "embed"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed scripts/sliding_window.lua
var slidingWindowScript string

// SlidingWindow implements the sliding window log rate limiting algorithm using Redis.
// It tracks each request timestamp in a sorted set and counts requests within the window.
type SlidingWindow struct {
	rdb    *redis.Client
	limit  int64
	window time.Duration
	script *redis.Script
}

// NewSlidingWindow creates a new sliding window limiter.
func NewSlidingWindow(rdb *redis.Client, limit int, window time.Duration) *SlidingWindow {
	return &SlidingWindow{
		rdb:    rdb,
		limit:  int64(limit),
		window: window,
		script: redis.NewScript(slidingWindowScript),
	}
}

func (sw *SlidingWindow) Name() string {
	return "sliding_window"
}

// Allow checks whether a request for the given key is permitted.
func (sw *SlidingWindow) Allow(ctx context.Context, key string) (*Result, error) {
	now := time.Now().UnixMilli()
	windowMs := sw.window.Milliseconds()

	vals, err := sw.script.Run(ctx, sw.rdb,
		[]string{"rate_limit:sw:" + key},
		sw.limit,
		windowMs,
		now,
	).Int64Slice()
	if err != nil {
		return nil, err
	}

	allowed := vals[0] == 1
	count := vals[1]
	remaining := sw.limit - count
	if remaining < 0 {
		remaining = 0
	}

	result := &Result{
		Allowed:   allowed,
		Remaining: remaining,
		Limit:     sw.limit,
	}

	if !allowed {
		// Oldest entry in window determines when space opens up
		oldestMs := vals[2]
		if oldestMs > 0 {
			result.RetryAfter = (oldestMs + windowMs) - now
			if result.RetryAfter < 0 {
				result.RetryAfter = 0
			}
		}
	}

	return result, nil
}
