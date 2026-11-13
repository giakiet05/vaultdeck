// Package health exposes the liveness/readiness endpoint.
package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Pinger is anything that can check a dependency is reachable (pgxpool.Pool satisfies it).
type Pinger interface {
	Ping(ctx context.Context) error
}

// response is the JSON body of GET /api/health.
type response struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

// Handler reports 200 when the database answers a ping within 2 s, otherwise 503.
//
// @param db the database to check.
// @returns the HTTP handler.
func Handler(db Pinger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			slog.WarnContext(r.Context(), "health check: database unreachable",
				"request_id", httpx.RequestID(r.Context()), "error", err)
			httpx.WriteJSON(w, r, http.StatusServiceUnavailable, response{Status: "degraded", Database: "unreachable"})
			return
		}
		httpx.WriteJSON(w, r, http.StatusOK, response{Status: "ok", Database: "ok"})
	})
}
