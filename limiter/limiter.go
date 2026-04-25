// Package limiter defines the rate limiting interface and algorithm implementations.
//
// This package uses the "Strategy Pattern" — different algorithms (Token Bucket,
// Sliding Window) implement the same RateLimiter interface, so the rest of the app
// doesn't need to know which algorithm is being used.
//
// All rate limit state is stored in Redis (not in-memory), which makes this a
// DISTRIBUTED rate limiter — multiple server instances share the same counters.
package limiter

import (
	"context" // context: carries request-scoped values, deadlines, and cancellation signals
	"time"    // time: provides Time and Duration types
)

// Result represents the outcome of a rate limit check.
// The struct tags (`json:"..."`) control how these fields appear when serialized to JSON.
// For example, `json:"allowed"` means the field will be {"allowed": true} in JSON.
// `omitempty` means the field is excluded from JSON when its value is zero/empty.
type Result struct {
	Allowed    bool  `json:"allowed"`                // Whether the request is permitted
	Remaining  int64 `json:"remaining"`              // How many requests are left before hitting the limit
	Limit      int64 `json:"limit"`                  // The maximum number of requests allowed
	RetryAfter int64 `json:"retry_after_ms,omitempty"` // Milliseconds until the client should retry (only set when denied)
}

// RateLimiter defines the interface all rate limiting algorithms must implement.
//
// In Go, an interface is a set of method signatures. Any type that has these methods
// automatically satisfies the interface — no "implements" keyword needed.
// This is called "implicit interface satisfaction" and is one of Go's key design features.
type RateLimiter interface {
	// Allow checks whether a request identified by key is permitted.
	// "key" is typically the user ID or IP address — requests are counted per-key.
	// Returns a Result with the decision and metadata, or an error if Redis is unavailable.
	Allow(ctx context.Context, key string) (*Result, error)
	// Name returns the algorithm name (e.g., "token_bucket" or "sliding_window").
	Name() string
}

// KeyFunc extracts a rate-limit key from the request context.
// This type alias defines a function signature that can be passed around as a value.
// In Go, functions are first-class citizens — you can store them in variables and pass them as arguments.
type KeyFunc func(ctx context.Context) string

// Clock abstraction for testing.
// By defining time access through an interface, tests can inject a fake clock
// to simulate time passing without actually waiting. This is called "dependency inversion".
type Clock interface {
	Now() time.Time
}

// RealClock uses the system clock. This is the implementation used in production.
type RealClock struct{}

// Now returns the current system time.
func (RealClock) Now() time.Time { return time.Now() }
