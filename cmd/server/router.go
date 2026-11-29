package main

import (
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/giakiet05/obsidian-flashcard-server/internal/health"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// module is a feature package that registers its own routes.
type module interface {
	Register(mux *http.ServeMux)
}

// newRouter wires every HTTP route and the global middleware stack.
//
// @param log access-log destination.
// @param db database used by the health check.
// @param webFS built web UI served for every non-API path.
// @param gate optional API authentication boundary, applied inside logging and recovery.
// @param modules feature modules registering /api routes.
// @returns the root handler.
func newRouter(log *slog.Logger, db health.Pinger, webFS fs.FS, gate httpx.Middleware, modules ...module) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/health", health.Handler(db))
	for _, m := range modules {
		m.Register(mux)
	}
	// Unknown API paths must return JSON 404s, never the SPA's index.html.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound("route_not_found", "no API route for "+r.Method+" "+r.URL.Path))
	})
	// Method-less on purpose: "GET /" would conflict with "/api/" in ServeMux; SPA rejects non-GET itself.
	mux.Handle("/", httpx.SPA(webFS))

	var handler http.Handler = mux
	if gate != nil {
		handler = gate(handler)
	}
	return httpx.Chain(handler, httpx.WithRequestID, httpx.AccessLog(log), httpx.Recover)
}

// moduleFunc adapts a plain registration function to module.
type moduleFunc func(mux *http.ServeMux)

// Register implements module.
func (f moduleFunc) Register(mux *http.ServeMux) { f(mux) }
