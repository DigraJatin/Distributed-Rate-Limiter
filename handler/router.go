package handler

import (
	"net/http"

	"github.com/distributed-rate-limiter/limiter"
	"github.com/distributed-rate-limiter/middleware"
)

// NewRouter sets up all routes with rate limiting middleware.
func NewRouter(rl limiter.RateLimiter) http.Handler {
	h := New(rl)
	mux := http.NewServeMux()

	// Rate limit middleware with composite key (user ID or IP)
	rlMiddleware := middleware.New(rl, middleware.WithKeyFunc(middleware.CompositeKeyFunc))

	// Health check — not rate limited
	mux.HandleFunc("GET /health", h.HealthCheck)

	// Rate-limited endpoints
	mux.Handle("GET /ping", rlMiddleware.Wrap(http.HandlerFunc(h.Ping)))
	mux.Handle("GET /api/resource", rlMiddleware.Wrap(http.HandlerFunc(h.Resource)))
	mux.Handle("GET /api/check", rlMiddleware.Wrap(http.HandlerFunc(h.CheckLimit)))

	// Add logging middleware
	return LoggingMiddleware(mux)
}
