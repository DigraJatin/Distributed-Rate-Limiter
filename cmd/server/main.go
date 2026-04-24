package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/distributed-rate-limiter/config"
	"github.com/distributed-rate-limiter/handler"
	"github.com/distributed-rate-limiter/limiter"
	redisclient "github.com/distributed-rate-limiter/redis"
)

func main() {
	cfg := config.Load()

	// Connect to Redis
	rc, err := redisclient.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer rc.Close()
	log.Printf("Connected to Redis at %s", cfg.RedisAddr)

	// Initialize rate limiter based on configured algorithm
	var rl limiter.RateLimiter
	switch cfg.Algorithm {
	case "sliding_window":
		rl = limiter.NewSlidingWindow(rc.RDB, cfg.RateLimit, cfg.WindowSize)
		log.Printf("Using sliding window algorithm: %d requests per %s", cfg.RateLimit, cfg.WindowSize)
	default:
		rl = limiter.NewTokenBucket(rc.RDB, cfg.BucketCapacity, cfg.RefillRate)
		log.Printf("Using token bucket algorithm: capacity=%d, refill=%d/s", cfg.BucketCapacity, cfg.RefillRate)
	}

	// Set up router
	router := handler.NewRouter(rl)

	// Create HTTP server
	srv := &http.Server{
		Addr:         ":" + cfg.ServerPort,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("Server starting on port %s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server stopped")
}
