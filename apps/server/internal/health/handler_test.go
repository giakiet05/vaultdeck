package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakePinger returns a fixed error from Ping.
type fakePinger struct{ err error }

// Ping implements Pinger.
func (f fakePinger) Ping(context.Context) error { return f.err }

func TestHandler(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{"healthy", nil, 200, `"status":"ok"`},
		{"db down", errors.New("connection refused"), 503, `"database":"unreachable"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			Handler(fakePinger{tc.err}, "v1.2.3").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
			if rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.wantBody) || !strings.Contains(rec.Body.String(), `"version":"v1.2.3"`) {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
}
