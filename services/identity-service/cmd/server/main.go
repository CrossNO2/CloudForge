package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/CrossNO2/CloudForge/services/identity-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/identity-service/internal/config"
	"github.com/CrossNO2/CloudForge/services/identity-service/internal/httpapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "identity-service exited with error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := newLogger(cfg.AppEnv, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	poolCfg.MaxConns = 15
	poolCfg.MinConns = 2
	poolCfg.MaxConnLifetime = 30 * time.Minute

	dbCtx, dbCancel := context.WithTimeout(ctx, 5*time.Second)
	defer dbCancel()

	pool, err := pgxpool.NewWithConfig(dbCtx, poolCfg)
	if err != nil {
		return fmt.Errorf("create pgx pool: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(dbCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	tokenManager, err := auth.NewTokenManager(cfg.JWTSecret, "clubhub-identity", cfg.JWTAccessTTL)
	if err != nil {
		return fmt.Errorf("init token manager: %w", err)
	}
	authService := auth.NewService(pool, tokenManager, cfg.JWTRefreshTTL, auth.ServiceOptions{
		MaxLoginAttempts: cfg.LoginMaxAttempts,
		LockDuration:     cfg.LoginLockDuration,
	}, logger)

	if cfg.BootstrapEmail != "" && cfg.BootstrapPassword != "" {
		bootCtx, bootCancel := context.WithTimeout(ctx, 5*time.Second)
		created, bootErr := authService.BootstrapSuperAdmin(bootCtx, cfg.BootstrapEmail, cfg.BootstrapPassword, cfg.BootstrapFullName)
		bootCancel()
		if bootErr != nil {
			return fmt.Errorf("bootstrap super admin: %w", bootErr)
		}
		if created {
			logger.Info("bootstrapped initial SUPER_ADMIN account")
		}
	}

	authHandler := httpapi.NewAuthHandler(authService, logger)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           httpapi.NewRouter(logger, pool, tokenManager, authHandler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting identity-service",
			slog.Int("port", cfg.Port),
			slog.String("env", cfg.AppEnv),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutting down identity-service")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		logger.Info("identity-service stopped cleanly")
		return nil
	}
}

func newLogger(appEnv, level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: lvl}
	if strings.EqualFold(appEnv, "local") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
