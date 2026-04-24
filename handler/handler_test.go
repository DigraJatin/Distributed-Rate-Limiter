package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/distributed-rate-limiter/handler"
	"github.com/distributed-rate-limiter/limiter"
)

// mockLimiter is a simple mock for testing handlers.
type mockLimiter struct {
	allowResult *limiter.Result
	err         error
}

func (m *mockLimiter) Allow(_ context.Context, _ string) (*limiter.Result, error) {
	return m.allowResult, m.err
}

func (m *mockLimiter) Name() string { return "mock" }

func TestHealthCheck(t *testing.T) {
	mock := &mockLimiter{allowResult: &limiter.Result{Allowed: true, Remaining: 10, Limit: 10}}
	h := handler.New(mock)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()

	h.HealthCheck(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var body map[string]string
	json.NewDecoder(w.Body).Decode(&body)
	if body["status"] != "healthy" {
		t.Errorf("expected status 'healthy', got '%s'", body["status"])
	}
}

func TestPing(t *testing.T) {
	mock := &mockLimiter{allowResult: &limiter.Result{Allowed: true, Remaining: 10, Limit: 10}}
	h := handler.New(mock)

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()

	h.Ping(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var body map[string]string
	json.NewDecoder(w.Body).Decode(&body)
	if body["message"] != "pong" {
		t.Errorf("expected message 'pong', got '%s'", body["message"])
	}
}

func TestResource(t *testing.T) {
	mock := &mockLimiter{allowResult: &limiter.Result{Allowed: true, Remaining: 10, Limit: 10}}
	h := handler.New(mock)

	req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	w := httptest.NewRecorder()

	h.Resource(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("expected Content-Type 'application/json', got '%s'", contentType)
	}
}

func TestCheckLimit_MissingKey(t *testing.T) {
	mock := &mockLimiter{allowResult: &limiter.Result{Allowed: true, Remaining: 10, Limit: 10}}
	h := handler.New(mock)

	req := httptest.NewRequest(http.MethodGet, "/api/check", nil)
	w := httptest.NewRecorder()

	h.CheckLimit(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestCheckLimit_WithKey(t *testing.T) {
	mock := &mockLimiter{allowResult: &limiter.Result{Allowed: true, Remaining: 5, Limit: 10}}
	h := handler.New(mock)

	req := httptest.NewRequest(http.MethodGet, "/api/check?key=testuser", nil)
	w := httptest.NewRecorder()

	h.CheckLimit(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var result limiter.Result
	json.NewDecoder(w.Body).Decode(&result)
	if !result.Allowed {
		t.Error("expected allowed=true")
	}
	if result.Remaining != 5 {
		t.Errorf("expected remaining=5, got=%d", result.Remaining)
	}
}
