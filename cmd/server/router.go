package main

import (
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/giakiet05/obsidian-flashcard-server/internal/health"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// newRouter wires every HTTP route and the global middleware stack.
//
// @param log access-log destination.
// @param db database used by the health check.
// @param webFS built web UI served for every non-API path.
// @returns the root handler.
func newRouter(log *slog.Logger, db health.Pinger, webFS fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/health", health.Handler(db))
	// Unknown API paths must return JSON 404s, never the SPA's index.html.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound("route_not_found", "no API route for "+r.Method+" "+r.URL.Path))
	})
	// Method-less on purpose: "GET /" would conflict with "/api/" in ServeMux; SPA rejects non-GET itself.
	mux.Handle("/", httpx.SPA(webFS))

	return httpx.Chain(mux, httpx.WithRequestID, httpx.AccessLog(log), httpx.Recover)
}
