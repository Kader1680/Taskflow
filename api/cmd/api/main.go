package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"taskflow/api/internal/config"
	"taskflow/api/internal/db"
	"taskflow/api/internal/handlers"
	"taskflow/api/internal/queue"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg := config.Load()
	logger.Info("starting_api", "port", cfg.Port, "env", cfg.Env)

	// Root context for setup; cancelled only on shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database_connection_failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	q := queue.New(cfg.RedisAddr, cfg.RedisPassword)
	defer q.Close()

	h := handlers.New(pool, q, cfg, logger)
	router := handlers.NewRouter(h)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Run the server in the background so the main goroutine can wait on
	// the shutdown signal below.
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("http_server_listening", "addr", server.Addr)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_error", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		stop() // stop intercepting signals; a second signal force-kills.
		logger.Info("shutdown_signal_received", "timeout", cfg.ShutdownTimeout.String())

		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		// Graceful shutdown: stop accepting new connections, let
		// in-flight requests finish (up to the timeout), THEN close
		// downstream connections. This ordering matters: if Postgres or
		// Redis close first, in-flight requests fail instead of
		// completing cleanly. Kubernetes gives a pod exactly this kind of
		// grace period (terminationGracePeriodSeconds) before SIGKILL --
		// this is the application half of that contract.
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful_shutdown_failed", "error", err)
			server.Close()
		}
		logger.Info("shutdown_complete")
	}
}
