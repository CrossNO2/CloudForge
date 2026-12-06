package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration for identity-service.
type Config struct {
	AppEnv          string
	Port            int
	DatabaseURL     string
	LogLevel        string
	ShutdownTimeout time.Duration
}

// Load reads configuration from environment variables with safe local defaults.
// DATABASE_URL is mandatory so the service fails fast when misconfigured.
func Load() (Config, error) {
	port, err := envInt("PORT", 8081)
	if err != nil {
		return Config{}, err
	}

	shutdownTimeout, err := envDuration("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	return Config{
		AppEnv:          envString("APP_ENV", "local"),
		Port:            port,
		DatabaseURL:     dbURL,
		LogLevel:        envString("LOG_LEVEL", "info"),
		ShutdownTimeout: shutdownTimeout,
	}, nil
}

func envString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(v)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(v)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return parsed, nil
}
