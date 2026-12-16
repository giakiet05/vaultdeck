package main

import (
	"log/slog"
	"net/http"

	"github.com/giakiet05/vaultdeck/internal/health"
	"github.com/giakiet05/vaultdeck/internal/platform/httpx"
)

// module is a feature package that registers its own routes.
type module interface {
	Register(mux *http.ServeMux)
}

// newRouter wires every HTTP API route and the global middleware stack.
//
// @param log access-log destination.
// @param db database used by the health check.
// @param version release tag reported by GET /api/health.
// @param cors optional CORS middleware applied outside authentication so preflights succeed.
// @param gate optional API authentication boundary, applied inside logging and recovery.
// @param modules feature modules registering /api routes.
// @returns the root handler.
func newRouter(log *slog.Logger, db health.Pinger, version string, cors, gate httpx.Middleware, modules ...module) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/health", health.Handler(db, version))
	for _, m := range modules {
		m.Register(mux)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound("route_not_found", "no API route for "+r.Method+" "+r.URL.Path))
	})

	var handler http.Handler = mux
	if gate != nil {
		handler = gate(handler)
	}
	if cors != nil {
		handler = cors(handler)
	}
	return httpx.Chain(handler, httpx.WithRequestID, httpx.AccessLog(log), httpx.Recover)
}

// moduleFunc adapts a plain registration function to module.
type moduleFunc func(mux *http.ServeMux)

// Register implements module.
func (f moduleFunc) Register(mux *http.ServeMux) { f(mux) }
