package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"taskflow/worker/internal/config"
	"taskflow/worker/internal/models"
	"taskflow/worker/internal/processor"
	"taskflow/worker/internal/queue"
)

const jobTimeout = 60 * time.Second

type Runner struct {
	DB     *pgxpool.Pool
	Queue  *queue.Queue
	Cfg    config.Config
	Logger *slog.Logger
}

func New(db *pgxpool.Pool, q *queue.Queue, cfg config.Config, logger *slog.Logger) *Runner {
	return &Runner{DB: db, Queue: q, Cfg: cfg, Logger: logger}
}

// RunWorkerLoop is one of Cfg.Concurrency identical goroutines, each
// pulling jobs from the shared Redis queue and processing them serially.
// It exits cleanly when ctx is cancelled, finishing whatever job it is
// currently on first.
func (rn *Runner) RunWorkerLoop(ctx context.Context, loopID int) {
	log := rn.Logger.With("loop_id", loopID)
	log.Info("worker_loop_started")

	for {
		select {
		case <-ctx.Done():
			log.Info("worker_loop_stopping")
			return
		default:
		}

		jobID, err := rn.Queue.Dequeue(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				log.Info("worker_loop_stopped")
				return
			}
			log.Error("dequeue_error", "error", err)
			time.Sleep(time.Second) // avoid a hot loop against a flaky Redis
			continue
		}

		rn.processJob(ctx, jobID, log)
	}
}

func (rn *Runner) processJob(ctx context.Context, jobID string, log *slog.Logger) {
	job, err := rn.claimJob(ctx, jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Job was already claimed (shouldn't happen with a single
			// queue and single consume-per-ID, but is cheap to guard) or
			// was deleted. Either way, nothing to do.
			log.Warn("job_not_claimable", "job_id", jobID)
			return
		}
		log.Error("claim_job_failed", "job_id", jobID, "error", err)
		return
	}

	log = log.With("job_id", job.ID, "job_type", job.Type, "attempt", job.Attempts)
	log.Info("job_started")
	rn.recordEvent(ctx, job.ID, "started", fmt.Sprintf("attempt %d/%d", job.Attempts, job.MaxAttempts))

	proc, err := processor.For(job.Type)
	if err != nil {
		rn.failPermanently(ctx, job, err.Error())
		log.Error("no_processor", "error", err)
		return
	}

	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout)
	result, procErr := proc(jobCtx, job.Payload)
	cancel()

	if procErr != nil {
		rn.handleFailure(ctx, job, procErr, log)
		return
	}

	if err := rn.completeJob(ctx, job.ID, result); err != nil {
		log.Error("complete_job_failed", "error", err)
		return
	}
	rn.recordEvent(ctx, job.ID, "completed", "")
	rn.incrementWorkerCounter(ctx, true)
	log.Info("job_completed")
}

