package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds all application configuration.
type Config struct {
	ServerPort     string
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	Algorithm      string // "token_bucket" or "sliding_window"
	RateLimit      int
	WindowSize     time.Duration
	BucketCapacity int
	RefillRate     int // tokens per second
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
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

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
