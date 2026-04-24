package handler

import (
	"encoding/json"
	"net/http"

	"github.com/distributed-rate-limiter/limiter"
)

// Handler provides REST API handlers.
type Handler struct {
	limiter limiter.RateLimiter
}

// New creates a new Handler.
func New(rl limiter.RateLimiter) *Handler {
	return &Handler{limiter: rl}
}

// HealthCheck responds with service status.
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "healthy",
		"algorithm": h.limiter.Name(),
	})
}

// Ping is a simple endpoint protected by rate limiting.
func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"message": "pong",
	})
}

// CheckLimit explicitly checks the rate limit for a key without consuming a token.
func (h *Handler) CheckLimit(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "missing 'key' query parameter",
		})
		return
	}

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
func (h *Handler) Resource(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"data":    "This is a protected resource",
		"message": "You have successfully accessed the rate-limited resource",
	})
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
