package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"taskflow/api/internal/config"
	"taskflow/api/internal/queue"
)

type Handler struct {
	DB     *pgxpool.Pool
	Queue  *queue.Queue
	Cfg    config.Config
	Logger *slog.Logger
}

func New(db *pgxpool.Pool, q *queue.Queue, cfg config.Config, logger *slog.Logger) *Handler {
	return &Handler{DB: db, Queue: q, Cfg: cfg, Logger: logger}
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// Healthz is a liveness probe: "is the process able to serve requests at
// all". It must never depend on external systems, or a database blip will
// take down the whole pod's liveness check and cause unnecessary restarts.
func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Readyz is a readiness probe: "is the process ready to accept traffic".
// Unlike liveness, this *should* check dependencies -- a pod that can't
// reach Postgres or Redis should be taken out of the Service's endpoints
// until it recovers.
func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	checks := map[string]string{}
	healthy := true

	if err := h.DB.Ping(ctx); err != nil {
		checks["database"] = "unreachable: " + err.Error()
		healthy = false
	} else {
		checks["database"] = "ok"
	}

	if err := h.Queue.Ping(ctx); err != nil {
		checks["redis"] = "unreachable: " + err.Error()
		healthy = false
	} else {
		checks["redis"] = "ok"
	}

	status := http.StatusOK
	if !healthy {
		status = http.StatusServiceUnavailable
	}

	writeJSON(w, status, map[string]interface{}{
		"status": map[bool]string{true: "ready", false: "not ready"}[healthy],
		"checks": checks,
	})
}
