// Package handler contains the HTTP request handlers (controllers) for the API.
// Handlers are the functions that run when someone hits an endpoint like GET /ping.
// In Go's HTTP model: Request comes in → Router picks a handler → Handler writes a Response.
package handler

import (
	"encoding/json" // encoding/json: marshals Go structs/maps into JSON strings (and vice versa)
	"net/http"      // net/http: provides Request, ResponseWriter, status codes, etc.

	"github.com/distributed-rate-limiter/limiter"
)

// Handler provides REST API handlers.
// It holds a reference to the rate limiter so endpoints can check/query limits.
// This pattern is called "dependency injection" — the limiter is passed in, not created here.
type Handler struct {
	limiter limiter.RateLimiter // The rate limiter interface (could be token bucket or sliding window)
}

// New creates a new Handler.
// This is a "constructor function" — Go doesn't have constructors like Java/Python,
// so by convention we use a function named New() that returns an initialized struct.
func New(rl limiter.RateLimiter) *Handler {
	return &Handler{limiter: rl}
}

// HealthCheck responds with service status.
// Used by load balancers and monitoring tools to verify the server is alive.
// Convention: returns HTTP 200 with a status field. Not rate-limited.
// Signature pattern: func(w http.ResponseWriter, r *http.Request) is the standard
// Go HTTP handler signature. "w" is where you write the response, "r" is the incoming request.
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "healthy",
		"algorithm": h.limiter.Name(),
	})
}

// Ping is a simple endpoint protected by rate limiting.
// Try hitting this rapidly — after exceeding the limit you'll get HTTP 429 (Too Many Requests).
func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"message": "pong",
	})
}

// CheckLimit explicitly checks the rate limit for a key without consuming a token.
// Usage: GET /api/check?key=user123
// Useful for clients that want to inspect their remaining quota.
func (h *Handler) CheckLimit(w http.ResponseWriter, r *http.Request) {
	// r.URL.Query().Get("key") extracts the "key" query parameter from the URL.
	key := r.URL.Query().Get("key")
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "missing 'key' query parameter",
		})
		return // Early return — a common Go pattern instead of if/else nesting.
	}

	// Call the rate limiter to check if this key is allowed.
	// r.Context() passes the request's context (carries deadlines and cancellation).
	result, err := h.limiter.Allow(r.Context(), key)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "rate limiter error",
		})
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// Resource simulates a protected resource endpoint.
// In a real app, this might return user data, process a payment, etc.
func (h *Handler) Resource(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"data":    "This is a protected resource",
		"message": "You have successfully accessed the rate-limited resource",
	})
}

// writeJSON is a helper that sends a JSON response with the given HTTP status code.
// It sets the Content-Type header so clients know the response is JSON.
// "interface{}" (or "any" in newer Go) means the data parameter can be any type.
func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status) // Set the HTTP status code (200, 400, 500, etc.)
	// json.NewEncoder(w).Encode(data) serializes "data" to JSON and writes it to "w".
	json.NewEncoder(w).Encode(data)
}
