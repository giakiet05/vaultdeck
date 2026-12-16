package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// decodeErr parses an error response body.
func decodeErr(t *testing.T, body []byte) errorBody {
	t.Helper()
	var eb errorBody
	if err := json.Unmarshal(body, &eb); err != nil {
		t.Fatalf("error body is not JSON: %v (%q)", err, body)
	}
	return eb
}

func TestDecodeJSON(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	tests := []struct {
		name     string
		body     string
		max      int64
		wantCode string
		wantStat int
	}{
		{name: "ok", body: `{"name":"go"}`},
		{name: "empty", body: ``, wantCode: "empty_body", wantStat: 400},
		{name: "unknown field", body: `{"nope":1}`, wantCode: "invalid_json", wantStat: 400},
		{name: "trailing object", body: `{"name":"a"}{"name":"b"}`, wantCode: "invalid_json", wantStat: 400},
		{name: "too large", body: `{"name":"` + strings.Repeat("x", 100) + `"}`, max: 16, wantCode: "body_too_large", wantStat: 413},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			var p payload
			err := DecodeJSON(httptest.NewRecorder(), r, &p, tc.max)
			if tc.wantCode == "" {
				if err != nil || p.Name != "go" {
					t.Fatalf("got err=%v name=%q", err, p.Name)
				}
				return
			}
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.Code != tc.wantCode || apiErr.Status != tc.wantStat {
				t.Fatalf("got %v, want code %s status %d", err, tc.wantCode, tc.wantStat)
			}
		})
	}
}

func TestWriteError_HidesInternalDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), errors.New("db password leaked"))
	if rec.Code != 500 {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("internal error leaked: %s", rec.Body)
	}
	if eb := decodeErr(t, rec.Body.Bytes()); eb.Error.Code != "internal_error" {
		t.Fatalf("code = %q", eb.Error.Code)
	}
}

func TestWriteError_APIErrorKeepsStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), NotFound("deck_not_found", "deck not found"))
	eb := decodeErr(t, rec.Body.Bytes())
	if rec.Code != 404 || eb.Error.Code != "deck_not_found" || eb.Error.Message != "deck not found" {
		t.Fatalf("got %d %+v", rec.Code, eb)
	}
}

func TestWithRequestID(t *testing.T) {
	var seen string
	h := WithRequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestID(r.Context())
	}))

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set(RequestIDHeader, "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if seen != "abc-123" || rec.Header().Get(RequestIDHeader) != "abc-123" {
		t.Fatalf("valid incoming ID not reused: ctx=%q header=%q", seen, rec.Header().Get(RequestIDHeader))
	}

	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set(RequestIDHeader, "bad id\nwith newline")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if seen == "" || strings.ContainsAny(seen, " \n") {
		t.Fatalf("invalid incoming ID should be replaced, got %q", seen)
	}
}

func TestRecover_ConvertsPanicTo500(t *testing.T) {
	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }), WithRequestID, Recover)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 500 {
		t.Fatalf("status = %d", rec.Code)
	}
	if eb := decodeErr(t, rec.Body.Bytes()); eb.Error.RequestID == "" {
		t.Fatal("expected request_id in error body")
	}
}

func TestAccessLog_RecordsStatus(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}), WithRequestID, AccessLog(log))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/decks", nil))

	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("log not JSON: %v", err)
	}
	if rec["status"] != float64(418) || rec["path"] != "/api/decks" || rec["request_id"] == "" {
		t.Fatalf("unexpected log record: %v", rec)
	}
}

func TestSPA(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
		"manifest.json": {Data: []byte("{}")},
	}
	h := SPA(fsys)
	tests := []struct {
		path      string
		wantCode  int
		wantBody  string
		wantCache string
	}{
		{"/", 200, "app", "no-cache"},
		{"/decks/123", 200, "app", "no-cache"},
		{"/assets/app.js", 200, "console", "public, max-age=31536000, immutable"},
		{"/manifest.json", 200, "{}", ""},
		{"/missing.js", 404, "", ""},
		{"/../../etc/passwd", 200, "app", "no-cache"},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("got %d %q", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.wantCache {
				t.Fatalf("Cache-Control = %q, want %q", got, tc.wantCache)
			}
		})
	}
}

func TestSPA_NotBuilt(t *testing.T) {
	rec := httptest.NewRecorder()
	SPA(fstest.MapFS{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
}
