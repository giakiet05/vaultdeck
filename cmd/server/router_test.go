package main

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// okPinger always reports a healthy database.
type okPinger struct{}

// Ping implements health.Pinger.
func (okPinger) Ping(context.Context) error { return nil }

func TestRouter(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := newRouter(log, okPinger{}, fstest.MapFS{"index.html": {Data: []byte("<html>ofs</html>")}}, nil)

	tests := []struct {
		method, path string
		wantCode     int
		wantBody     string
	}{
		{"GET", "/api/health", 200, `"status":"ok"`},
		{"GET", "/api/nope", 404, `"route_not_found"`},
		// Dev tools are not registered unless OFS_DEV_TOOLS is on.
		{"POST", "/api/dev/mock", 404, `"route_not_found"`},
		{"DELETE", "/api/dev/mock", 404, `"route_not_found"`},
		{"POST", "/api/health", 404, `"route_not_found"`},
		{"GET", "/", 200, "ofs"},
		{"GET", "/review", 200, "ofs"},
		{"POST", "/review", 405, `"method_not_allowed"`},
	}
	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
			if rec.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing X-Request-ID")
			}
		})
	}
}

func TestRun_FailsFastOnBadConfig(t *testing.T) {
	err := run(context.Background(), func(string) (string, bool) { return "", false }, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected config error, got %v", err)
	}
}
