// Package config handles application configuration.
// It reads settings from environment variables, falling back to sensible defaults.
// This pattern is common in Go microservices — it makes the app configurable via
// Docker, Kubernetes, or .env files without recompiling.
package config

import (
	"os"      // os: used to read environment variables via os.Getenv()
	"strconv" // strconv: converts strings to other types (e.g., string -> int)
	"time"    // time: provides Duration type for time-based config values
)

// Config holds all application configuration.
// Each field maps to an environment variable. The struct acts as a single source of
// truth for all settings, making them easy to pass around the application.
type Config struct {
	ServerPort     string        // SERVER_PORT: HTTP server listen port (default: "8080")
	RedisAddr      string        // REDIS_ADDR: Redis server address (default: "localhost:6379")
	RedisPassword  string        // REDIS_PASSWORD: Redis auth password (default: "" = no auth)
	RedisDB        int           // REDIS_DB: Redis database number 0-15 (default: 0)
	Algorithm      string        // RATE_LIMIT_ALGORITHM: "token_bucket" or "sliding_window"
	RateLimit      int           // RATE_LIMIT: max requests per window for sliding window (default: 10)
	WindowSize     time.Duration // WINDOW_SIZE_SECONDS: sliding window duration (default: 60s)
	BucketCapacity int           // BUCKET_CAPACITY: max tokens in the bucket (default: 10)
	RefillRate     int           // REFILL_RATE: tokens added per second (default: 1)
}

// Load reads configuration from environment variables with sensible defaults.
// In Go, functions starting with a capital letter are "exported" (public) — they
// can be called from other packages. Lowercase functions are private.
func Load() *Config {
	// The * in *Config means this function returns a POINTER to a Config struct.
	// Pointers avoid copying the entire struct; the caller gets a reference instead.
	return &Config{
		ServerPort:     getEnv("SERVER_PORT", "8080"),
		RedisAddr:      getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:  getEnv("REDIS_PASSWORD", ""),
		RedisDB:        getEnvInt("REDIS_DB", 0),
		Algorithm:      getEnv("RATE_LIMIT_ALGORITHM", "token_bucket"),
		RateLimit:      getEnvInt("RATE_LIMIT", 10),
		WindowSize:     time.Duration(getEnvInt("WINDOW_SIZE_SECONDS", 60)) * time.Second,
		BucketCapacity: getEnvInt("BUCKET_CAPACITY", 10),
		RefillRate:     getEnvInt("REFILL_RATE", 1),
	}
}

// getEnv returns the value of an environment variable, or a fallback default.
// Lowercase name = private function, only usable within this package.
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getEnvInt is like getEnv but converts the value to an integer.
// If the env var is missing or not a valid number, it returns the fallback.
func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		// strconv.Atoi = "ASCII to Integer" — converts a string like "42" to int 42
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
