package handlers

import (
	"net/http"
	"time"

	"taskflow/api/internal/models"
)

// Stats powers the dashboard's summary cards. It is intentionally a
// handful of simple aggregate queries rather than a pre-computed
// materialized view -- at this project's scale that's the right trade-off,
// and knowing when to stop optimizing is itself a production skill.
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats := models.Stats{
		CountByStatus: map[string]int64{},
		CountByType:   map[string]int64{},
	}

	if err := h.DB.QueryRow(ctx, `SELECT count(*) FROM jobs`).Scan(&stats.TotalJobs); err != nil {
		h.Logger.Error("stats_total_failed", "error", err)
	}

	rows, err := h.DB.Query(ctx, `SELECT status, count(*) FROM jobs GROUP BY status`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var status string
			var count int64
			if rows.Scan(&status, &count) == nil {
				stats.CountByStatus[status] = count
			}
		}
	}

	rows2, err := h.DB.Query(ctx, `SELECT type, count(*) FROM jobs GROUP BY type`)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var jobType string
			var count int64
			if rows2.Scan(&jobType, &count) == nil {
				stats.CountByType[jobType] = count
			}
		}
	}

	_ = h.DB.QueryRow(ctx, `
		SELECT COALESCE(AVG(EXTRACT(EPOCH FROM (finished_at - started_at)) * 1000), 0)
		FROM jobs WHERE finished_at IS NOT NULL AND started_at IS NOT NULL
	`).Scan(&stats.AvgDurationMS)

	_ = h.DB.QueryRow(ctx, `
		SELECT count(*) FROM jobs WHERE created_at > now() - interval '24 hours'
	`).Scan(&stats.JobsLast24h)

	_ = h.DB.QueryRow(ctx, `
		SELECT count(*) FROM workers WHERE last_heartbeat > now() - interval '30 seconds'
	`).Scan(&stats.ActiveWorkers)

	writeJSON(w, http.StatusOK, stats)
}

// ListWorkers surfaces the worker fleet's heartbeat table so you can see,
// from the API, which workers are alive and how much work each has done.
// This becomes important once you have more than one worker replica.
func (h *Handler) ListWorkers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `
		SELECT id, hostname, status, jobs_processed, jobs_failed, last_heartbeat, started_at
		FROM workers ORDER BY last_heartbeat DESC`)
	if err != nil {
		h.Logger.Error("list_workers_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to list workers")
		return
	}
	defer rows.Close()

	workers := []models.Worker{}
	for rows.Next() {
		var wk models.Worker
		if err := rows.Scan(&wk.ID, &wk.Hostname, &wk.Status, &wk.JobsProcessed,
			&wk.JobsFailed, &wk.LastHeartbeat, &wk.StartedAt); err == nil {
			if time.Since(wk.LastHeartbeat) > 30*time.Second {
				wk.Status = "offline"
			}
			workers = append(workers, wk)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"workers": workers})
}
