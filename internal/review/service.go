package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// Errors returned by Service.
var (
	ErrNotReviewable = errors.New("card is not active")
	ErrDeckNotFound  = errors.New("deck not found")
	ErrNotChallenge  = errors.New("only challenge cards can be graded")
	// ErrGradingFailed wraps provider failures (network, HTTP, malformed output).
	ErrGradingFailed = errors.New("grading failed")
)

// Review session modes.
const (
	// ModeAll reviews every card type.
	ModeAll = "all"
	// ModeQuick reviews self-rated flashcards only (no LLM calls).
	ModeQuick = "quick"
	// ModeDeep reviews LLM-graded challenge cards only.
	ModeDeep = "deep"
)

// ValidMode reports whether m is a review mode ("" means ModeAll).
func ValidMode(m string) bool {
	return m == "" || m == ModeAll || m == ModeQuick || m == ModeDeep
}

// modeFilter is the SQL condition on card type for a review mode.
func modeFilter(mode string) string {
	switch mode {
	case ModeQuick:
		return `c.type <> 'challenge'`
	case ModeDeep:
		return `c.type = 'challenge'`
	default:
		return `TRUE`
	}
}

// gradeTimeout bounds one grading call (incl. retries) below the HTTP write timeout.
const gradeTimeout = 50 * time.Second

// learnAhead lets learning steps due within this window be shown now instead of
// making the user wait a few minutes at the end of a session.
const learnAhead = 20 * time.Minute

// FSRS state values (mirrors go-fsrs).
const (
	stateNew        = 0
	stateLearning   = 1
	stateReview     = 2
	stateRelearning = 3
)

// Remaining summarizes what is left in today's queue.
type Remaining struct {
	New      int `json:"new"`
	Review   int `json:"review"`
	Learning int `json:"learning"`
}

// Next is the response of the queue endpoint.
type Next struct {
	// Card is the card to show, or nil when the session is over.
	Card *card.Card `json:"card"`
	// Front is the question to display (a random variation when the card has some).
	Front string `json:"front"`
	// Intervals maps rating (1-4) to the next due time if chosen.
	Intervals map[Rating]time.Time `json:"intervals"`
	Remaining Remaining            `json:"remaining"`
	// NextDueAt is when the next learning card becomes due, if the queue is empty for now.
	NextDueAt *time.Time `json:"next_due_at"`
}

// Service implements the review queue.
type Service struct {
	pool     *pgxpool.Pool
	settings settings.Store
	grader   llm.Grader
	now      func() time.Time
	rand     func(n int) int
}

// NewService builds the review service.
//
// @param pool database pool.
// @param st global settings.
// @param grader grades challenge answers (llm.Unconfigured when no provider is set).
// @param now clock (time.Now in production).
func NewService(pool *pgxpool.Pool, st settings.Store, grader llm.Grader, now func() time.Time) *Service {
	return &Service{pool: pool, settings: st, grader: grader, now: now, rand: rand.IntN}
}

