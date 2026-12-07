package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration for member-service.
type Config struct {
	AppEnv                  string
	Port                    int
	DatabaseURL             string
	JWTSecret               string
	LogLevel                string
	ShutdownTimeout         time.Duration
	GoogleSheetsAPIKey      string
	GoogleSheetsBearerToken string
	GoogleSheetsBaseURL     string
}

// Load reads configuration from environment variables with safe local defaults.
// DATABASE_URL and JWT_SECRET are mandatory so the service fails fast when misconfigured.
func Load() (Config, error) {
	port, err := envInt("PORT", 8082)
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

	jwtSecret := os.Getenv("JWT_SECRET")
	if len(jwtSecret) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}

	return Config{
		AppEnv:                  envString("APP_ENV", "local"),
		Port:                    port,
		DatabaseURL:             dbURL,
		JWTSecret:               jwtSecret,
		LogLevel:                envString("LOG_LEVEL", "info"),
		ShutdownTimeout:         shutdownTimeout,
		GoogleSheetsAPIKey:      os.Getenv("GOOGLE_SHEETS_API_KEY"),
		GoogleSheetsBearerToken: os.Getenv("GOOGLE_SHEETS_BEARER_TOKEN"),
		GoogleSheetsBaseURL:     envString("GOOGLE_SHEETS_BASE_URL", "https://sheets.googleapis.com"),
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
