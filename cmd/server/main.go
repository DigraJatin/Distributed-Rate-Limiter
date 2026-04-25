// Package main is the entry point of the distributed rate limiter service.
// In Go, every executable program must have a "main" package with a "main()" function.
// This file wires together all the components: config, Redis, rate limiter, and HTTP server.
package main

import (
	"context"  // context: used to pass deadlines/cancellation signals across API boundaries
	"log"      // log: simple logging to standard output
	"net/http" // net/http: Go's built-in HTTP server and client library
	"os"       // os: provides access to operating system features like signals
	"os/signal"
	"syscall" // syscall: low-level OS signal constants (SIGINT = Ctrl+C, SIGTERM = kill)
	"time"    // time: time-related utilities (durations, timers, etc.)

	"github.com/distributed-rate-limiter/config"
	"github.com/distributed-rate-limiter/handler"
	"github.com/distributed-rate-limiter/limiter"
	redisclient "github.com/distributed-rate-limiter/redis" // aliased as "redisclient" to avoid name clash with the redis library
)

func main() {
	// ── Step 1: Load Configuration ──
	// Reads settings from environment variables (or uses defaults).
	// Example: SERVER_PORT=8080, REDIS_ADDR=localhost:6379
	cfg := config.Load()

	// ── Step 2: Connect to Redis ──
	// Redis is an in-memory database used here to store rate limit counters.
	// This allows the rate limiter to work across multiple server instances (distributed).
	rc, err := redisclient.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		// log.Fatalf prints the error and immediately exits the program (os.Exit(1))
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	// "defer" schedules rc.Close() to run when main() returns — ensures cleanup happens.
	defer rc.Close()
	log.Printf("Connected to Redis at %s", cfg.RedisAddr)

	// ── Step 3: Initialize the Rate Limiter ──
	// "var rl limiter.RateLimiter" declares a variable of the RateLimiter interface type.
	// Go interfaces let you swap implementations without changing the rest of the code.
	var rl limiter.RateLimiter
	switch cfg.Algorithm {
	case "sliding_window":
		// Sliding Window: counts requests in a rolling time window (e.g., 10 req per 60s).
		rl = limiter.NewSlidingWindow(rc.RDB, cfg.RateLimit, cfg.WindowSize)
		log.Printf("Using sliding window algorithm: %d requests per %s", cfg.RateLimit, cfg.WindowSize)
	default:
		// Token Bucket (default): tokens refill at a steady rate; each request costs 1 token.
		rl = limiter.NewTokenBucket(rc.RDB, cfg.BucketCapacity, cfg.RefillRate)
		log.Printf("Using token bucket algorithm: capacity=%d, refill=%d/s", cfg.BucketCapacity, cfg.RefillRate)
	}

	// ── Step 4: Set Up the HTTP Router ──
	// The router maps URL paths (like /ping, /api/resource) to handler functions.
	router := handler.NewRouter(rl)

	// ── Step 5: Create the HTTP Server ──
	// http.Server is Go's built-in server struct. We configure timeouts to prevent
	// slow clients from holding connections open forever (important for production).
	srv := &http.Server{
		Addr:         ":" + cfg.ServerPort,  // e.g., ":8080" — listen on all interfaces, port 8080
		Handler:      router,                // our router handles all incoming requests
		ReadTimeout:  10 * time.Second,      // max time to read the full request
		WriteTimeout: 10 * time.Second,      // max time to write the response
		IdleTimeout:  60 * time.Second,      // max time for keep-alive connections to stay idle
	}

	// ── Step 6: Start the Server in a Goroutine ──
	// "go func() { ... }()" launches a goroutine — a lightweight concurrent thread.
	// We run the server in a goroutine so the main function can continue to the
	// graceful shutdown logic below (otherwise ListenAndServe would block forever).
	go func() {
		log.Printf("Server starting on port %s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// ── Step 7: Graceful Shutdown ──
	// We create a "channel" (chan) to receive OS signals. Channels are Go's way of
	// communicating between goroutines safely.
	quit := make(chan os.Signal, 1)
	// Tell the OS to send SIGINT (Ctrl+C) and SIGTERM (docker stop) to our channel.
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	// "<-quit" blocks here until a signal is received. The program just waits.
	<-quit

	log.Println("Shutting down server...")
	// Give in-flight requests 10 seconds to finish before forcing shutdown.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel() // Always call cancel to release resources associated with the context.

	// srv.Shutdown gracefully stops the server: stops accepting new connections,
	// waits for active requests to complete (up to the context timeout).
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server stopped")
}
