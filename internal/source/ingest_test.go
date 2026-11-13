package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
	"github.com/giakiet05/obsidian-flashcard-server/internal/token"
)

const vaultID = "11111111-2222-3333-4444-555555555555"

// ingestEnv is a running ingest API backed by a fresh schema.
type ingestEnv struct {
	t     *testing.T
	pool  *pgxpool.Pool
	mux   *http.ServeMux
	token string
}

// newIngestEnv wires the handlers like main does, with a real token.
func newIngestEnv(t *testing.T) *ingestEnv {
	pool := dbtest.NewMigratedPool(t)
	tokens := token.NewPGStore(pool)
	plain := token.Generate()
	if _, err := tokens.Create(context.Background(), "test", token.Hash(plain)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	decks := deck.NewPGStore(pool)
	NewHandler(NewPGStore(pool), settings.NewPGStore(pool), decks).Register(mux, token.RequireToken(tokens))
	return &ingestEnv{t: t, pool: pool, mux: mux, token: plain}
}

// do performs an authenticated JSON request and decodes the response into out (if non-nil).
func (e *ingestEnv) do(method, path string, body any, wantCode int, out any) {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, &buf)
	r.Header.Set("Authorization", "Bearer "+e.token)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	if rec.Code != wantCode {
		e.t.Fatalf("%s %s: status %d, want %d: %s", method, path, rec.Code, wantCode, rec.Body)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			e.t.Fatalf("decode %s: %v", path, err)
		}
	}
}

// deckState reads needs_sync and the membership statuses of a deck.
func (e *ingestEnv) deckState(deckID string) (bool, map[string]string) {
	e.t.Helper()
	ctx := context.Background()
	var needs bool
	if err := e.pool.QueryRow(ctx, `SELECT needs_sync FROM decks WHERE id = $1`, deckID).Scan(&needs); err != nil {
		e.t.Fatal(err)
	}
	rows, err := e.pool.Query(ctx, `SELECT n.path, dn.status FROM deck_notes dn JOIN notes n ON n.id = dn.note_id WHERE dn.deck_id = $1`, deckID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	st := map[string]string{}
	for rows.Next() {
		var p, s string
		if err := rows.Scan(&p, &s); err != nil {
			e.t.Fatal(err)
		}
		st[p] = s
	}
	return needs, st
}

// hexSum returns the hex sha256 of s.
func hexSum(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestIngestFlow(t *testing.T) {
	e := newIngestEnv(t)
	ctx := context.Background()

	var d struct{ ID string }
	e.do("POST", "/api/ingest/decks", map[string]any{"name": "Go"}, 201, &d)
	e.do("POST", "/api/ingest/sources", map[string]any{
		"vault": vaultID, "vault_name": "Brain", "deck_id": d.ID, "path": "go", "kind": "folder", "exclude": []string{"drafts/"},
	}, 201, nil)
	e.do("POST", "/api/ingest/sources", map[string]any{
		"vault": vaultID, "deck_id": d.ID, "path": "go", "kind": "folder",
	}, 409, nil)

	var rules rulesResponse
	e.do("GET", "/api/ingest/sources?vault="+vaultID, nil, 200, &rules)
	if len(rules.Sources) != 1 || rules.Sources[0].VaultName != "Brain" || len(rules.Excludes) == 0 {
		t.Fatalf("rules: %+v", rules)
	}

	// Upload: tracked note, untracked note, excluded note, bad hash.
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "go/a.md", "sha256": hexSum("A"), "content": "A"}, 200, nil)
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "py/b.md", "content": "B"}, 422, nil)
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "go/drafts/c.md", "content": "C"}, 422, nil)
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "go/x.md", "sha256": hexSum("nope"), "content": "X"}, 400, nil)

	needs, st := e.deckState(d.ID)
	if !needs || st["go/a.md"] != "new" || len(st) != 1 {
		t.Fatalf("after upload: needs=%v st=%v", needs, st)
	}

	// Simulate a finished sync, then re-upload the same content: unchanged, deck clean.
	if _, err := e.pool.Exec(ctx, `UPDATE deck_notes SET status = 'unchanged', last_generated_sha256 = $1`, mustHex(hexSum("A"))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE decks SET needs_sync = false`); err != nil {
		t.Fatal(err)
	}
	var res UpsertResult
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "go/a.md", "content": "A"}, 200, &res)
	if needs, st = e.deckState(d.ID); needs || st["go/a.md"] != "unchanged" || res.Changed {
		t.Fatalf("same content: needs=%v st=%v res=%+v", needs, st, res)
	}

	// Edit -> changed.
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "go/a.md", "content": "A2"}, 200, nil)
	if needs, st = e.deckState(d.ID); !needs || st["go/a.md"] != "changed" {
		t.Fatalf("after edit: needs=%v st=%v", needs, st)
	}

	// Rename inside the folder keeps the note (same ID).
	var before, after string
	if err := e.pool.QueryRow(ctx, `SELECT id FROM notes WHERE path = 'go/a.md'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	e.do("POST", "/api/ingest/files/rename", map[string]any{"vault": vaultID, "old_path": "go/a.md", "new_path": "go/sub/a.md"}, 204, nil)
	if err := e.pool.QueryRow(ctx, `SELECT id FROM notes WHERE path = 'go/sub/a.md' AND deleted_at IS NULL`).Scan(&after); err != nil || after != before {
		t.Fatalf("rename lost identity: before=%s after=%s err=%v", before, after, err)
	}

	// Rename out of the tracked folder: membership becomes deleted.
	e.do("POST", "/api/ingest/files/rename", map[string]any{"vault": vaultID, "old_path": "go/sub/a.md", "new_path": "archive/a.md"}, 204, nil)
	if _, st = e.deckState(d.ID); st["archive/a.md"] != "deleted" {
		t.Fatalf("moved out: %v", st)
	}
	e.do("POST", "/api/ingest/files/rename", map[string]any{"vault": vaultID, "old_path": "archive/a.md", "new_path": "go/a.md"}, 204, nil)

	// Reconcile: a.md moved while Obsidian was closed (same hash), n.md is new.
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "go/gone.md", "content": "G"}, 200, nil)
	var plan ReconcilePlan
	e.do("POST", "/api/ingest/reconcile", map[string]any{"vault": vaultID, "hashes": map[string]string{
		"go/moved.md": hexSum("A2"),
		"go/n.md":     hexSum("N"),
	}}, 200, &plan)
	if len(plan.Renames) != 1 || plan.Renames[0].To != "go/moved.md" || len(plan.Need) != 1 || plan.Need[0] != "go/n.md" ||
		len(plan.Gone) != 1 || plan.Gone[0] != "go/gone.md" {
		t.Fatalf("plan: %+v", plan)
	}
	if err := e.pool.QueryRow(ctx, `SELECT id FROM notes WHERE path = 'go/moved.md' AND deleted_at IS NULL`).Scan(&after); err != nil || after != before {
		t.Fatalf("reconcile rename lost identity: %v", err)
	}
	if _, st = e.deckState(d.ID); st["go/gone.md"] != "deleted" {
		t.Fatalf("gone note not marked deleted: %v", st)
	}

	// Delete, then re-create at the same path revives the same note.
	e.do("POST", "/api/ingest/files/delete", map[string]any{"vault": vaultID, "path": "go/moved.md"}, 204, nil)
	e.do("POST", "/api/ingest/files/delete", map[string]any{"vault": vaultID, "path": "go/moved.md"}, 404, nil)
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "go/moved.md", "content": "A3"}, 200, &res)
	if res.NoteID != before {
		t.Fatalf("recreated note should be revived: %s != %s", res.NoteID, before)
	}
}

