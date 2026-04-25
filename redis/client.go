// Package redis provides a wrapper around the Redis client library.
// It handles connection setup, configuration, and lifecycle management.
//
// Redis is used as the backing store for rate limit counters because:
//   - It's extremely fast (in-memory, single-threaded — no lock contention)
//   - It supports atomic Lua scripts (critical for distributed rate limiting)
//   - Multiple server instances can share the same Redis, making limits global
package redis

import (
	"context" // context: used to set timeouts on the Redis connection attempt
	"fmt"     // fmt: string formatting (used for error wrapping)
	"time"    // time: timeout durations for connection and operations

	"github.com/redis/go-redis/v9" // go-redis: the most popular Redis client for Go
)

// Client wraps the Redis client.
// We wrap it instead of using redis.Client directly so we can:
//   - Add custom methods later (e.g., health checks)
//   - Control the public API surface
//   - Make testing easier (you could create a mock Client)
type Client struct {
	RDB *redis.Client // RDB is exported (capital R) so other packages can access the raw client
}

// NewClient creates and verifies a new Redis connection.
// It pings Redis immediately to ensure the connection works — this way the app
// fails fast on startup if Redis is unreachable, rather than failing on the first request.
//
// Parameters:
//   - addr: Redis server address in "host:port" format (e.g., "localhost:6379")
//   - password: Redis AUTH password (empty string for no authentication)
//   - db: Redis database number (0-15, most apps use 0)
func NewClient(addr, password string, db int) (*Client, error) {
	// Create the Redis client with connection options.
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		DialTimeout:  5 * time.Second, // Max time to establish TCP connection
		ReadTimeout:  3 * time.Second, // Max time to wait for a Redis response
		WriteTimeout: 3 * time.Second, // Max time to send a command to Redis
		PoolSize:     20,              // Connection pool size — reuses connections for performance
	})

	// Verify the connection by sending a PING command.
	// context.WithTimeout ensures we don't wait forever if Redis is unresponsive.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel() // Always call cancel to free resources — defer ensures it runs when the function exits.

	if err := rdb.Ping(ctx).Err(); err != nil {
		// fmt.Errorf with %w "wraps" the original error, preserving it for debugging.
		// The caller can use errors.Is() or errors.As() to inspect the original error.
		return nil, fmt.Errorf("redis connection failed: %w", err)
	}

	return &Client{RDB: rdb}, nil
}

// Close gracefully shuts down the Redis client.
// This releases the connection pool and any resources held by the client.
// Called via "defer rc.Close()" in main.go to ensure cleanup on shutdown.
func (c *Client) Close() error {
	return c.RDB.Close()
}
