package devtools

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/giakiet05/vaultdeck/internal/account"
	"github.com/giakiet05/vaultdeck/internal/card"
	"github.com/giakiet05/vaultdeck/internal/deck"
	"github.com/giakiet05/vaultdeck/internal/llm"
	"github.com/giakiet05/vaultdeck/internal/platform/dbtest"
	"github.com/giakiet05/vaultdeck/internal/review"
	"github.com/giakiet05/vaultdeck/internal/settings"
	"github.com/giakiet05/vaultdeck/internal/source"
)

// quietLog discards log output.
var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestMockContentIsValid(t *testing.T) {
	for _, d := range mockDecks {
		for _, in := range append(append([]card.Input{}, d.Cards...), d.Drafts...) {
			if err := in.Normalize(); err != nil {
				t.Errorf("%s: %q: %v", d.Name, in.Front, err)
			}
		}
	}
}

func TestCreateAndDeleteLeaveRealDataAlone(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	now := time.Now().UTC()
	st := settings.NewPGStore(pool)

	// A real deck with one reviewed card must survive Delete.
	real, err := deck.NewPGStore(pool).Create(ctx, deck.Input{Name: "Real"})
	if err != nil {
		t.Fatal(err)
	}
	rc, err := card.NewPGStore(pool).Create(ctx, real.ID, card.Input{Type: "basic", Front: "Q", Back: "A"})
	if err != nil {
		t.Fatal(err)
	}
	// Reviewed long before the mock history so it does not shift today's numbers.
	clock := now.AddDate(-2, 0, 0)
	rv := review.NewService(pool, st, llm.Unconfigured{}, func() time.Time { return clock })
	if _, err := rv.Rate(ctx, rc.ID, review.Good); err != nil {
		t.Fatal(err)
	}
	clock = now

	svc := NewService(pool, st, quietLog, func() time.Time { return now })
	sum, err := svc.Create(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantCards := 0
	for _, d := range mockDecks {
		wantCards += len(d.Cards) + len(d.Drafts)
	}
	if sum.Decks != len(mockDecks) || sum.Cards != wantCards || sum.Reviews < 100 {
		t.Fatalf("created: %+v (want %d cards)", sum, wantCards)
	}
	if _, err := svc.Create(ctx); !errors.Is(err, ErrMockExists) {
		t.Fatalf("second create: %v", err)
	}

	// The simulated history must feed every dashboard chart.
	stats, err := rv.Stats(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	m := stats.Maturity
	if len(stats.History) < 40 || stats.StreakDays < recentStreakDays || m.Mature == 0 || m.Young == 0 || m.New == 0 ||
		len(stats.RetentionWeekly) < 4 || stats.MemoryBank == 0 || stats.ReviewedToday != 0 {
		t.Fatalf("stats after mock data: history=%d streak=%d maturity=%+v weeks=%d memory=%d today=%d",
			len(stats.History), stats.StreakDays, m, len(stats.RetentionWeekly), stats.MemoryBank, stats.ReviewedToday)
	}
	if stats.Drafts == 0 {
		t.Fatal("mock drafts missing")
	}
	decks, err := deck.NewPGStore(pool).List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mocks := 0
	for _, d := range decks {
		if d.IsMock {
			mocks++
		}
		if d.ID == real.ID && d.IsMock {
			t.Fatal("real deck flagged as mock")
		}
	}
	if mocks != len(mockDecks) {
		t.Fatalf("mock decks listed: %d", mocks)
	}
	vs, err := source.NewPGStore(pool).ListVaults(ctx)
	if err != nil || len(vs) != len(mockVaults) {
		t.Fatalf("mock vaults listed: %d err=%v", len(vs), err)
	}

	del, err := svc.Delete(ctx)
	if err != nil || del.Decks != len(mockDecks) || del.Cards != wantCards {
		t.Fatalf("delete: %+v err=%v", del, err)
	}
	vsAfter, err := source.NewPGStore(pool).ListVaults(ctx)
	if err != nil || len(vsAfter) != 0 {
		t.Fatalf("mock vaults left after delete: %d err=%v", len(vsAfter), err)
	}
	left, err := svc.Status(ctx)
	if err != nil || left != (Summary{}) {
		t.Fatalf("after delete: %+v err=%v", left, err)
	}
	var realCards, realLogs int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM cards WHERE deck_id = $1),
		(SELECT count(*) FROM review_logs WHERE card_id = $2)`, real.ID, rc.ID).Scan(&realCards, &realLogs); err != nil {
		t.Fatal(err)
	}
	if realCards != 1 || realLogs != 1 {
		t.Fatalf("real data touched: cards=%d logs=%d", realCards, realLogs)
	}
}

func TestCreateRollsBackOnNameConflict(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	// Second mock deck name is taken, so the first mock deck must be cleaned up again.
	if _, err := deck.NewPGStore(pool).Create(ctx, deck.Input{Name: mockDecks[1].Name}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(pool, settings.NewPGStore(pool), quietLog, time.Now)
	if _, err := svc.Create(ctx); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("create: %v", err)
	}
	var total, mocks int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE is_mock) FROM decks`).Scan(&total, &mocks); err != nil {
		t.Fatal(err)
	}
	if total != 1 || mocks != 0 {
		t.Fatalf("decks after failed create: total=%d mock=%d", total, mocks)
	}
}

