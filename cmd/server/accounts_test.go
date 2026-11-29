package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/auth"
	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/export"
	"github.com/giakiet05/obsidian-flashcard-server/internal/generation"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
	"github.com/giakiet05/obsidian-flashcard-server/internal/review"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
	"github.com/giakiet05/obsidian-flashcard-server/internal/source"
	"github.com/giakiet05/obsidian-flashcard-server/internal/token"
)

// ownerProvider records effective generation preferences to detect lost worker identity.
type ownerProvider struct {
	llm.Fake
	mu       sync.Mutex
	language string
}

// Generate records the owner's language before returning deterministic generated cards.
func (p *ownerProvider) Generate(ctx context.Context, r llm.Request) (llm.Result, error) {
	p.mu.Lock()
	p.language = r.Options.Language
	p.mu.Unlock()
	return p.Fake.Generate(ctx, r)
}

// TestAccountIsolation exercises real HTTP modules, credentials, stores, and SQL joins.
func TestAccountIsolation(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	ids := []string{"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"}
	emails := []string{"a@example.com", "b@example.com"}
	decks := deck.NewPGStore(pool)
	sources := source.NewPGStore(pool)
	cards := card.NewPGStore(pool)
	st := settings.NewPGStore(pool)
	tokens := token.NewPGStore(pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := &ownerProvider{}
	gen := generation.NewService(pool, st, client, log, generation.Config{Workers: 1})
	workerCtx, cancel := context.WithCancel(ctx)
	if err := gen.Start(workerCtx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); gen.Wait() })
	var ds [2]deck.Deck
	var cs [2]card.Card
	var vaults = [2]string{"11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"}
	var noteIDs, sourceIDs, jobIDs, plainTokens, tokenIDs [2]string
	for i, id := range ids {
		if _, err := pool.Exec(ctx, `INSERT INTO users(id,google_sub,email,name)VALUES($1,$2,$3,$3)`, id, "google-"+id, emails[i]); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte("session-" + id))
		if _, err := pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,csrf_token,expires_at)VALUES($1,$2,'csrf',now()+interval '1 day')`, sum[:], id); err != nil {
			t.Fatal(err)
		}
		own := account.WithID(ctx, id)
		var err error
		ds[i], err = decks.Create(own, deck.Input{Name: "Same deck name"})
		if err != nil {
			t.Fatal(err)
		}
		if err := sources.EnsureVault(own, vaults[i], "Same vault name"); err != nil {
			t.Fatal(err)
		}
		src, err := sources.AddSource(own, source.Source{DeckID: ds[i].ID, VaultID: vaults[i], Kind: source.KindFolder, Path: ""}, nil)
		if err != nil {
			t.Fatal(err)
		}
		sourceIDs[i] = src.ID
		content := "private note " + emails[i] + "\nA buffered channel lets a sender proceed until its buffer fills. Receivers can read queued values independently of the sender."
		sum = sha256.Sum256([]byte(content))
		note, err := sources.UpsertNote(own, vaults[i], "same.md", sum[:], content, nil)
		if err != nil {
			t.Fatal(err)
		}
		noteIDs[i] = note.NoteID
		cs[i], err = cards.Create(own, ds[i].ID, card.Input{Type: settings.CardBasic, Front: emails[i], Back: "private answer"})
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO generation_jobs(deck_id,status)VALUES($1,'done')RETURNING id`, ds[i].ID).Scan(&jobIDs[i]); err != nil {
			t.Fatal(err)
		}
		plainTokens[i] = token.Generate()
		createdToken, err := tokens.Create(own, "plugin", token.Hash(plainTokens[i]))
		if err != nil {
			t.Fatal(err)
		}
		tokenIDs[i] = createdToken.ID
	}
	ah := auth.NewHandler(pool, nil, auth.Config{Origin: "http://localhost:8090", AllowedEmails: emails})
	sh := source.NewHandler(sources, st, decks)
	handler := newRouter(log, pool, fstest.MapFS{"index.html": {Data: []byte("app")}}, ah.Gate, ah, deck.NewHandler(decks), card.NewHandler(cards), settings.NewHandler(st), token.NewHandler(tokens), generation.NewHandler(gen), review.NewHandler(review.NewService(pool, st, llm.Fake{}, time.Now)), export.NewHandler(pool), moduleFunc(func(mux *http.ServeMux) { sh.Register(mux, token.RequireToken(tokens)); sh.RegisterVaults(mux) }))
	// request authenticates account A unless a plugin credential is supplied.
	request := func(method, path, body, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:8090")
		r.Header.Set("X-CSRF-Token", "csrf")
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		} else {
			r.AddCookie(&http.Cookie{Name: "ofs_session", Value: "session-" + ids[0]})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/decks/" + ds[1].ID, ""}, {"PUT", "/api/decks/" + ds[1].ID, `{"name":"stolen"}`}, {"DELETE", "/api/decks/" + ds[1].ID, ""},
		{"GET", "/api/decks/" + ds[1].ID + "/sources", ""}, {"GET", "/api/decks/" + ds[1].ID + "/notes", ""}, {"GET", "/api/notes/" + noteIDs[1], ""}, {"DELETE", "/api/sources/" + sourceIDs[1], ""},
		{"GET", "/api/cards/" + cs[1].ID, ""}, {"DELETE", "/api/cards/" + cs[1].ID, ""}, {"POST", "/api/cards/" + cs[1].ID + "/archive", ""}, {"POST", "/api/cards/" + cs[1].ID + "/unarchive", ""},
		{"POST", "/api/cards/" + cs[1].ID + "/regenerate", ""}, {"POST", "/api/review/" + cs[1].ID, `{"rating":3}`}, {"POST", "/api/review/" + cs[1].ID + "/grade", `{"answer":"x"}`},
		{"POST", "/api/decks/" + ds[1].ID + "/sync", ""}, {"POST", "/api/decks/" + ds[1].ID + "/drafts/approve", `{"ids":[]}`}, {"POST", "/api/decks/" + ds[1].ID + "/drafts/reject", `{"ids":[]}`},
		{"GET", "/api/jobs/" + jobIDs[1], ""},
		{"GET", "/api/decks/" + ds[1].ID + "/jobs", ""},
		{"GET", "/api/review/next?deck_id=" + ds[1].ID, ""},
		{"GET", "/api/stats?deck_id=" + ds[1].ID, ""},
		{"DELETE", "/api/tokens/" + tokenIDs[1], ""},
		{"PUT", "/api/cards/" + cs[1].ID, `{"type":"basic","front":"stolen","back":"answer"}`},
		{"POST", "/api/decks/" + ds[1].ID + "/cards", `{"type":"basic","front":"stolen","back":"answer"}`}, {"PATCH", "/api/vaults/" + vaults[1], `{"name":"stolen"}`},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := request(tc.method, tc.path, tc.body, "")
			if w.Code != 404 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
	for _, path := range []string{"/api/decks", "/api/cards", "/api/jobs", "/api/vaults", "/api/export", "/api/stats", "/api/review/next", "/api/tokens"} {
		t.Run("list"+path, func(t *testing.T) {
			w := request("GET", path, "", "")
			if w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if path == "/api/stats" {
				var stats struct {
					ActiveCards int `json:"active_cards"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &stats); err != nil || stats.ActiveCards != 1 {
					t.Fatalf("foreign statistics counted: %s", w.Body.String())
				}
			}
			if path == "/api/cards" {
				var page struct {
					Total int `json:"total"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 1 {
					t.Fatalf("foreign cards counted: %s", w.Body.String())
				}
			}
			if strings.Contains(w.Body.String(), ids[1]) || strings.Contains(w.Body.String(), emails[1]) || strings.Contains(w.Body.String(), ds[1].ID) {
				t.Fatalf("foreign account leaked: %s", w.Body.String())
			}
		})
	}
	if w := request("GET", "/api/decks", "", plainTokens[0]); w.Code != 401 {
		t.Fatal("plugin token authenticated browser API")
	}
	w := request("GET", "/api/ingest/decks", "", plainTokens[0])
	if w.Code != 200 || strings.Contains(w.Body.String(), ds[1].ID) {
		t.Fatal(w.Body.String())
	}
	for _, body := range []string{
		`{"vault":"` + vaults[1] + `","vault_name":"stolen","deck_id":"` + ds[0].ID + `","path":"","kind":"folder","exclude":[]}`,
		`{"vault":"` + vaults[0] + `","vault_name":"mine","deck_id":"` + ds[1].ID + `","path":"","kind":"folder","exclude":[]}`,
	} {
		if w := request("POST", "/api/ingest/sources", body, plainTokens[0]); w.Code != 404 {
			t.Fatalf("cross-account source accepted: %d %s", w.Code, w.Body.String())
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO deck_sources(deck_id,vault_id,path,kind)VALUES($1,$2,'foreign','folder')`, ds[0].ID, vaults[1]); err == nil {
		t.Fatal("database allowed mismatched ownership")
	}
	if w := request("PATCH", "/api/vaults/"+vaults[0], `{"name":"Readable vault"}`, ""); w.Code != 204 {
		t.Fatal(w.Body.String())
	}
	if err := sources.EnsureVault(account.WithID(ctx, ids[0]), vaults[0], "Old device name"); err != nil {
		t.Fatal(err)
	}
	vs, err := sources.ListVaults(account.WithID(ctx, ids[0]))
	if err != nil || len(vs) != 1 || vs[0].Name != "Readable vault" {
		t.Fatalf("display name did not persist: %+v %v", vs, err)
	}
	prefs := settings.Defaults()
	prefs.Generation.Language = "vi"
	if err := st.Put(account.WithID(ctx, ids[0]), prefs); err != nil {
		t.Fatal(err)
	}
	other, err := st.Get(account.WithID(ctx, ids[1]))
	if err != nil || other.Generation.Language != "source" {
		t.Fatal("preferences crossed accounts")
	}
	// Worker must use the queued deck owner's preferences, rather than legacy defaults.
	job, _, err := gen.Sync(account.WithID(ctx, ids[0]), ds[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		j, err := gen.GetJob(account.WithID(ctx, ids[0]), job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if j.Status == "done" {
			break
		}
		if j.Status == "failed" || time.Now().After(deadline) {
			t.Fatalf("worker failed: %+v", j)
		}
		time.Sleep(10 * time.Millisecond)
	}
	client.mu.Lock()
	language := client.language
	client.mu.Unlock()
	if language != "vi" {
		t.Fatalf("worker used wrong account preferences: %q", language)
	}
	// Validate export JSON structurally as well as checking for leaked strings.
	backup := request("GET", "/api/export", "", "")
	var data struct{ Tables map[string]json.RawMessage }
	if err := json.NewDecoder(bytes.NewReader(backup.Body.Bytes())).Decode(&data); err != nil {
		t.Fatal(err)
	}
	if _, ok := data.Tables["sessions"]; ok {
		t.Fatal("session credentials exported")
	}
}
