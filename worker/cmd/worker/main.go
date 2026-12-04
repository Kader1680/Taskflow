package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"taskflow/worker/internal/config"
	"taskflow/worker/internal/db"
	"taskflow/worker/internal/queue"
	"taskflow/worker/internal/runner"
)

const shutdownTimeout = 30 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg := config.Load()
	logger.Info("starting_worker", "worker_id", cfg.WorkerID, "concurrency", cfg.Concurrency)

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

	rn := runner.New(pool, q, cfg, logger)

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		rn.Heartbeat(ctx)
	}()

	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		loopID := i
		go func() {
			defer wg.Done()
			rn.RunWorkerLoop(ctx, loopID)
		}()
	}

	<-ctx.Done()
	logger.Info("shutdown_signal_received", "timeout", shutdownTimeout.String())

	// Each loop finishes its current job (if any) and then returns because
	// ctx is already cancelled; we just need to wait for that, bounded.
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		logger.Info("shutdown_complete")
	case <-time.After(shutdownTimeout):
		logger.Warn("shutdown_timed_out_forcing_exit")
	}
}