func TestHandler(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	mux := http.NewServeMux()
	NewHandler(NewService(pool, settings.NewPGStore(pool), quietLog, time.Now)).Register(mux)

	do := func(method string) (int, Summary) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/dev/mock", nil))
		var s Summary
		if rec.Code < 300 {
			if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
				t.Fatalf("%s: bad body %s", method, rec.Body)
			}
		}
		return rec.Code, s
	}
	if code, s := do("GET"); code != 200 || s.Decks != 0 {
		t.Fatalf("initial status: %d %+v", code, s)
	}
	if code, s := do("POST"); code != 201 || s.Decks != len(mockDecks) {
		t.Fatalf("create: %d %+v", code, s)
	}
	if code, _ := do("POST"); code != 409 {
		t.Fatalf("second create: %d", code)
	}
	// Reset replaces existing mock data cleanly.
	resetRec := httptest.NewRecorder()
	mux.ServeHTTP(resetRec, httptest.NewRequest("POST", "/api/dev/mock/reset", nil))
	if resetRec.Code != 200 {
		t.Fatalf("reset: %d %s", resetRec.Code, resetRec.Body)
	}
	if code, s := do("DELETE"); code != 200 || s.Decks != len(mockDecks) {
		t.Fatalf("delete: %d %+v", code, s)
	}
}

func TestAccountIsolation(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	userA := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	userB := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	for _, u := range []struct{ id, email string }{{userA, "a@example.com"}, {userB, "b@example.com"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO users(id,google_sub,email,name)VALUES($1,$2,$3,$3)`, u.id, "sub-"+u.id, u.email); err != nil {
			t.Fatal(err)
		}
	}
	ctxA := account.WithID(ctx, userA)
	ctxB := account.WithID(ctx, userB)
	svc := NewService(pool, settings.NewPGStore(pool), quietLog, time.Now)

	if _, err := svc.Create(ctxA); err != nil {
		t.Fatalf("create A: %v", err)
	}
	if _, err := svc.Create(ctxB); err != nil {
		t.Fatalf("create B: %v", err)
	}
	if _, err := svc.Delete(ctxA); err != nil {
		t.Fatalf("delete A: %v", err)
	}
	statA, err := svc.Status(ctxA)
	if err != nil || statA.Decks != 0 {
		t.Fatalf("expected A mock deleted: %+v %v", statA, err)
	}
	statB, err := svc.Status(ctxB)
	if err != nil || statB.Decks != len(mockDecks) {
		t.Fatalf("user A delete affected user B: %+v %v", statB, err)
	}
}
