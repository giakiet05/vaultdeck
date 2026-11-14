package review

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

func TestSchedulerProgression(t *testing.T) {
	sc := NewScheduler(0.9, 365)
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	s := card.Schedule{Due: now}

	preview := sc.Preview(s, now)
	if !(preview[Again].Before(preview[Good]) || preview[Again].Equal(preview[Good])) || !preview[Good].Before(preview[Easy]) {
		t.Fatalf("intervals should grow with rating: %v", preview)
	}

	s = sc.Rate(s, now, Good)
	if s.State == stateNew || s.Reps != 1 || s.LastReview == nil {
		t.Fatalf("after first Good: %+v", s)
	}
	// Graduate to review state with Easy, then a later Good moves the due date further out.
	s = sc.Rate(s, s.Due, Easy)
	if s.State != stateReview {
		t.Fatalf("expected review state, got %+v", s)
	}
	first := s.Due.Sub(*s.LastReview)
	s = sc.Rate(s, s.Due, Good)
	if second := s.Due.Sub(*s.LastReview); second <= first {
		t.Fatalf("interval should grow: %v -> %v", first, second)
	}
	lapses := s.Lapses
	s = sc.Rate(s, s.Due, Again)
	if s.Lapses != lapses+1 || s.State != stateRelearning {
		t.Fatalf("Again should lapse: %+v", s)
	}
}

func TestStreak(t *testing.T) {
	dayStart := time.Date(2026, 11, 13, 4, 0, 0, 0, time.UTC)
	h := []DayCount{{Date: "2026-11-10", Count: 1}, {Date: "2026-11-11", Count: 3}, {Date: "2026-11-12", Count: 2}}
	if got := streak(h, dayStart); got != 3 {
		t.Fatalf("streak through yesterday = %d", got)
	}
	h = append(h, DayCount{Date: "2026-11-13", Count: 1})
	if got := streak(h, dayStart); got != 4 {
		t.Fatalf("streak including today = %d", got)
	}
	if got := streak([]DayCount{{Date: "2026-11-01"}}, dayStart); got != 0 {
		t.Fatalf("broken streak = %d", got)
	}
}

// reviewEnv is a deck with cards and a controllable clock.
type reviewEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	svc    *Service
	now    time.Time
	deckID string
}

// newReviewEnv creates a deck with new/new-per-day limit 2 and n active cards.
func newReviewEnv(t *testing.T, n int) *reviewEnv {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	two := 2
	d, err := deck.NewPGStore(pool).Create(ctx, deck.Input{Name: "R", Options: settings.DeckOverrides{NewPerDay: &two}})
	if err != nil {
		t.Fatal(err)
	}
	cs := card.NewPGStore(pool)
	for i := 0; i < n; i++ {
		if _, err := cs.Create(ctx, d.ID, card.Input{Type: "basic", Front: "Q" + string(rune('A'+i)), Back: "A"}); err != nil {
			t.Fatal(err)
		}
	}
	e := &reviewEnv{t: t, pool: pool, deckID: d.ID, now: time.Now().UTC()}
	e.svc = NewService(pool, settings.NewPGStore(pool), llm.Fake{}, func() time.Time { return e.now })
	e.svc.rand = func(int) int { return 0 }
	return e
}

