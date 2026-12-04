package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	appmw "taskflow/api/internal/middleware"
)

// NewRouter wires every route. Kept separate from main.go so tests can
// build a router against a test database without booting a real server.
func NewRouter(h *Handler) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(appmw.RequestLogger(h.Logger))
	r.Use(appmw.Recoverer(h.Logger))

	// Liveness/readiness are unauthenticated and un-prefixed by design --
	// kubelet probes should not need to know about API versioning.
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/register", h.Register)
		r.Post("/auth/login", h.Login)

		r.Group(func(r chi.Router) {
			r.Use(appmw.RequireAuth(h.Cfg.JWTSecret))

			r.Post("/jobs", h.CreateJob)
			r.Get("/jobs", h.ListJobs)
			r.Get("/jobs/{id}", h.GetJob)
			r.Post("/jobs/{id}/retry", h.RetryJob)

			r.Get("/stats", h.Stats)
			r.Get("/workers", h.ListWorkers)
		})
	})

	return r
}
