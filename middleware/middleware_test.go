package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/distributed-rate-limiter/middleware"
)

func TestIPKeyFunc_RemoteAddr(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "192.168.1.1:12345"

	key := middleware.IPKeyFunc(r)
	if key != "ip:192.168.1.1" {
		t.Errorf("expected 'ip:192.168.1.1', got '%s'", key)
	}
}

func TestIPKeyFunc_XForwardedFor(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Forwarded-For", "10.0.0.1, 172.16.0.1")

	key := middleware.IPKeyFunc(r)
	if key != "ip:10.0.0.1" {
		t.Errorf("expected 'ip:10.0.0.1', got '%s'", key)
	}
}

func TestIPKeyFunc_XRealIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Real-Ip", "10.0.0.2")

	key := middleware.IPKeyFunc(r)
	if key != "ip:10.0.0.2" {
		t.Errorf("expected 'ip:10.0.0.2', got '%s'", key)
	}
}

func TestUserKeyFunc_WithUserID(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-User-ID", "user123")

	key := middleware.UserKeyFunc(r)
	if key != "user:user123" {
		t.Errorf("expected 'user:user123', got '%s'", key)
	}
}

func TestUserKeyFunc_FallbackToIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "192.168.1.1:12345"

	key := middleware.UserKeyFunc(r)
	if key != "ip:192.168.1.1" {
		t.Errorf("expected 'ip:192.168.1.1', got '%s'", key)
	}
}

func TestCompositeKeyFunc_PrefersUser(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-User-ID", "user456")
	r.RemoteAddr = "192.168.1.1:12345"

	key := middleware.CompositeKeyFunc(r)
	if key != "user:user456" {
		t.Errorf("expected 'user:user456', got '%s'", key)
	}
}

func TestIPKeyFunc_InvalidXFF_FallsBackToXRealIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	r.Header.Set("X-Real-Ip", "10.0.0.3")

	key := middleware.IPKeyFunc(r)
	if key != "ip:10.0.0.3" {
		t.Errorf("expected 'ip:10.0.0.3', got '%s'", key)
	}
}
