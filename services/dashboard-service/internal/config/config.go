package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration for dashboard-service (read-only aggregator).
type Config struct {
	AppEnv                  string
	Port                    int
	JWTSecret               string
	IdentityDatabaseURL     string
	MemberDatabaseURL       string
	OrganizationDatabaseURL string
	EventDatabaseURL        string
	AttendanceDatabaseURL   string
	LogLevel                string
	ShutdownTimeout         time.Duration
}

// Load reads configuration from environment variables and fails fast if required DSNs or secrets are missing.
func Load() (Config, error) {
	port, err := envInt("PORT", 8086)
	if err != nil {
		return Config{}, err
	}

	shutdownTimeout, err := envDuration("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if len(jwtSecret) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}

	reqEnv := func(key string) (string, error) {
		v := os.Getenv(key)
		if v == "" {
			return "", fmt.Errorf("%s is required", key)
		}
		return v, nil
	}

	identityDB, err := reqEnv("IDENTITY_DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	memberDB, err := reqEnv("MEMBER_DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	orgDB, err := reqEnv("ORGANIZATION_DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	eventDB, err := reqEnv("EVENT_DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	attDB, err := reqEnv("ATTENDANCE_DATABASE_URL")
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppEnv:                  envString("APP_ENV", "local"),
		Port:                    port,
		JWTSecret:               jwtSecret,
		IdentityDatabaseURL:     identityDB,
		MemberDatabaseURL:       memberDB,
		OrganizationDatabaseURL: orgDB,
		EventDatabaseURL:        eventDB,
		AttendanceDatabaseURL:   attDB,
		LogLevel:                envString("LOG_LEVEL", "info"),
		ShutdownTimeout:         shutdownTimeout,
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
