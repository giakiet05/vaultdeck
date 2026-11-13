package export

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
)

func TestExport(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	d, err := deck.NewPGStore(pool).Create(ctx, deck.Input{Name: "Backup me"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := card.NewPGStore(pool).Create(ctx, d.ID, card.Input{Type: "basic", Front: "Q", Back: "A"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tokens (name, token_hash) VALUES ('secret', '\\x00')`); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	NewHandler(pool).Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/export", nil))
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("status=%d headers=%v", rec.Code, rec.Header())
	}
	var body struct {
		Format string
		Tables map[string][]map[string]any
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Format != "ofs-backup" || len(body.Tables["decks"]) != 1 || len(body.Tables["cards"]) != 1 || len(body.Tables["review_logs"]) != 0 {
		t.Fatalf("unexpected backup: %s", rec.Body)
	}
	if _, ok := body.Tables["tokens"]; ok || strings.Contains(rec.Body.String(), "secret") {
		t.Fatal("tokens must never be exported")
	}
}