func TestQueueRespectsNewLimitAndLearningSteps(t *testing.T) {
	e := newReviewEnv(t, 5)
	ctx := context.Background()

	n, err := e.svc.Next(ctx, e.deckID, ModeAll)
	if err != nil || n.Card == nil || n.Remaining.New != 2 || len(n.Intervals) != 4 {
		t.Fatalf("first: %+v err=%v", n, err)
	}
	first := n.Card.ID

	// Again keeps the card in learning, due within minutes: it comes back via learn-ahead.
	if _, err := e.svc.Rate(ctx, first, Again); err != nil {
		t.Fatal(err)
	}
	n, err = e.svc.Next(ctx, e.deckID, ModeAll)
	if err != nil || n.Card == nil || n.Card.ID != first || n.Remaining.Learning != 1 || n.Remaining.New != 1 {
		t.Fatalf("learning card should come first: %+v err=%v", n, err)
	}
	if _, err := e.svc.Rate(ctx, first, Easy); err != nil {
		t.Fatal(err)
	}

	// Second new card, then the daily new limit (2) is reached.
	n, err = e.svc.Next(ctx, e.deckID, ModeAll)
	if err != nil || n.Card == nil || n.Card.ID == first {
		t.Fatalf("second new: %+v err=%v", n, err)
	}
	if _, err := e.svc.Rate(ctx, n.Card.ID, Easy); err != nil {
		t.Fatal(err)
	}
	n, err = e.svc.Next(ctx, e.deckID, ModeAll)
	if err != nil || n.Card != nil || n.Remaining.New != 0 {
		t.Fatalf("limit reached, queue should be empty: %+v err=%v", n, err)
	}

	// Days later the reviewed cards are due again.
	e.now = e.now.Add(60 * 24 * time.Hour)
	n, err = e.svc.Next(ctx, e.deckID, ModeAll)
	if err != nil || n.Card == nil || n.Card.Schedule.State != stateReview || n.Remaining.Review != 2 {
		t.Fatalf("due reviews: %+v err=%v", n, err)
	}
}

