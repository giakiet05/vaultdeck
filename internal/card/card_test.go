package card

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
)

// intPtr returns &v.
func intPtr(v int) *int { return &v }

func TestInputNormalize(t *testing.T) {
	tests := []struct {
		name string
		in   Input
		ok   bool
	}{
		{"basic", Input{Type: "basic", Front: "Q", Back: "A"}, true},
		{"basic no back", Input{Type: "basic", Front: "Q"}, false},
		{"cloze", Input{Type: "cloze", Front: "Go has {{goroutines}}"}, true},
		{"cloze no deletion", Input{Type: "cloze", Front: "nothing"}, false},
		{"mcq", Input{Type: "mcq", Front: "Q", Data: Data{Options: []string{"a", "b"}, AnswerIndex: intPtr(1)}}, true},
		{"mcq bad index", Input{Type: "mcq", Front: "Q", Data: Data{Options: []string{"a", "b"}, AnswerIndex: intPtr(2)}}, false},
		{"unknown type", Input{Type: "essay", Front: "Q", Back: "A"}, false},
		{"challenge", Input{Type: "challenge", Front: "Why?", Back: "Because", Data: Data{Rubric: []string{"a", " b "}}}, true},
		{"challenge no reference", Input{Type: "challenge", Front: "Why?", Data: Data{Rubric: []string{"a", "b"}}}, false},
		{"challenge one point", Input{Type: "challenge", Front: "Why?", Back: "Because", Data: Data{Rubric: []string{"a", "  "}}}, false},
		{"challenge too many points", Input{Type: "challenge", Front: "Why?", Back: "B", Data: Data{Rubric: []string{"1", "2", "3", "4", "5", "6", "7"}}}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.in.Normalize(); (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestHandler_ManualCardsAndSearch(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	d, err := deck.NewPGStore(pool).Create(context.Background(), deck.Input{Name: "Manual"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandler(NewPGStore(pool)).Register(mux)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return rec
	}

	rec := do("POST", "/api/decks/"+d.ID+"/cards", `{"type":"basic","front":"What is a mutex?","back":"A mutual exclusion lock","tags":["go"]}`)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var c Card
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusActive || c.Schedule.State != 0 {
		t.Fatalf("manual card should be active and new: %+v", c)
	}

	rec = do("GET", "/api/cards?deck_id="+d.ID+"&q=mutex", "")
	var page Page
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || page.Total != 1 {
		t.Fatalf("search: %s", rec.Body)
	}
	if rec := do("GET", "/api/cards?q=semaphore", ""); !bytes.Contains(rec.Body.Bytes(), []byte(`"total":0`)) {
		t.Fatalf("search miss: %s", rec.Body)
	}

	if rec := do("PUT", "/api/cards/"+c.ID, `{"type":"basic","front":"What is sync.Mutex?","back":"A lock"}`); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/cards/"+c.ID+"/archive", ""); rec.Code != 204 {
		t.Fatalf("archive: %d", rec.Code)
	}
	if rec := do("GET", "/api/cards?deck_id="+d.ID, ""); !bytes.Contains(rec.Body.Bytes(), []byte(`"total":0`)) {
		t.Fatalf("archived cards are hidden by default: %s", rec.Body)
	}
	if rec := do("DELETE", "/api/cards/"+c.ID, ""); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do("GET", "/api/cards/"+c.ID, ""); rec.Code != 404 {
		t.Fatalf("get deleted: %d", rec.Code)
	}
	if rec := do("POST", "/api/decks/"+d.ID+"/drafts/approve", ""); rec.Code != 200 {
		t.Fatalf("approve with empty body: %d %s", rec.Code, rec.Body)
	}
}

func TestInputNormalizeRubric(t *testing.T) {
	ch := Input{Type: "challenge", Front: "Why?", Back: "Because", Data: Data{Rubric: []string{" a ", "", "b"}}}
	if err := ch.Normalize(); err != nil {
		t.Fatal(err)
	}
	if len(ch.Data.Rubric) != 2 || ch.Data.Rubric[0] != "a" || ch.Data.Rubric[1] != "b" {
		t.Fatalf("rubric not cleaned: %q", ch.Data.Rubric)
	}
	basic := Input{Type: "basic", Front: "Q", Back: "A", Data: Data{Rubric: []string{"x", "y"}}}
	if err := basic.Normalize(); err != nil {
		t.Fatal(err)
	}
	if basic.Data.Rubric != nil {
		t.Fatalf("non-challenge card kept a rubric: %q", basic.Data.Rubric)
	}
}
