package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration for identity-service.
type Config struct {
	AppEnv            string
	Port              int
	DatabaseURL       string
	LogLevel          string
	ShutdownTimeout   time.Duration
	JWTSecret         string
	JWTAccessTTL      time.Duration
	JWTRefreshTTL     time.Duration
	LoginMaxAttempts  int
	LoginLockDuration time.Duration
	BootstrapEmail    string
	BootstrapPassword string
	BootstrapFullName string
}

// Load reads configuration from environment variables with safe local defaults.
// DATABASE_URL and JWT_SECRET are mandatory so the service fails fast when misconfigured.
func Load() (Config, error) {
	port, err := envInt("PORT", 8081)
	if err != nil {
		return Config{}, err
	}

	shutdownTimeout, err := envDuration("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	jwtAccessTTL, err := envDuration("JWT_ACCESS_TTL", 15*time.Minute)
	if err != nil {
		return Config{}, err
	}

	jwtRefreshTTL, err := envDuration("JWT_REFRESH_TTL", 168*time.Hour)
	if err != nil {
		return Config{}, err
	}

	loginMaxAttempts, err := envInt("LOGIN_MAX_ATTEMPTS", 5)
	if err != nil {
		return Config{}, err
	}

	loginLockDuration, err := envDuration("LOGIN_LOCK_DURATION", 15*time.Minute)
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
		AppEnv:            envString("APP_ENV", "local"),
		Port:              port,
		DatabaseURL:       dbURL,
		LogLevel:          envString("LOG_LEVEL", "info"),
		ShutdownTimeout:   shutdownTimeout,
		JWTSecret:         jwtSecret,
		JWTAccessTTL:      jwtAccessTTL,
		JWTRefreshTTL:     jwtRefreshTTL,
		LoginMaxAttempts:  loginMaxAttempts,
		LoginLockDuration: loginLockDuration,
		BootstrapEmail:    os.Getenv("BOOTSTRAP_SUPER_ADMIN_EMAIL"),
		BootstrapPassword: os.Getenv("BOOTSTRAP_SUPER_ADMIN_PASSWORD"),
		BootstrapFullName: envString("BOOTSTRAP_SUPER_ADMIN_NAME", "Platform Super Admin"),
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
