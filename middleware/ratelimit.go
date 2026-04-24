package middleware

import (
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/distributed-rate-limiter/limiter"
)

// RateLimitMiddleware wraps an HTTP handler with rate limiting.
type RateLimitMiddleware struct {
	limiter   limiter.RateLimiter
	keyFunc   func(r *http.Request) string
	onDenied  http.HandlerFunc
}

// New creates a new rate limiting middleware.
func New(rl limiter.RateLimiter, opts ...Option) *RateLimitMiddleware {
	m := &RateLimitMiddleware{
		limiter: rl,
		keyFunc: IPKeyFunc,
	}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

// Option configures the middleware.
type Option func(*RateLimitMiddleware)

// WithKeyFunc overrides the default key extraction function.
func WithKeyFunc(fn func(r *http.Request) string) Option {
	return func(m *RateLimitMiddleware) {
		m.keyFunc = fn
	}
}

// WithDeniedHandler sets a custom handler for rate-limited requests.
func WithDeniedHandler(h http.HandlerFunc) Option {
	return func(m *RateLimitMiddleware) {
		m.onDenied = h
	}
}

// Wrap applies rate limiting to the given handler.
func (m *RateLimitMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := m.keyFunc(r)

		result, err := m.limiter.Allow(r.Context(), key)
		if err != nil {
			log.Printf("rate limiter error: %v", err)
			// Fail open: allow request if limiter is unavailable
			next.ServeHTTP(w, r)
			return
		}

		// Set rate limit headers (standard draft)
		w.Header().Set("X-RateLimit-Limit", strconv.FormatInt(result.Limit, 10))
		w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(result.Remaining, 10))
		w.Header().Set("X-RateLimit-Algorithm", m.limiter.Name())

		if !result.Allowed {
			w.Header().Set("Retry-After", strconv.FormatInt(result.RetryAfter/1000+1, 10))
			if m.onDenied != nil {
				m.onDenied(w, r)
				return
			}
			http.Error(w, `{"error":"rate limit exceeded","retry_after_ms":`+strconv.FormatInt(result.RetryAfter, 10)+`}`, http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// IPKeyFunc extracts the client IP from the request.
func IPKeyFunc(r *http.Request) string {
	// Check X-Forwarded-For first (first IP in the chain)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.SplitN(xff, ",", 2)
		ip := strings.TrimSpace(parts[0])
		if parsedIP := net.ParseIP(ip); parsedIP != nil {
			return "ip:" + ip
		}
	}

	// Check X-Real-IP
	if xri := r.Header.Get("X-Real-Ip"); xri != "" {
		if parsedIP := net.ParseIP(xri); parsedIP != nil {
			return "ip:" + xri
		}
	}

	// Fall back to RemoteAddr
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "ip:" + r.RemoteAddr
	}
	return "ip:" + host
}

// UserKeyFunc extracts user identifier from the X-User-ID header.
func UserKeyFunc(r *http.Request) string {
	if userID := r.Header.Get("X-User-ID"); userID != "" {
		return "user:" + userID
	}
	return IPKeyFunc(r)
}

// CompositeKeyFunc uses user ID if present, otherwise IP.
func CompositeKeyFunc(r *http.Request) string {
	if userID := r.Header.Get("X-User-ID"); userID != "" {
		return "user:" + userID
	}
	return IPKeyFunc(r)
}
