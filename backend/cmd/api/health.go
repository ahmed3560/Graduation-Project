package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/ahmed3560/Graduation-Project/backend/internal/httpx"
)

// readyTimeout is how long /readyz waits for the database before answering 503.
const readyTimeout = 2 * time.Second

// pinger is the one method /readyz needs from the pool, so tests can pass a fake.
type pinger interface {
	Ping(ctx context.Context) error
}

// healthz says the process is up. It never touches the database, so a database
// outage does not get the container restarted.
func healthz(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz says whether the API can serve requests right now: 200 when the database
// answers a ping within readyTimeout, 503 otherwise.
func readyz(db pinger, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			logger.WarnContext(r.Context(), "readiness check failed",
				"err", err, "request_id", httpx.RequestIDFrom(r.Context()))
			httpx.WriteError(w, http.StatusServiceUnavailable, "db_unavailable", "database is not reachable")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