// limits returns the review limits for a deck, or the global ones when deckID is "".
func (s *Service) limits(ctx context.Context, st settings.Settings, deckID string) (settings.ReviewLimits, error) {
	if deckID == "" {
		return st.Review, nil
	}
	if err := account.Require(ctx, s.pool, "deck", deckID); err != nil {
		return settings.ReviewLimits{}, err
	}
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT options FROM decks WHERE id = $1`, deckID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return settings.ReviewLimits{}, ErrDeckNotFound
	}
	if err != nil {
		return settings.ReviewLimits{}, fmt.Errorf("failed to load deck options: %w", err)
	}
	var o settings.DeckOverrides
	if err := json.Unmarshal(raw, &o); err != nil {
		return settings.ReviewLimits{}, fmt.Errorf("failed to decode deck options: %w", err)
	}
	return settings.Merge(st, o).Review, nil
}

// deckFilter is a SQL condition limiting to one deck when $1 is non-empty.
func deckFilter(ctx context.Context) string {
	return `($1 = '' OR c.deck_id::text = $1) AND ` + account.DeckPredicate(ctx, "c.deck_id")
}

// reviewable restricts to cards that take part in review.
const reviewable = `c.status IN ('active', 'stale')`

// remaining counts what is left in today's queue, applying the daily limits.
//
// @param ctx request context.
// @param st global settings.
// @param deckID deck filter, "" for all decks.
// @param mode review mode filtering card types.
// @param now current time.
// @returns the remaining counts and, when no learning card is due yet, when the next one is.
func (s *Service) remaining(ctx context.Context, st settings.Settings, deckID, mode string, now time.Time) (Remaining, *time.Time, error) {
	lim, err := s.limits(ctx, st, deckID)
	if err != nil {
		return Remaining{}, nil, err
	}
	var doneNew, doneReview int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE (l.state_before->>'state')::int = 0),
		       count(*) FILTER (WHERE (l.state_before->>'state')::int <> 0)
		FROM review_logs l JOIN cards c ON c.id = l.card_id
		WHERE l.reviewed_at >= $2 AND `+deckFilter(ctx), deckID, st.DayStart(now)).Scan(&doneNew, &doneReview); err != nil {
		return Remaining{}, nil, fmt.Errorf("failed to count today's reviews: %w", err)
	}

	var rem Remaining
	var nextLearning *time.Time
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE c.fsrs_state IN (1, 3) AND c.due <= $2),
		       count(*) FILTER (WHERE c.fsrs_state = 2 AND c.due <= $3),
		       count(*) FILTER (WHERE c.fsrs_state = 0),
		       min(c.due) FILTER (WHERE c.fsrs_state IN (1, 3) AND c.due > $2)
		FROM cards c WHERE `+reviewable+` AND `+modeFilter(mode)+` AND `+deckFilter(ctx), deckID, now.Add(learnAhead), now).
		Scan(&rem.Learning, &rem.Review, &rem.New, &nextLearning); err != nil {
		return Remaining{}, nil, fmt.Errorf("failed to count queue: %w", err)
	}
	rem.Review = min(rem.Review, max(0, lim.ReviewsPerDay-doneReview))
	rem.New = min(rem.New, max(0, lim.NewPerDay-doneNew))
	return rem, nextLearning, nil
}

// Next returns the next card to review.
// Priority: due learning/relearning steps, then due reviews (bounded by the daily
// review limit), then new cards (bounded by the daily new limit).
//
// @param ctx request context.
// @param deckID deck filter, "" for all decks.
// @param mode ModeAll (or ""), ModeQuick or ModeDeep; daily limits are shared by all modes.
func (s *Service) Next(ctx context.Context, deckID, mode string) (Next, error) {
	inQueue := reviewable + ` AND ` + modeFilter(mode)
	st, err := s.settings.Get(ctx)
	if err != nil {
		return Next{}, err
	}
	now := s.now()
	rem, nextLearning, err := s.remaining(ctx, st, deckID, mode, now)
	if err != nil {
		return Next{}, err
	}

	var order string
	args := []any{deckID}
	switch {
	case rem.Learning > 0:
		order = `c.fsrs_state IN (1, 3) AND c.due <= $2 ORDER BY c.due`
		args = append(args, now.Add(learnAhead))
	case rem.Review > 0:
		order = `c.fsrs_state = 2 AND c.due <= $2 ORDER BY c.due`
		args = append(args, now)
	case rem.New > 0:
		order = `c.fsrs_state = 0 ORDER BY c.created_at, c.id`
	default:
		return Next{Remaining: rem, NextDueAt: nextLearning, Intervals: map[Rating]time.Time{}}, nil
	}
	c, err := card.ScanCard(s.pool.QueryRow(ctx, card.SelectCardSQL+` WHERE `+inQueue+` AND `+deckFilter(ctx)+` AND `+order+` LIMIT 1`, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Next{Remaining: rem, Intervals: map[Rating]time.Time{}}, nil
	}
	if err != nil {
		return Next{}, fmt.Errorf("failed to load next card: %w", err)
	}

	front := c.Front
	if v := c.Data.Variations; len(v) > 0 {
		if i := s.rand(len(v) + 1); i > 0 {
			front = v[i-1]
		}
	}
	sched := NewScheduler(st.DesiredRetention, st.MaxIntervalDays)
	return Next{Card: &c, Front: front, Intervals: sched.Preview(c.Schedule, now), Remaining: rem}, nil
}

// snapshot is the schedule stored in review_logs (state_before/state_after).
type snapshot struct {
	State      int        `json:"state"`
	Due        time.Time  `json:"due"`
	Stability  float64    `json:"stability"`
	Difficulty float64    `json:"difficulty"`
	Reps       int        `json:"reps"`
	Lapses     int        `json:"lapses"`
	LastReview *time.Time `json:"last_review"`
}

// toSnapshot extracts the logged fields.
func toSnapshot(s card.Schedule) snapshot {
	return snapshot{State: s.State, Due: s.Due, Stability: s.Stability, Difficulty: s.Difficulty, Reps: s.Reps, Lapses: s.Lapses, LastReview: s.LastReview}
}

// Rate records an answer and reschedules the card.
//
// @param ctx request context.
// @param cardID reviewed card.
// @param r rating 1-4.
// @returns the new schedule; card.ErrNotFound or ErrNotReviewable on bad input.
func (s *Service) Rate(ctx context.Context, cardID string, r Rating) (card.Schedule, error) {
	if err := account.Require(ctx, s.pool, "card", cardID); err != nil {
		return card.Schedule{}, err
	}
	st, err := s.settings.Get(ctx)
	if err != nil {
		return card.Schedule{}, err
	}
	sched := NewScheduler(st.DesiredRetention, st.MaxIntervalDays)
	now := s.now()
	var next card.Schedule
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		c, err := card.ScanCard(tx.QueryRow(ctx, card.SelectCardSQL+` WHERE c.id = $1 FOR UPDATE OF c`, cardID))
		if errors.Is(err, pgx.ErrNoRows) {
			return card.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("failed to load card: %w", err)
		}
		if c.Status != card.StatusActive && c.Status != card.StatusStale {
			return ErrNotReviewable
		}
		next = sched.Rate(c.Schedule, now, r)
		if _, err := tx.Exec(ctx, `UPDATE cards SET fsrs_state = $2, due = $3, stability = $4, difficulty = $5,
			elapsed_days = $6, scheduled_days = $7, reps = $8, lapses = $9, last_review = $10, updated_at = now() WHERE id = $1`,
			cardID, next.State, next.Due, next.Stability, next.Difficulty, next.ElapsedDays, next.ScheduledDays,
			next.Reps, next.Lapses, next.LastReview); err != nil {
			return fmt.Errorf("failed to update schedule: %w", err)
		}
		before, err := json.Marshal(toSnapshot(c.Schedule))
		if err != nil {
			return fmt.Errorf("failed to encode snapshot: %w", err)
		}
		after, err := json.Marshal(toSnapshot(next))
		if err != nil {
			return fmt.Errorf("failed to encode snapshot: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO review_logs (card_id, rating, reviewed_at, state_before, state_after)
			VALUES ($1, $2, $3, $4, $5)`, cardID, int(r), now, before, after); err != nil {
			return fmt.Errorf("failed to log review: %w", err)
		}
		return nil
	})
	return next, err
}