func TestRemoveSourceDetachesNotes(t *testing.T) {
	e := newIngestEnv(t)
	var d struct{ ID string }
	e.do("POST", "/api/ingest/decks", map[string]any{"name": "Py"}, 201, &d)
	var src Source
	e.do("POST", "/api/ingest/sources", map[string]any{"vault": vaultID, "deck_id": d.ID, "path": "py/a.md", "kind": "file"}, 201, &src)
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "py/a.md", "content": "x"}, 200, nil)

	e.do("DELETE", "/api/sources/"+src.ID, nil, 204, nil)
	if _, st := e.deckState(d.ID); st["py/a.md"] != "deleted" {
		t.Fatalf("membership after removing source: %v", st)
	}
	e.do("DELETE", "/api/sources/"+src.ID, nil, 404, nil)
}

func TestAddSourceLinksExistingNotes(t *testing.T) {
	e := newIngestEnv(t)
	var d1, d2 struct{ ID string }
	e.do("POST", "/api/ingest/decks", map[string]any{"name": "All"}, 201, &d1)
	e.do("POST", "/api/ingest/decks", map[string]any{"name": "Later"}, 201, &d2)
	e.do("POST", "/api/ingest/sources", map[string]any{"vault": vaultID, "deck_id": d1.ID, "path": "", "kind": "folder"}, 201, nil)
	e.do("PUT", "/api/ingest/files", map[string]any{"vault": vaultID, "path": "k/a.md", "content": "x"}, 200, nil)

	// A deck created later picks up the already-stored note without re-upload.
	e.do("POST", "/api/ingest/sources", map[string]any{"vault": vaultID, "deck_id": d2.ID, "path": "k", "kind": "folder"}, 201, nil)
	if needs, st := e.deckState(d2.ID); !needs || st["k/a.md"] != "new" {
		t.Fatalf("existing note not linked: needs=%v st=%v", needs, st)
	}
}

func TestIngestRequiresToken(t *testing.T) {
	e := newIngestEnv(t)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/ingest/sources?vault="+vaultID, nil))
	if rec.Code != 401 {
		t.Fatalf("status = %d", rec.Code)
	}
}

// mustHex decodes a hex string or panics (test helper).
func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}
