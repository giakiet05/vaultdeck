package generation

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
	"github.com/giakiet05/obsidian-flashcard-server/internal/source"
)

const vault = "11111111-2222-3333-4444-555555555555"

// scripted is an LLM returning fixed cards (or an error) and recording requests.
type scripted struct {
	mu    sync.Mutex
	cards []llm.CardDraft
	err   error
	reqs  []llm.Request
}

// Generate implements llm.Client.
func (s *scripted) Generate(_ context.Context, req llm.Request) (llm.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, req)
	if s.err != nil {
		return llm.Result{}, s.err
	}
	return llm.Result{Cards: s.cards, Usage: llm.Usage{InputTokens: 10, OutputTokens: 5}}, nil
}

// requests returns a copy of the recorded requests.
func (s *scripted) requests() []llm.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]llm.Request(nil), s.reqs...)
}

// setCards replaces the scripted output.
func (s *scripted) setCards(c []llm.CardDraft) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cards = c
}

// genEnv holds a migrated database with one deck tracking folder "go".
type genEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	svc    *Service
	src    *source.PGStore
	cards  *card.PGStore
	deckID string
	llm    *scripted
}

// newGenEnv starts the service with a scripted LLM.
func newGenEnv(t *testing.T, client *scripted) *genEnv {
	pool := dbtest.NewMigratedPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewService(pool, settings.NewPGStore(pool), client, log, Config{Workers: 1})
	if err := svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); svc.Wait() })

	d, err := deck.NewPGStore(pool).Create(ctx, deck.Input{Name: "Go"})
	if err != nil {
		t.Fatal(err)
	}
	src := source.NewPGStore(pool)
	if err := src.EnsureVault(ctx, vault, "Brain"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.AddSource(ctx, source.Source{DeckID: d.ID, VaultID: vault, Path: "go", Kind: source.KindFolder}, nil); err != nil {
		t.Fatal(err)
	}
	return &genEnv{t: t, pool: pool, svc: svc, src: src, cards: card.NewPGStore(pool), deckID: d.ID, llm: client}
}

// put stores a note.
func (e *genEnv) put(path, content string) {
	e.t.Helper()
	sum := sha256.Sum256([]byte(content))
	if _, err := e.src.UpsertNote(context.Background(), vault, path, sum[:], content, nil); err != nil {
		e.t.Fatal(err)
	}
}

