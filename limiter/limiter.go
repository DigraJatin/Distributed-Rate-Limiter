package limiter

import (
	"context"
	"time"
)

// Result represents the outcome of a rate limit check.
type Result struct {
	Allowed    bool  `json:"allowed"`
	Remaining  int64 `json:"remaining"`
	Limit      int64 `json:"limit"`
	RetryAfter int64 `json:"retry_after_ms,omitempty"`
}

// RateLimiter defines the interface all algorithms must implement.
type RateLimiter interface {
	// Allow checks whether a request identified by key is permitted.
	Allow(ctx context.Context, key string) (*Result, error)
	// Name returns the algorithm name.
	Name() string
}

// KeyFunc extracts a rate-limit key from the request context.
type KeyFunc func(ctx context.Context) string

// Clock abstraction for testing.
type Clock interface {
	Now() time.Time
}

// RealClock uses the system clock.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }
