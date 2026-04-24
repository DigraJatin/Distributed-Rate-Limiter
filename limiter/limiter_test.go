package limiter_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/distributed-rate-limiter/limiter"
	"github.com/redis/go-redis/v9"
)

func getTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available at %s: %v", addr, err)
	}
	return rdb
}

func cleanupKey(t *testing.T, rdb *redis.Client, key string) {
	t.Helper()
	rdb.Del(context.Background(), key)
}

// --- Token Bucket Tests ---

func TestTokenBucket_AllowsUpToCapacity(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	capacity := 5
	key := fmt.Sprintf("test:tb:capacity:%d", time.Now().UnixNano())
	cleanupKey(t, rdb, "rate_limit:tb:"+key)
	defer cleanupKey(t, rdb, "rate_limit:tb:"+key)

	tb := limiter.NewTokenBucket(rdb, capacity, 1)

	for i := 0; i < capacity; i++ {
		result, err := tb.Allow(context.Background(), key)
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i, err)
		}
		if !result.Allowed {
			t.Fatalf("request %d: expected allowed, got denied", i)
		}
		expected := int64(capacity - i - 1)
		if result.Remaining != expected {
			t.Errorf("request %d: expected remaining=%d, got=%d", i, expected, result.Remaining)
		}
	}

	// Next request should be denied
	result, err := tb.Allow(context.Background(), key)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Allowed {
		t.Error("expected denied after capacity exhausted")
	}
}

func TestTokenBucket_RefillsOverTime(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	key := fmt.Sprintf("test:tb:refill:%d", time.Now().UnixNano())
	cleanupKey(t, rdb, "rate_limit:tb:"+key)
	defer cleanupKey(t, rdb, "rate_limit:tb:"+key)

	capacity := 2
	refillRate := 10 // 10 tokens/sec = 1 token per 100ms

	tb := limiter.NewTokenBucket(rdb, capacity, refillRate)

	// Exhaust all tokens
	for i := 0; i < capacity; i++ {
		tb.Allow(context.Background(), key)
	}

	// Wait for refill
	time.Sleep(200 * time.Millisecond)

	result, err := tb.Allow(context.Background(), key)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Allowed {
		t.Error("expected allowed after refill period")
	}
}

func TestTokenBucket_DifferentKeys(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	key1 := fmt.Sprintf("test:tb:key1:%d", time.Now().UnixNano())
	key2 := fmt.Sprintf("test:tb:key2:%d", time.Now().UnixNano())
	defer cleanupKey(t, rdb, "rate_limit:tb:"+key1)
	defer cleanupKey(t, rdb, "rate_limit:tb:"+key2)

	tb := limiter.NewTokenBucket(rdb, 1, 1)

	// Use key1's single token
	r1, _ := tb.Allow(context.Background(), key1)
	if !r1.Allowed {
		t.Error("key1 should be allowed")
	}

	// key2 should still have its own token
	r2, _ := tb.Allow(context.Background(), key2)
	if !r2.Allowed {
		t.Error("key2 should be allowed independently")
	}
}

func TestTokenBucket_Name(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	tb := limiter.NewTokenBucket(rdb, 10, 1)
	if tb.Name() != "token_bucket" {
		t.Errorf("expected name 'token_bucket', got '%s'", tb.Name())
	}
}

// --- Sliding Window Tests ---

func TestSlidingWindow_AllowsUpToLimit(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	limit := 5
	key := fmt.Sprintf("test:sw:limit:%d", time.Now().UnixNano())
	defer cleanupKey(t, rdb, "rate_limit:sw:"+key)

	sw := limiter.NewSlidingWindow(rdb, limit, 10*time.Second)

	for i := 0; i < limit; i++ {
		result, err := sw.Allow(context.Background(), key)
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i, err)
		}
		if !result.Allowed {
			t.Fatalf("request %d: expected allowed, got denied", i)
		}
	}

	// Next request should be denied
	result, err := sw.Allow(context.Background(), key)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Allowed {
		t.Error("expected denied after limit reached")
	}
	if result.Remaining != 0 {
		t.Errorf("expected remaining=0, got=%d", result.Remaining)
	}
}

func TestSlidingWindow_WindowExpiry(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	key := fmt.Sprintf("test:sw:expiry:%d", time.Now().UnixNano())
	defer cleanupKey(t, rdb, "rate_limit:sw:"+key)

	sw := limiter.NewSlidingWindow(rdb, 1, 500*time.Millisecond)

	// Use the single allowed request
	r1, _ := sw.Allow(context.Background(), key)
	if !r1.Allowed {
		t.Fatal("first request should be allowed")
	}

	// Immediately should be denied
	r2, _ := sw.Allow(context.Background(), key)
	if r2.Allowed {
		t.Fatal("second request should be denied")
	}

	// Wait for window to expire
	time.Sleep(600 * time.Millisecond)

	// Should be allowed again
	r3, err := sw.Allow(context.Background(), key)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !r3.Allowed {
		t.Error("expected allowed after window expiry")
	}
}

func TestSlidingWindow_DifferentKeys(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	key1 := fmt.Sprintf("test:sw:key1:%d", time.Now().UnixNano())
	key2 := fmt.Sprintf("test:sw:key2:%d", time.Now().UnixNano())
	defer cleanupKey(t, rdb, "rate_limit:sw:"+key1)
	defer cleanupKey(t, rdb, "rate_limit:sw:"+key2)

	sw := limiter.NewSlidingWindow(rdb, 1, 10*time.Second)

	r1, _ := sw.Allow(context.Background(), key1)
	if !r1.Allowed {
		t.Error("key1 should be allowed")
	}

	r2, _ := sw.Allow(context.Background(), key2)
	if !r2.Allowed {
		t.Error("key2 should be allowed independently")
	}
}

func TestSlidingWindow_Name(t *testing.T) {
	rdb := getTestRedis(t)
	defer rdb.Close()

	sw := limiter.NewSlidingWindow(rdb, 10, time.Minute)
	if sw.Name() != "sliding_window" {
		t.Errorf("expected name 'sliding_window', got '%s'", sw.Name())
	}
}