// claimJob atomically transitions a job from pending to processing,
// incrementing its attempt counter, and returns the claimed row.
// The WHERE status = 'pending' guard is what makes this safe to call even
// if, hypothetically, two workers raced on the same job ID.
func (rn *Runner) claimJob(ctx context.Context, jobID string) (*models.Job, error) {
	var job models.Job
	err := rn.DB.QueryRow(ctx, `
		UPDATE jobs
		SET status = 'processing', attempts = attempts + 1, started_at = now(), updated_at = now()
		WHERE id = $1 AND status IN ('pending', 'failed')
		RETURNING id, user_id, type, status, payload, attempts, max_attempts, created_at
	`, jobID).Scan(&job.ID, &job.UserID, &job.Type, &job.Status, &job.Payload,
		&job.Attempts, &job.MaxAttempts, &job.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (rn *Runner) completeJob(ctx context.Context, jobID string, result []byte) error {
	_, err := rn.DB.Exec(ctx, `
		UPDATE jobs SET status = 'completed', result = $2, finished_at = now(), updated_at = now()
		WHERE id = $1
	`, jobID, result)
	return err
}

// handleFailure decides whether a failed job gets another attempt
// (with exponential backoff) or moves to the dead letter state.
func (rn *Runner) handleFailure(ctx context.Context, job *models.Job, procErr error, log *slog.Logger) {
	rn.incrementWorkerCounter(ctx, false)
	rn.recordEvent(ctx, job.ID, "failed", procErr.Error())

	if job.Attempts >= job.MaxAttempts {
		rn.failPermanently(ctx, job, procErr.Error())
		log.Warn("job_dead_lettered", "attempts", job.Attempts, "error", procErr.Error())
		return
	}

	backoff := backoffDuration(job.Attempts)
	nextRetry := time.Now().Add(backoff)

	_, err := rn.DB.Exec(ctx, `
		UPDATE jobs SET status = 'failed', error_message = $2, next_retry_at = $3, updated_at = now()
		WHERE id = $1
	`, job.ID, procErr.Error(), nextRetry)
	if err != nil {
		log.Error("update_failed_job_error", "error", err)
		return
	}

	log.Warn("job_retry_scheduled", "backoff", backoff.String(), "attempt", job.Attempts, "max_attempts", job.MaxAttempts)

	// Requeue after the backoff elapses. This sleeps in its own goroutine
	// so it doesn't block this worker loop from picking up other jobs.
	jobID := job.ID
	go func() {
		timer := time.NewTimer(backoff)
		defer timer.Stop()
		select {
		case <-timer.C:
			requeueCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := rn.Queue.Requeue(requeueCtx, jobID); err != nil {
				rn.Logger.Error("requeue_failed", "job_id", jobID, "error", err)
			}
		case <-ctx.Done():
			// Worker is shutting down. The job stays in 'failed' with a
			// next_retry_at in the past and nothing currently watching it
			// -- this is a real gap (see README: reconciliation).
		}
	}()
}

func (rn *Runner) failPermanently(ctx context.Context, job *models.Job, message string) {
	_, err := rn.DB.Exec(ctx, `
		UPDATE jobs SET status = 'dead_letter', error_message = $2, finished_at = now(), updated_at = now()
		WHERE id = $1
	`, job.ID, message)
	if err != nil {
		rn.Logger.Error("dead_letter_update_failed", "job_id", job.ID, "error", err)
	}
	rn.recordEvent(ctx, job.ID, "dead_lettered", message)
}

// backoffDuration is a capped exponential backoff: 2s, 4s, 8s, 16s... up
// to a 2 minute ceiling.
func backoffDuration(attempt int) time.Duration {
	base := 2 * time.Second
	d := time.Duration(math.Pow(2, float64(attempt))) * base
	max := 2 * time.Minute
	if d > max {
		return max
	}
	return d
}

func (rn *Runner) recordEvent(ctx context.Context, jobID, event, detail string) {
	_, err := rn.DB.Exec(ctx,
		`INSERT INTO job_events (job_id, event, detail) VALUES ($1, $2, $3)`,
		jobID, event, detail)
	if err != nil {
		rn.Logger.Warn("record_event_failed", "job_id", jobID, "error", err)
	}
}

func (rn *Runner) incrementWorkerCounter(ctx context.Context, success bool) {
	column := "jobs_processed"
	if !success {
		column = "jobs_failed"
	}
	_, err := rn.DB.Exec(ctx, fmt.Sprintf(`
		UPDATE workers SET %s = %s + 1 WHERE id = $1
	`, column, column), rn.Cfg.WorkerID)
	if err != nil {
		rn.Logger.Warn("increment_worker_counter_failed", "error", err)
	}
}

// Heartbeat upserts this worker's row every interval until ctx is
// cancelled, then marks it offline on the way out. The API's /workers and
// /stats endpoints treat a stale heartbeat as "offline" regardless of what
// this field says, as a backstop against an ungraceful kill (SIGKILL)
// skipping this final write entirely.
func (rn *Runner) Heartbeat(ctx context.Context) {
	hostname, _ := os.Hostname()
	upsert := func() {
		_, err := rn.DB.Exec(context.Background(), `
			INSERT INTO workers (id, hostname, status, last_heartbeat, started_at)
			VALUES ($1, $2, 'online', now(), now())
			ON CONFLICT (id) DO UPDATE SET status = 'online', last_heartbeat = now(), hostname = $2
		`, rn.Cfg.WorkerID, hostname)
		if err != nil {
			rn.Logger.Warn("heartbeat_failed", "error", err)
		}
	}

	upsert()
	ticker := time.NewTicker(time.Duration(rn.Cfg.HeartbeatSecs) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			upsert()
		case <-ctx.Done():
			_, err := rn.DB.Exec(context.Background(), `
				UPDATE workers SET status = 'offline', last_heartbeat = now() WHERE id = $1
			`, rn.Cfg.WorkerID)
			if err != nil {
				rn.Logger.Warn("offline_heartbeat_failed", "error", err)
			}
			return
		}
	}
}