func TestRateRejectsDraftsAndLogs(t *testing.T) {
	e := newReviewEnv(t, 1)
	ctx := context.Background()
	n, err := e.svc.Next(ctx, e.deckID, ModeAll)
	if err != nil || n.Card == nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE cards SET status = 'draft'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Rate(ctx, n.Card.ID, Good); err != ErrNotReviewable {
		t.Fatalf("draft rated: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE cards SET status = 'active'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Rate(ctx, n.Card.ID, Good); err != nil {
		t.Fatal(err)
	}
	st, err := e.svc.Stats(ctx, e.deckID)
	if err != nil {
		t.Fatal(err)
	}
	if st.ReviewedToday != 1 || st.StreakDays != 1 || st.ActiveCards != 1 || len(st.History) != 1 || st.Retention30d != nil {
		t.Fatalf("stats: %+v", st)
	}
	if _, err := e.svc.Stats(ctx, ""); err != nil {
		t.Fatalf("global stats: %v", err)
	}
}

func TestVariationsArePicked(t *testing.T) {
	e := newReviewEnv(t, 1)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE cards SET data = '{"variations":["Alt Q"]}'`); err != nil {
		t.Fatal(err)
	}
	e.svc.rand = func(int) int { return 1 }
	n, err := e.svc.Next(ctx, e.deckID, ModeAll)
	if err != nil || n.Front != "Alt Q" {
		t.Fatalf("front = %q err=%v", n.Front, err)
	}
}

func TestSuggestRating(t *testing.T) {
	pts := func(v ...string) []GradedPoint {
		out := make([]GradedPoint, len(v))
		for i, x := range v {
			out[i] = GradedPoint{Verdict: x}
		}
		return out
	}
	const c, p, m = llm.VerdictCovered, llm.VerdictPartial, llm.VerdictMissed
	tests := []struct {
		name           string
		points         []GradedPoint
		misconceptions int
		want           Rating
	}{
		{"all covered", pts(c, c, c, c), 0, Good},
		{"3 of 4", pts(c, c, c, m), 0, Good},
		{"half", pts(c, c, m, m), 0, Hard},
		{"partials count half", pts(c, p, p, m), 0, Hard},
		{"one of four", pts(c, m, m, m), 0, Again},
		{"nothing", pts(m, m, m), 0, Again},
		{"misconception caps at hard", pts(c, c, c, c), 1, Hard},
		{"misconception keeps again", pts(m, m, m), 2, Again},
		{"no rubric", nil, 0, Again},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := suggestRating(tc.points, tc.misconceptions); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestAlignGrade(t *testing.T) {
	g := alignGrade([]string{"a", "b", "c"}, llm.GradeResult{
		Points: []llm.PointVerdict{
			{Index: 0, Verdict: llm.VerdictCovered, Comment: " good "},
			{Index: 0, Verdict: llm.VerdictMissed, Comment: "duplicate is ignored"},
			{Index: 1, Verdict: "excellent", Comment: "unknown verdict is ignored"},
			{Index: 7, Verdict: llm.VerdictCovered, Comment: "out of range is ignored"},
		},
		Misconceptions: []string{" wrong claim ", "  "},
		Feedback:       " Close. ",
	})
	if g.Points[0].Verdict != llm.VerdictCovered || g.Points[0].Comment != "good" || g.Points[0].Point != "a" {
		t.Fatalf("point 0: %+v", g.Points[0])
	}
	if g.Points[1].Verdict != llm.VerdictMissed || g.Points[2].Verdict != llm.VerdictMissed {
		t.Fatalf("unjudged points must count as missed: %+v", g.Points)
	}
	if len(g.Misconceptions) != 1 || g.Misconceptions[0] != "wrong claim" || g.Feedback != "Close." {
		t.Fatalf("cleanup: %+v", g)
	}
	if g.SuggestedRating != Again {
		t.Fatalf("1 of 3 covered with a misconception should be Again, got %d", g.SuggestedRating)
	}
}

// failingGrader always fails like an unreachable provider.
type failingGrader struct{}

// Grade implements llm.Grader.
func (failingGrader) Grade(context.Context, llm.GradeRequest) (llm.GradeResult, error) {
	return llm.GradeResult{}, errors.New("connection refused")
}

func TestChallengeModesAndGrading(t *testing.T) {
	e := newReviewEnv(t, 1) // one basic card
	ctx := context.Background()
	ch, err := card.NewPGStore(e.pool).Create(ctx, e.deckID, card.Input{
		Type: "challenge", Front: "Why use expand/contract migrations?", Back: "Old and new code keep working.",
		Data: card.Data{Rubric: []string{"old and new schema coexist", "backfill existing rows"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	quick, err := e.svc.Next(ctx, e.deckID, ModeQuick)
	if err != nil || quick.Card == nil || quick.Card.Type != "basic" || quick.Remaining.New != 1 {
		t.Fatalf("quick mode must only serve flashcards: %+v err=%v", quick, err)
	}
	deep, err := e.svc.Next(ctx, e.deckID, ModeDeep)
	if err != nil || deep.Card == nil || deep.Card.ID != ch.ID || deep.Remaining.New != 1 {
		t.Fatalf("deep mode must only serve challenges: %+v err=%v", deep, err)
	}
	if all, err := e.svc.Next(ctx, e.deckID, ModeAll); err != nil || all.Remaining.New != 2 {
		t.Fatalf("all mode must count both: %+v err=%v", all, err)
	}

	g, err := e.svc.Grade(ctx, ch.ID, "The old and new schema coexist, then we backfill existing rows.")
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Points) != 2 || g.Points[0].Point != "old and new schema coexist" || g.SuggestedRating != Good {
		t.Fatalf("grade: %+v", g)
	}
	weak, err := e.svc.Grade(ctx, ch.ID, "No idea, something about databases.")
	if err != nil || weak.SuggestedRating != Again {
		t.Fatalf("weak answer: %+v err=%v", weak, err)
	}

	// Grading never touches the schedule; Rate still does.
	if c, err := card.NewPGStore(e.pool).Get(ctx, ch.ID); err != nil || c.Schedule.Reps != 0 {
		t.Fatalf("grade changed the schedule: %+v err=%v", c.Schedule, err)
	}

	if _, err := e.svc.Grade(ctx, quick.Card.ID, "anything"); !errors.Is(err, ErrNotChallenge) {
		t.Fatalf("grading a basic card: err=%v", err)
	}
	e.svc.grader = llm.Unconfigured{}
	if _, err := e.svc.Grade(ctx, ch.ID, "x"); !errors.Is(err, llm.ErrNotConfigured) {
		t.Fatalf("unconfigured: err=%v", err)
	}
	e.svc.grader = failingGrader{}
	if _, err := e.svc.Grade(ctx, ch.ID, "x"); !errors.Is(err, ErrGradingFailed) {
		t.Fatalf("provider failure: err=%v", err)
	}
}

func TestBestStreak(t *testing.T) {
	h := []DayCount{
		{Date: "2026-11-01"}, {Date: "2026-11-02"}, {Date: "2026-11-03"},
		{Date: "2026-11-07"}, {Date: "2026-11-05"}, {Date: "2026-11-06"}, {Date: "2026-11-08"}, {Date: "2026-11-09"},
	}
	if got := bestStreak(h); got != 5 {
		t.Fatalf("best streak = %d, want 5", got)
	}
	if got := bestStreak(nil); got != 0 {
		t.Fatalf("empty best streak = %d", got)
	}
}

func TestFillDays(t *testing.T) {
	from := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	got := fillDays([]DayCount{{Date: "2026-12-01", Count: 4}, {Date: "2026-11-01", Count: 9}}, from, 3)
	want := []DayCount{{Date: "2026-11-30"}, {Date: "2026-12-01", Count: 4}, {Date: "2026-12-02"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("day %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestStatsDashboardMetrics(t *testing.T) {
	e := newReviewEnv(t, 3)
	ctx := context.Background()
	var ids []string
	if err := e.pool.QueryRow(ctx, `SELECT array_agg(id::text ORDER BY front) FROM cards`).Scan(&ids); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Rate(ctx, ids[0], Easy); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Rate(ctx, ids[1], Again); err != nil {
		t.Fatal(err)
	}

	st, err := e.svc.Stats(ctx, e.deckID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.RatingsByDay) != ratingDays || len(st.Forecast) != forecastDays {
		t.Fatalf("windows: %d ratings days, %d forecast days", len(st.RatingsByDay), len(st.Forecast))
	}
	last := st.RatingsByDay[ratingDays-1]
	if last.Date != st.Today || last.Again != 1 || last.Easy != 1 || last.Good != 0 {
		t.Fatalf("today's ratings: %+v (today %s)", last, st.Today)
	}
	if st.Forecast[0].Date != st.Today {
		t.Fatalf("forecast starts %s, today %s", st.Forecast[0].Date, st.Today)
	}
	m := st.Maturity
	if m.New != 1 || m.Learning != 1 || m.Young != 1 || m.Mature != 0 || m.MaturedWeek != 0 {
		t.Fatalf("maturity: %+v", m)
	}
	// Both reviewed cards were seen moments ago, so each is almost surely recalled.
	if st.MemoryBank != 2 {
		t.Fatalf("memory bank = %d", st.MemoryBank)
	}
	// Limit is 2 new per day and 2 were reviewed; the Again card is due again within learn-ahead.
	if st.RemainingToday.New != 0 || st.RemainingToday.Learning != 1 {
		t.Fatalf("remaining today: %+v", st.RemainingToday)
	}
	if st.BestStreak != 1 || st.TargetRetention == 0 || len(st.RetentionWeekly) != 0 {
		t.Fatalf("stats: %+v", st)
	}

	// Months later a successful review pushes the young card past MatureDays.
	e.now = e.now.Add(60 * 24 * time.Hour)
	if _, err := e.svc.Rate(ctx, ids[0], Good); err != nil {
		t.Fatal(err)
	}
	st, err = e.svc.Stats(ctx, e.deckID)
	if err != nil {
		t.Fatal(err)
	}
	if st.Maturity.Mature != 1 || st.Maturity.MaturedWeek != 1 {
		t.Fatalf("maturity after review: %+v", st.Maturity)
	}
	if len(st.RetentionWeekly) != 1 || st.RetentionWeekly[0].Reviews != 1 || st.RetentionWeekly[0].Rate != 1 {
		t.Fatalf("weekly retention: %+v", st.RetentionWeekly)
	}
	d, err := deck.NewPGStore(e.pool).Get(ctx, e.deckID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Counts.Mature != 1 {
		t.Fatalf("deck mature count = %d", d.Counts.Mature)
	}
}
