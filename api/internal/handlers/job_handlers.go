package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"taskflow/api/internal/middleware"
	"taskflow/api/internal/models"
)

var validJobTypes = map[models.JobType]bool{
	models.JobTypeImageResize:    true,
	models.JobTypeReportGenerate: true,
}

type createJobRequest struct {
	Type        models.JobType  `json:"type"`
	Payload     json.RawMessage `json:"payload"`
	Priority    int             `json:"priority"`
	MaxAttempts int             `json:"max_attempts"`
}

// CreateJob validates and persists a new job, then enqueues its ID onto
// Redis for a worker to pick up. The two writes (Postgres insert, Redis
// push) are NOT atomic -- a crash between them is one of the failure modes
// you will be asked to reason about later (incident: worker crashes & job
// recovery / reconciliation).
func (h *Handler) CreateJob(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var req createJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if !validJobTypes[req.Type] {
		writeError(w, http.StatusBadRequest, "unsupported job type: "+string(req.Type))
		return
	}
	if len(req.Payload) == 0 {
		req.Payload = json.RawMessage(`{}`)
	}
	if req.MaxAttempts <= 0 {
		req.MaxAttempts = 3
	}

	var job models.Job
	err := h.DB.QueryRow(r.Context(),
		`INSERT INTO jobs (user_id, type, payload, priority, max_attempts)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, user_id, type, status, payload, attempts, max_attempts, priority, created_at, updated_at`,
		userID, req.Type, req.Payload, req.Priority, req.MaxAttempts,
	).Scan(&job.ID, &job.UserID, &job.Type, &job.Status, &job.Payload,
		&job.Attempts, &job.MaxAttempts, &job.Priority, &job.CreatedAt, &job.UpdatedAt)
	if err != nil {
		h.Logger.Error("insert_job_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to create job")
		return
	}

	if err := h.Queue.Enqueue(r.Context(), job.ID, req.Priority > 0); err != nil {
		// The job row exists but nothing will ever pick it up. We log
		// loudly and still return success-with-a-warning rather than
		// pretending the write didn't happen -- the row is real and a
		// reconciliation job (or manual retry) can re-enqueue it.
		h.Logger.Error("enqueue_job_failed", "job_id", job.ID, "error", err)
		writeJSON(w, http.StatusCreated, map[string]interface{}{
			"job":     job,
			"warning": "job created but failed to enqueue; it will need to be retried",
		})
		return
	}

	h.recordEvent(r.Context(), job.ID, "created", "")
	writeJSON(w, http.StatusCreated, job)
}

// ListJobs returns the authenticated user's jobs, newest first, with
// simple status filtering and pagination.
func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserIDFromContext(r.Context())

	limit := 25
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}
	statusFilter := r.URL.Query().Get("status")

	query := `
		SELECT id, user_id, type, status, payload, result, error_message,
		       attempts, max_attempts, priority, created_at, updated_at, started_at, finished_at
		FROM jobs
		WHERE user_id = $1`
	args := []interface{}{userID}

	if statusFilter != "" {
		query += ` AND status = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4`
		args = append(args, statusFilter, limit, offset)
	} else {
		query += ` ORDER BY created_at DESC LIMIT $2 OFFSET $3`
		args = append(args, limit, offset)
	}

	rows, err := h.DB.Query(r.Context(), query, args...)
	if err != nil {
		h.Logger.Error("list_jobs_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to list jobs")
		return
	}
	defer rows.Close()

	jobs := []models.Job{}
	for rows.Next() {
		var j models.Job
		if err := rows.Scan(&j.ID, &j.UserID, &j.Type, &j.Status, &j.Payload, &j.Result,
			&j.ErrorMessage, &j.Attempts, &j.MaxAttempts, &j.Priority,
			&j.CreatedAt, &j.UpdatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
			h.Logger.Error("scan_job_failed", "error", err)
			continue
		}
		jobs = append(jobs, j)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"jobs":   jobs,
		"limit":  limit,
		"offset": offset,
	})
}

// GetJob returns a single job owned by the authenticated user, including
// its event history.
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserIDFromContext(r.Context())
	jobID := chi.URLParam(r, "id")
	if _, err := uuid.Parse(jobID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid job id")
		return
	}

	var j models.Job
	err := h.DB.QueryRow(r.Context(), `
		SELECT id, user_id, type, status, payload, result, error_message,
		       attempts, max_attempts, priority, created_at, updated_at, started_at, finished_at
		FROM jobs WHERE id = $1 AND user_id = $2`,
		jobID, userID,
	).Scan(&j.ID, &j.UserID, &j.Type, &j.Status, &j.Payload, &j.Result,
		&j.ErrorMessage, &j.Attempts, &j.MaxAttempts, &j.Priority,
		&j.CreatedAt, &j.UpdatedAt, &j.StartedAt, &j.FinishedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	} else if err != nil {
		h.Logger.Error("get_job_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to fetch job")
		return
	}

	events := []models.JobEvent{}
	rows, err := h.DB.Query(r.Context(),
		`SELECT id, job_id, event, COALESCE(detail, ''), created_at
		 FROM job_events WHERE job_id = $1 ORDER BY created_at ASC`, jobID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var e models.JobEvent
			if err := rows.Scan(&e.ID, &e.JobID, &e.Event, &e.Detail, &e.CreatedAt); err == nil {
				events = append(events, e)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"job":    j,
		"events": events,
	})
}

// RetryJob lets a user manually re-queue a failed or dead-lettered job.
// This is deliberately separate from the worker's automatic retry logic:
// automatic retries are bounded by max_attempts, this endpoint is an
// explicit human override.
func (h *Handler) RetryJob(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserIDFromContext(r.Context())
	jobID := chi.URLParam(r, "id")
	if _, err := uuid.Parse(jobID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid job id")
		return
	}

	var status models.JobStatus
	err := h.DB.QueryRow(r.Context(),
		`SELECT status FROM jobs WHERE id = $1 AND user_id = $2`, jobID, userID,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch job")
		return
	}

	if status != models.JobStatusFailed && status != models.JobStatusDeadLetter {
		writeError(w, http.StatusConflict, "only failed or dead-lettered jobs can be retried")
		return
	}

	_, err = h.DB.Exec(r.Context(), `
		UPDATE jobs SET status = 'pending', attempts = 0, error_message = NULL,
		                next_retry_at = NULL, updated_at = now()
		WHERE id = $1`, jobID)
	if err != nil {
		h.Logger.Error("retry_job_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to retry job")
		return
	}

	if err := h.Queue.Enqueue(r.Context(), jobID, true); err != nil {
		h.Logger.Error("re_enqueue_failed", "job_id", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, "job reset but failed to re-enqueue")
		return
	}

	h.recordEvent(r.Context(), jobID, "manual_retry", "requeued by user")
	writeJSON(w, http.StatusOK, map[string]string{"status": "requeued"})
}

func (h *Handler) recordEvent(ctx context.Context, jobID, event, detail string) {
	_, err := h.DB.Exec(ctx,
		`INSERT INTO job_events (job_id, event, detail) VALUES ($1, $2, $3)`,
		jobID, event, detail)
	if err != nil {
		h.Logger.Warn("record_event_failed", "job_id", jobID, "event", event, "error", err)
	}
}