// syncAndWait runs a job to completion.
func (e *genEnv) syncAndWait() Job {
	e.t.Helper()
	ctx := context.Background()
	job, created, err := e.svc.Sync(ctx, e.deckID)
	if err != nil || !created {
		e.t.Fatalf("sync: created=%v err=%v", created, err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		j, err := e.svc.GetJob(ctx, job.ID)
		if err != nil {
			e.t.Fatal(err)
		}
		if j.Status == "done" || j.Status == "failed" {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatal("job did not finish")
	return Job{}
}

// countByStatus returns card counts per status in the deck.
func (e *genEnv) countByStatus() map[string]int {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT status, count(*) FROM cards WHERE deck_id = $1 GROUP BY status`, e.deckID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			e.t.Fatal(err)
		}
		out[s] = n
	}
	return out
}

// needsSync reads the deck flag.
func (e *genEnv) needsSync() bool {
	var b bool
	if err := e.pool.QueryRow(context.Background(), `SELECT needs_sync FROM decks WHERE id = $1`, e.deckID).Scan(&b); err != nil {
		e.t.Fatal(err)
	}
	return b
}

func TestGenerationLifecycle(t *testing.T) {
	client := &scripted{cards: []llm.CardDraft{
		{Type: "basic", Front: "What blocks on a full buffered channel?", Back: "The sender", AnswerIndex: -1},
		{Type: "reversed", Front: "goroutine", Back: "a lightweight thread managed by the Go runtime", AnswerIndex: -1},
		{Type: "basic", Front: "", Back: "invalid, dropped"},
	}}
	e := newGenEnv(t, client)
	ctx := context.Background()
	e.put("go/ch.md", "---\ntags: [go]\n---\n# Channels\n"+longText())

	job := e.syncAndWait()
	if job.Status != "done" || job.NotesDone != 1 || job.CardsCreated != 3 || job.TokensIn == 0 {
		t.Fatalf("job: %+v", job)
	}
	if got := e.countByStatus(); got["draft"] != 3 {
		t.Fatalf("drafts: %v", got)
	}
	if e.needsSync() {
		t.Fatal("deck should be clean after sync")
	}
	if req := client.requests()[0]; req.NoteTitle != "Channels" || len(req.Tags) != 1 || req.TargetCards < 1 {
		t.Fatalf("request: %+v", req)
	}

	// Approve one half of the reversed pair: its partner is approved too.
	page, err := e.cards.List(ctx, card.Filter{DeckID: e.deckID, Status: "draft", Type: "reversed"})
	if err != nil || len(page.Cards) != 2 || page.Cards[0].PairID == nil {
		t.Fatalf("reversed pair: %+v err=%v", page, err)
	}
	if n, _, err := e.cards.ApproveDrafts(ctx, e.deckID, []string{page.Cards[0].ID}); err != nil || n != 2 {
		t.Fatalf("approve pair: n=%d err=%v", n, err)
	}
	if n, _, err := e.cards.ApproveDrafts(ctx, e.deckID, nil); err != nil || n != 1 {
		t.Fatalf("approve rest: n=%d err=%v", n, err)
	}

	// Edit the note: old cards become stale, new drafts appear.
	e.put("go/ch.md", "# Channels\n"+longText()+" edited")
	if !e.needsSync() {
		t.Fatal("edit should flag the deck")
	}
	e.syncAndWait()
	if got := e.countByStatus(); got["stale"] != 3 || got["draft"] != 3 {
		t.Fatalf("after edit: %v", got)
	}
	if _, archived, err := e.cards.ApproveDrafts(ctx, e.deckID, nil); err != nil || archived != 3 {
		t.Fatalf("approve after edit: archived=%d err=%v", archived, err)
	}

	// Delete the note: its cards are archived and membership removed.
	if err := e.src.DeleteNote(ctx, vault, "go/ch.md"); err != nil {
		t.Fatal(err)
	}
	e.syncAndWait()
	if got := e.countByStatus(); got["active"] != 0 || got["archived"] != 6 {
		t.Fatalf("after delete: %v", got)
	}
	var members int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM deck_notes WHERE deck_id = $1`, e.deckID).Scan(&members); err != nil || members != 0 {
		t.Fatalf("membership not removed: %d %v", members, err)
	}
}

func TestSkipFlagAndFailures(t *testing.T) {
	client := &scripted{err: errors.New("model exploded")}
	e := newGenEnv(t, client)
	e.put("go/skip.md", "---\nofs: false\n---\n"+longText())
	e.put("go/fail.md", longText())

	job := e.syncAndWait()
	if job.Status != "done" || job.Error == nil || len(client.requests()) != 1 {
		t.Fatalf("partial failure should finish as done with an error list: %+v reqs=%d", job, len(client.requests()))
	}
	if !e.needsSync() {
		t.Fatal("failed note must stay pending")
	}

	// Only the failing note remains: the whole job fails.
	job = e.syncAndWait()
	if job.Status != "failed" {
		t.Fatalf("job: %+v", job)
	}
}

func TestSyncReturnsActiveJob(t *testing.T) {
	e := newGenEnv(t, &scripted{})
	ctx := context.Background()
	// Insert a running job directly so the worker does not pick it up.
	if _, err := e.pool.Exec(ctx, `INSERT INTO generation_jobs (deck_id, status) VALUES ($1, 'running')`, e.deckID); err != nil {
		t.Fatal(err)
	}
	if _, created, err := e.svc.Sync(ctx, e.deckID); err != nil || created {
		t.Fatalf("expected existing job: created=%v err=%v", created, err)
	}
	if _, _, err := e.svc.Sync(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, ErrDeckNotFound) {
		t.Fatalf("missing deck: %v", err)
	}
}

func TestRegenerateCard(t *testing.T) {
	client := &scripted{cards: []llm.CardDraft{{Type: "basic", Front: "Q1", Back: "A1", AnswerIndex: -1}}}
	e := newGenEnv(t, client)
	ctx := context.Background()
	e.put("go/a.md", longText())
	e.syncAndWait()
	page, err := e.cards.List(ctx, card.Filter{DeckID: e.deckID})
	if err != nil || len(page.Cards) != 1 {
		t.Fatalf("setup: %+v %v", page, err)
	}
	id := page.Cards[0].ID

	// Same question as before is rejected as a duplicate.
	if err := e.svc.RegenerateCard(ctx, id); !errors.Is(err, ErrNoCandidate) {
		t.Fatalf("duplicate should be rejected: %v", err)
	}
	client.setCards([]llm.CardDraft{{Type: "basic", Front: "Q2", Back: "A2", AnswerIndex: -1}})
	if err := e.svc.RegenerateCard(ctx, id); err != nil {
		t.Fatal(err)
	}
	c, err := e.cards.Get(ctx, id)
	if err != nil || c.Front != "Q2" || c.Status != "draft" {
		t.Fatalf("card: %+v err=%v", c, err)
	}
	reqs := client.requests()
	if last := reqs[len(reqs)-1]; last.TargetCards != 1 || last.Avoid[0] != "Q1" || last.Options.CardTypes["basic"] != 1 {
		t.Fatalf("regenerate request: %+v", last)
	}
}

// longText returns ~60 words so the chunk gets a card target.
func longText() string {
	s := ""
	for i := 0; i < 60; i++ {
		s += "word "
	}
	return s
}
