// Command api runs the e-commerce HTTP API.
//
// It only wires dependencies together and manages the process lifecycle
// (startup, signal handling, graceful shutdown); all behavior lives in the
// internal packages.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"learninggo/internal/application/usecases"
	"learninggo/internal/config"
	"learninggo/internal/delivery/http/handlers"
	"learninggo/internal/delivery/http/middleware"
	"learninggo/internal/delivery/http/routes"
	"learninggo/internal/infrastructure/database/postgres"
	"learninggo/internal/infrastructure/security"
	"learninggo/internal/infrastructure/system"
	"learninggo/internal/shared/i18n"
	"learninggo/internal/shared/logger"
)

// rateLimiterIdleTTL is how long an IP's rate-limit state is kept after its
// last request.
const rateLimiterIdleTTL = 10 * time.Minute

func main() {
	if err := run(); err != nil {
		// The logger may not exist yet (config errors), so use stderr.
		fmt.Fprintf(os.Stderr, "api: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log := logger.New(os.Stdout, cfg.LogLevel)
	slog.SetDefault(log)

	// Catalogs are validated here, so a missing or broken translation stops
	// startup instead of reaching customers.
	translations, err := i18n.NewBundle()
	if err != nil {
		return fmt.Errorf("load translations: %w", err)
	}

	// ctx is cancelled on SIGINT/SIGTERM, which starts graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, postgres.PoolConfig{
		URL:            cfg.Database.URL,
		MaxConns:       cfg.Database.MaxConns,
		ConnectTimeout: cfg.Database.ConnectTimeout,
	})
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	hasher, err := security.NewArgon2idHasher(security.DefaultArgon2idParams, cfg.Security.PasswordHashConcurrency)
	if err != nil {
		return fmt.Errorf("create password hasher: %w", err)
	}

	registerCustomer := usecases.NewRegisterCustomer(
		postgres.NewCustomerRepository(pool, cfg.Database.QueryTimeout),
		hasher,
		system.UUIDv7Generator{},
		system.UTCClock{},
	)

	registerLimiter := middleware.NewIPRateLimiter(cfg.Security.RegisterRatePerMinute, cfg.Security.RegisterRateBurst, rateLimiterIdleTTL)
	defer registerLimiter.Stop()

	server := &http.Server{
		Addr: cfg.HTTP.Addr,
		Handler: routes.New(routes.Dependencies{
			Logger:            log,
			I18n:              translations,
			Auth:              handlers.NewAuthHandler(registerCustomer),
			Health:            handlers.NewHealthHandler(pool),
			RegisterRateLimit: registerLimiter,
		}),
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("http server starting", slog.String("addr", cfg.HTTP.Addr), slog.String("env", string(cfg.Env)))
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
		log.Info("shutdown signal received, draining connections")
	}

	// Stop accepting new connections and wait for in-flight requests, up to
	// the shutdown timeout. Deferred calls then close the limiter and pool.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	log.Info("http server stopped")
	return nil
}
