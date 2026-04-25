// Package middleware provides HTTP middleware for rate limiting.
//
// Middleware sits between the router and handlers, intercepting requests to add
// cross-cutting concerns like rate limiting, authentication, logging, etc.
//
// Request flow: Client → Router → Middleware (rate limit check) → Handler
//                                      ↓ (if over limit)
//                              HTTP 429 Too Many Requests
package middleware

import (
	"log"
	"net"     // net: networking utilities — used here for IP address parsing
	"net/http"
	"strconv" // strconv: string conversions (int→string for HTTP headers)
	"strings" // strings: string manipulation (splitting, trimming)

	"github.com/distributed-rate-limiter/limiter"
)

// RateLimitMiddleware wraps an HTTP handler with rate limiting.
// It checks if the request is allowed before passing it to the actual handler.
type RateLimitMiddleware struct {
	limiter   limiter.RateLimiter        // The rate limiting algorithm to use
	keyFunc   func(r *http.Request) string // Extracts a unique key (IP/user) from the request
	onDenied  http.HandlerFunc            // Optional custom handler for rate-limited requests
}

// New creates a new rate limiting middleware.
// It uses the "functional options" pattern — extra config is passed as Option functions.
// This pattern is idiomatic Go for optional configuration without bloated constructors.
//
// Usage:
//
//	m := middleware.New(rateLimiter)                                  // defaults (IP-based key)
//	m := middleware.New(rateLimiter, middleware.WithKeyFunc(myFunc))   // custom key function
func New(rl limiter.RateLimiter, opts ...Option) *RateLimitMiddleware {
	// "...Option" means this function accepts zero or more Option arguments (variadic).
	m := &RateLimitMiddleware{
		limiter: rl,
		keyFunc: IPKeyFunc, // Default: rate limit by client IP address
	}
	// Apply each option — each one modifies a field on the middleware.
	for _, opt := range opts {
		opt(m)
	}
	return m
}

// Option configures the middleware.
// It's a function type that modifies a RateLimitMiddleware.
// This is the "functional options" pattern popularized by Dave Cheney.
type Option func(*RateLimitMiddleware)

// WithKeyFunc overrides the default key extraction function.
// Use this to change how clients are identified (by IP, user ID, API key, etc.).
func WithKeyFunc(fn func(r *http.Request) string) Option {
	return func(m *RateLimitMiddleware) {
		m.keyFunc = fn
	}
}

// WithDeniedHandler sets a custom handler for rate-limited requests.
// If not set, the default response is HTTP 429 with a JSON error body.
func WithDeniedHandler(h http.HandlerFunc) Option {
	return func(m *RateLimitMiddleware) {
		m.onDenied = h
	}
}

// Wrap applies rate limiting to the given handler.
// It returns a new handler that checks the rate limit before calling the original.
// This is the core method — it's where the rate limit decision happens.
func (m *RateLimitMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Step 1: Extract the rate limit key from the request (e.g., "ip:192.168.1.1")
		key := m.keyFunc(r)

		// Step 2: Ask the rate limiter if this key is allowed to make a request
		result, err := m.limiter.Allow(r.Context(), key)
		if err != nil {
			// "Fail open" strategy: if Redis is down, ALLOW the request rather than
			// blocking all traffic. This is a conscious trade-off — availability over
			// strict rate limiting. The alternative ("fail closed") would reject all
			// requests when Redis is unavailable.
			log.Printf("rate limiter error: %v", err)
			next.ServeHTTP(w, r)
			return
		}

		// Step 3: Set standard rate limit response headers.
		// These headers let clients know their quota status without extra API calls.
		// They follow the IETF RateLimit header fields draft standard.
		w.Header().Set("X-RateLimit-Limit", strconv.FormatInt(result.Limit, 10))         // Max allowed
		w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(result.Remaining, 10)) // Remaining quota
		w.Header().Set("X-RateLimit-Algorithm", m.limiter.Name())                         // Which algorithm

		// Step 4: If the request is denied (over limit), return HTTP 429
		if !result.Allowed {
			// Retry-After header tells clients how many seconds to wait (HTTP standard).
			// We convert from milliseconds to seconds and round up (+1).
			w.Header().Set("Retry-After", strconv.FormatInt(result.RetryAfter/1000+1, 10))
			if m.onDenied != nil {
				m.onDenied(w, r) // Use custom denied handler if configured
				return
			}
			// Default: return 429 with JSON error body
			http.Error(w, `{"error":"rate limit exceeded","retry_after_ms":`+strconv.FormatInt(result.RetryAfter, 10)+`}`, http.StatusTooManyRequests)
			return
		}

		// Step 5: Request is allowed — pass it to the actual handler
		next.ServeHTTP(w, r)
	})
}

// ── Key Extraction Functions ──
// These functions determine HOW clients are identified for rate limiting.
// Different strategies suit different use cases.

// IPKeyFunc extracts the client IP from the request.
// It checks proxy headers first (for clients behind load balancers), then falls
// back to the direct connection address.
//
// IP extraction order:
//  1. X-Forwarded-For header (set by proxies/load balancers) — first IP in the chain
//  2. X-Real-IP header (set by Nginx and similar reverse proxies)
//  3. RemoteAddr (direct TCP connection address — last resort)
//
// SECURITY NOTE: X-Forwarded-For can be spoofed by clients. In production, only
// trust these headers if your server is behind a known proxy that sets them correctly.
func IPKeyFunc(r *http.Request) string {
	// Check X-Forwarded-For first (first IP in the chain)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// X-Forwarded-For can be "client, proxy1, proxy2" — we want the client (first).
		parts := strings.SplitN(xff, ",", 2)
		ip := strings.TrimSpace(parts[0])
		// Validate it's a real IP address (prevents injection attacks)
		if parsedIP := net.ParseIP(ip); parsedIP != nil {
			return "ip:" + ip
		}
	}

	// Check X-Real-IP (simpler — just one IP, set by Nginx)
	if xri := r.Header.Get("X-Real-Ip"); xri != "" {
		if parsedIP := net.ParseIP(xri); parsedIP != nil {
			return "ip:" + xri
		}
	}

	// Fall back to RemoteAddr (e.g., "192.168.1.1:54321")
	// net.SplitHostPort separates the IP from the port number.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "ip:" + r.RemoteAddr // Edge case: no port in the address
	}
	return "ip:" + host
}

// UserKeyFunc extracts user identifier from the X-User-ID header.
// Use this when your API has authentication and you want per-user rate limits.
// Falls back to IP-based limiting for unauthenticated requests.
func UserKeyFunc(r *http.Request) string {
	if userID := r.Header.Get("X-User-ID"); userID != "" {
		return "user:" + userID
	}
	return IPKeyFunc(r) // Fallback: treat as anonymous, limit by IP
}

// CompositeKeyFunc uses user ID if present, otherwise IP.
// This is the recommended key function for most APIs — it gives authenticated users
// their own quota while still protecting against anonymous abuse.
func CompositeKeyFunc(r *http.Request) string {
	if userID := r.Header.Get("X-User-ID"); userID != "" {
		return "user:" + userID
	}
	return IPKeyFunc(r)
}
