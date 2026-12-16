package httpx

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
)

// SPA serves a built single-page app from fsys. Existing files are served as-is;
// unknown extension-less paths fall back to index.html so client-side routes work.
// If index.html is missing (web UI not built yet) it answers 503.
//
// @param fsys file system rooted at the build output (the folder holding index.html).
// @returns the handler.
func SPA(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			WriteError(w, r, &Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed",
				Message: "static files only accept GET and HEAD"})
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "index.html" {
			serveIndex(w, r, fsys)
			return
		}

		if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				// Vite emits content-hashed file names under assets/, so they never change.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
			return
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			WriteError(w, r, err)
			return
		}

		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, r, fsys)
	})
}

// serveIndex writes index.html with no-cache so new deployments are picked up immediately.
func serveIndex(w http.ResponseWriter, r *http.Request, fsys fs.FS) {
	data, err := fs.ReadFile(fsys, "index.html")
	if errors.Is(err, fs.ErrNotExist) {
		WriteError(w, r, &Error{Status: http.StatusServiceUnavailable, Code: "web_not_built",
			Message: "web UI is not built; run the web build or use the Docker image"})
		return
	}
	if err != nil {
		WriteError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := w.Write(data); err != nil {
		// The client went away mid-response; nothing left to send, so just record it.
		slog.WarnContext(r.Context(), "failed to write index.html",
			"request_id", RequestID(r.Context()), "error", err)
	}
}
