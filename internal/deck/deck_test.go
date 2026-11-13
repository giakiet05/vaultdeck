package deck

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

func TestInputNormalize(t *testing.T) {
	in := Input{Name: "  Go  ", Description: " concurrency "}
	if err := in.Normalize(); err != nil || in.Name != "Go" || in.Description != "concurrency" {
		t.Fatalf("got %+v err=%v", in, err)
	}
	if err := (&Input{Name: "   "}).Normalize(); err == nil {
		t.Fatal("blank name accepted")
	}
	bad := "huge"
	if err := (&Input{Name: "x", Options: optsWithDensity(bad)}).Normalize(); err == nil {
		t.Fatal("invalid options accepted")
	}
}

func TestHandler_CRUD(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	mux := http.NewServeMux()
	NewHandler(NewPGStore(pool)).Register(mux)

	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return rec
	}

	rec := do("POST", "/api/decks", `{"name":"Go","description":"","options":{"language":"en"}}`)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var d Deck
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Options.Language == nil || *d.Options.Language != "en" {
		t.Fatalf("options not stored: %+v", d.Options)
	}

	if rec := do("POST", "/api/decks", `{"name":"go"}`); rec.Code != 409 {
		t.Fatalf("duplicate name (case-insensitive) should conflict: %d", rec.Code)
	}
	if rec := do("PUT", "/api/decks/"+d.ID, `{"name":"Golang"}`); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/decks", ""); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("Golang")) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/decks/not-a-uuid", ""); rec.Code != 404 {
		t.Fatalf("bad id: %d", rec.Code)
	}
	if rec := do("DELETE", "/api/decks/"+d.ID, ""); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if _, err := NewPGStore(pool).Get(context.Background(), d.ID); err != ErrNotFound {
		t.Fatalf("deck still exists: %v", err)
	}
}

// optsWithDensity builds overrides with only Density set.
func optsWithDensity(d string) settings.DeckOverrides { return settings.DeckOverrides{Density: &d} }
