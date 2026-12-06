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

	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/config"
	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/dashboard"
	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/httpapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

type multiPinger struct {
	pools []*pgxpool.Pool
}

func (m multiPinger) Ping(ctx context.Context) error {
	for _, p := range m.pools {
		if p == nil {
			continue
		}
		if err := p.Ping(ctx); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "dashboard-service exited with error: %v\n", err)
		os.Exit(1)
	}
}

func openPool(ctx context.Context, name, dsn string) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse %s database url: %w", name, err)
	}
	poolCfg.MaxConns = 8
	poolCfg.MinConns = 1
	poolCfg.MaxConnLifetime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create %s pgx pool: %w", name, err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping %s database: %w", name, err)
	}
	return pool, nil
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := newLogger(cfg.AppEnv, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbCtx, dbCancel := context.WithTimeout(ctx, 5*time.Second)
	defer dbCancel()

	identityPool, err := openPool(dbCtx, "identity", cfg.IdentityDatabaseURL)
	if err != nil {
		return err
	}
	defer identityPool.Close()

	memberPool, err := openPool(dbCtx, "member", cfg.MemberDatabaseURL)
	if err != nil {
		return err
	}
	defer memberPool.Close()

	orgPool, err := openPool(dbCtx, "organization", cfg.OrganizationDatabaseURL)
	if err != nil {
		return err
	}
	defer orgPool.Close()

	eventPool, err := openPool(dbCtx, "event", cfg.EventDatabaseURL)
	if err != nil {
		return err
	}
	defer eventPool.Close()

	attPool, err := openPool(dbCtx, "attendance", cfg.AttendanceDatabaseURL)
	if err != nil {
		return err
	}
	defer attPool.Close()

	verifier, err := auth.NewVerifier(cfg.JWTSecret, "clubhub-identity")
	if err != nil {
		return fmt.Errorf("init jwt verifier: %w", err)
	}

	pools := dashboard.Pools{
		Identity:     identityPool,
		Member:       memberPool,
		Organization: orgPool,
		Event:        eventPool,
		Attendance:   attPool,
	}
	svc := dashboard.NewService(pools, logger)
	handler := httpapi.NewDashboardHandler(svc, logger)
	pinger := multiPinger{pools: []*pgxpool.Pool{identityPool, memberPool, orgPool, eventPool, attPool}}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           httpapi.NewRouter(logger, pinger, verifier, handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting dashboard-service",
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
		logger.Info("shutting down dashboard-service")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		logger.Info("dashboard-service stopped cleanly")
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