// GradedPoint is one rubric point with the grader's verdict.
type GradedPoint struct {
	Point   string `json:"point"`
	Verdict string `json:"verdict"`
	Comment string `json:"comment"`
}

// Grade is the response of the grading endpoint.
type Grade struct {
	Points         []GradedPoint `json:"points"`
	Misconceptions []string      `json:"misconceptions"`
	Feedback       string        `json:"feedback"`
	// SuggestedRating is derived from the verdicts by the server, not the model.
	SuggestedRating Rating    `json:"suggested_rating"`
	Usage           llm.Usage `json:"usage"`
}

// Grade judges a written answer to a challenge card. It does not change the
// schedule: the user confirms a rating with Rate afterwards.
//
// @param ctx request context.
// @param cardID challenge card.
// @param answer the learner's answer (non-empty).
// @returns card.ErrNotFound, ErrNotReviewable, ErrNotChallenge, llm.ErrNotConfigured
// when no provider is set, or ErrGradingFailed wrapping the provider error.
func (s *Service) Grade(ctx context.Context, cardID, answer string) (Grade, error) {
	if err := account.Require(ctx, s.pool, "card", cardID); err != nil {
		return Grade{}, err
	}
	c, err := card.ScanCard(s.pool.QueryRow(ctx, card.SelectCardSQL+` WHERE c.id = $1`, cardID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Grade{}, card.ErrNotFound
	}
	if err != nil {
		return Grade{}, fmt.Errorf("failed to load card: %w", err)
	}
	if c.Status != card.StatusActive && c.Status != card.StatusStale {
		return Grade{}, ErrNotReviewable
	}
	if c.Type != settings.CardChallenge {
		return Grade{}, ErrNotChallenge
	}

	st, err := s.settings.Get(ctx)
	if err != nil {
		return Grade{}, err
	}
	ctx = llm.WithModel(ctx, st.LLMModel)
	gctx, cancel := context.WithTimeout(ctx, gradeTimeout)
	defer cancel()
	res, err := s.grader.Grade(gctx, llm.GradeRequest{
		Question: c.Front, ReferenceAnswer: c.Back, Rubric: c.Data.Rubric, Answer: answer,
	})
	if errors.Is(err, llm.ErrNotConfigured) {
		return Grade{}, err
	}
	if err != nil {
		return Grade{}, fmt.Errorf("%w: card %s: %w", ErrGradingFailed, cardID, err)
	}
	g := alignGrade(c.Data.Rubric, res)
	slog.InfoContext(ctx, "challenge graded", "card_id", cardID, "suggested_rating", int(g.SuggestedRating),
		"tokens_in", res.Usage.InputTokens, "tokens_out", res.Usage.OutputTokens)
	return g, nil
}

// alignGrade maps the grader's verdicts onto the card's rubric (by index, ignoring
// unknown or duplicate indexes; an unjudged point counts as missed) and derives
// the suggested rating.
//
// @param rubric the card's rubric points.
// @param res raw grader output.
func alignGrade(rubric []string, res llm.GradeResult) Grade {
	g := Grade{
		Points:         make([]GradedPoint, len(rubric)),
		Misconceptions: []string{},
		Feedback:       strings.TrimSpace(res.Feedback),
		Usage:          res.Usage,
	}
	for i, p := range rubric {
		g.Points[i] = GradedPoint{Point: p, Verdict: llm.VerdictMissed, Comment: "Not judged by the grader."}
	}
	judged := make([]bool, len(rubric))
	for _, v := range res.Points {
		if v.Index < 0 || v.Index >= len(rubric) || judged[v.Index] {
			continue
		}
		switch v.Verdict {
		case llm.VerdictCovered, llm.VerdictPartial, llm.VerdictMissed:
		default:
			continue
		}
		judged[v.Index] = true
		g.Points[v.Index].Verdict = v.Verdict
		g.Points[v.Index].Comment = strings.TrimSpace(v.Comment)
	}
	for _, m := range res.Misconceptions {
		if m = strings.TrimSpace(m); m != "" {
			g.Misconceptions = append(g.Misconceptions, m)
		}
	}
	g.SuggestedRating = suggestRating(g.Points, len(g.Misconceptions))
	return g
}

// suggestRating turns verdicts into an FSRS rating. Coverage counts covered as 1
// and partial as 0.5: below 40% is Again, below 75% Hard, otherwise Good. Any
// misconception caps the rating at Hard. Easy is never suggested: it stretches
// intervals a lot, so only the learner may choose it.
//
// @param points graded rubric points.
// @param misconceptions number of misconceptions found.
func suggestRating(points []GradedPoint, misconceptions int) Rating {
	if len(points) == 0 {
		return Again
	}
	var score float64
	for _, p := range points {
		switch p.Verdict {
		case llm.VerdictCovered:
			score++
		case llm.VerdictPartial:
			score += 0.5
		}
	}
	coverage := score / float64(len(points))
	r := Good
	switch {
	case coverage < 0.4:
		r = Again
	case coverage < 0.75:
		r = Hard
	}
	if misconceptions > 0 && r > Hard {
		r = Hard
	}
	return r
}
