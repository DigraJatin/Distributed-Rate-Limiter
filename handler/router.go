package handler

import (
	"net/http"

	"github.com/distributed-rate-limiter/limiter"
	"github.com/distributed-rate-limiter/middleware"
)

// NewRouter sets up all routes with rate limiting middleware.
//
// This function is the "wiring" layer — it connects URL paths to handler functions
// and wraps some of them with middleware (rate limiting, logging).
//
// Route table:
//   GET /health       → HealthCheck  (no rate limit — always accessible)
//   GET /ping         → Ping         (rate limited)
//   GET /api/resource → Resource     (rate limited)
//   GET /api/check    → CheckLimit   (rate limited)
func NewRouter(rl limiter.RateLimiter) http.Handler {
	h := New(rl) // Create the handler with the rate limiter injected

	// http.NewServeMux() creates a request multiplexer (router).
	// It matches incoming request URLs to registered patterns.
	mux := http.NewServeMux()

	// Create rate limit middleware with composite key extraction.
	// CompositeKeyFunc uses X-User-ID header if present, otherwise falls back to client IP.
	// This means rate limits are per-user when authenticated, or per-IP for anonymous requests.
	rlMiddleware := middleware.New(rl, middleware.WithKeyFunc(middleware.CompositeKeyFunc))

	// Health check — not rate limited so monitoring tools always get a response.
	// "GET /health" syntax requires Go 1.22+ (method-based routing).
	mux.HandleFunc("GET /health", h.HealthCheck)

	// Rate-limited endpoints:
	// rlMiddleware.Wrap() wraps the handler — it checks the rate limit BEFORE
	// calling the actual handler. If the limit is exceeded, it returns HTTP 429.
	mux.Handle("GET /ping", rlMiddleware.Wrap(http.HandlerFunc(h.Ping)))
	mux.Handle("GET /api/resource", rlMiddleware.Wrap(http.HandlerFunc(h.Resource)))
	mux.Handle("GET /api/check", rlMiddleware.Wrap(http.HandlerFunc(h.CheckLimit)))

	// Wrap the entire mux with logging middleware.
	// Order matters: Logging wraps everything, so it logs ALL requests including rate-limited ones.
	// Request flow: Client → LoggingMiddleware → RateLimitMiddleware → Handler
	return LoggingMiddleware(mux)
}
