package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"learninggo/internal/delivery/http/responses"
	"learninggo/internal/shared/logger"
)

// readinessTimeout bounds the dependency checks of the readiness probe.
const readinessTimeout = 2 * time.Second

// Pinger checks that a dependency is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler serves orchestrator probes. Responses carry only a status:
// dependency errors are logged, never returned, so the endpoints reveal
// nothing about the infrastructure.
type HealthHandler struct {
	db Pinger
}

// NewHealthHandler returns a HealthHandler.
func NewHealthHandler(db Pinger) *HealthHandler {
	return &HealthHandler{db: db}
}

type healthStatus struct {
	Status string `json:"status"`
}

// Live handles GET /health/live: the process is up and serving HTTP.
// It checks no dependency, so a database outage does not get the process
// restarted in a loop.
func (h *HealthHandler) Live(w http.ResponseWriter, r *http.Request) {
	responses.JSON(w, r, http.StatusOK, healthStatus{Status: "ok"})
}

// Ready handles GET /health/ready: the instance can serve traffic, which
// requires a reachable database.
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()

	if err := h.db.Ping(ctx); err != nil {
		logger.FromContext(r.Context()).WarnContext(r.Context(), "readiness check failed", slog.Any("error", err))
		responses.JSON(w, r, http.StatusServiceUnavailable, healthStatus{Status: "unavailable"})
		return
	}
	responses.JSON(w, r, http.StatusOK, healthStatus{Status: "ok"})
}
