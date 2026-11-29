package review

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
)

// MatureDays is the interval (days) from which a review card counts as mature.
const MatureDays = 21

// Stats window sizes.
const (
	forecastDays   = 14
	ratingDays     = 30
	retentionWeeks = 12
)

// DayCount is a number attached to a local date.
type DayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// DayRatings counts the ratings given on one local date.
type DayRatings struct {
	Date  string `json:"date"`
	Again int    `json:"again"`
	Hard  int    `json:"hard"`
	Good  int    `json:"good"`
	Easy  int    `json:"easy"`
}

// WeekRetention is the share of mature-card reviews recalled in one week.
type WeekRetention struct {
	// Week is the local date of the week's Monday.
	Week    string  `json:"week"`
	Reviews int     `json:"reviews"`
	Rate    float64 `json:"rate"`
}

// Maturity splits reviewable cards by learning stage.
type Maturity struct {
	New      int `json:"new"`
	Learning int `json:"learning"`
	// Young cards are in review with an interval below MatureDays.
	Young  int `json:"young"`
	Mature int `json:"mature"`
	// MaturedWeek counts cards that crossed MatureDays during the last 7 days.
	MaturedWeek int `json:"matured_week"`
}

// Stats summarizes review progress.
type Stats struct {
	// Today is the current review day (local date after the rollover hour).
	Today         string `json:"today"`
	DueNow        int    `json:"due_now"`
	NewAvailable  int    `json:"new_available"`
	ReviewedToday int    `json:"reviewed_today"`
	// RemainingToday is today's queue after the daily limits (same counts as the review screen).
	RemainingToday Remaining `json:"remaining_today"`
	StreakDays     int       `json:"streak_days"`
	BestStreak     int       `json:"best_streak"`
	Retention30d   *float64  `json:"retention_30d"`
	// TargetRetention is the desired retention from the settings.
	TargetRetention float64 `json:"target_retention"`
	ActiveCards     int     `json:"active_cards"`
	Drafts          int     `json:"drafts"`
	// MemoryBank is the expected number of cards recalled if asked right now (sum of FSRS retrievability).
	MemoryBank int      `json:"memory_bank"`
	Maturity   Maturity `json:"maturity"`
	// Forecast has one entry per day for the next forecastDays days, starting today (overdue cards count today).
	Forecast []DayCount `json:"forecast"`
	// History has the days of the last year with at least one review.
	History []DayCount `json:"history"`
	// RatingsByDay has one entry per day for the last ratingDays days, ending today.
	RatingsByDay []DayRatings `json:"ratings_by_day"`
	// RetentionWeekly has the weeks of the last retentionWeeks weeks with mature reviews.
	RetentionWeekly []WeekRetention `json:"retention_weekly"`
}

// localDay converts a timestamp to its review day; $3 = time zone, $4 = rollover hours.
const localDay = `((%s AT TIME ZONE $3) - make_interval(hours => $4))::date`

// Stats computes review statistics for a deck, or all decks when deckID is "".
//
// @param ctx request context.
// @param deckID deck filter.
// @returns the statistics, or an error when a query fails.
func (s *Service) Stats(ctx context.Context, deckID string) (Stats, error) {
	st, err := s.settings.Get(ctx)
	if err != nil {
		return Stats{}, err
	}
	now := s.now()
	dayStart := st.DayStart(now)
	today := dateOf(dayStart)
	out := Stats{Today: today.Format(time.DateOnly), TargetRetention: st.DesiredRetention}

	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE `+reviewable+` AND c.fsrs_state <> 0 AND c.due <= $2),
		       count(*) FILTER (WHERE `+reviewable+` AND c.fsrs_state = 0),
		       count(*) FILTER (WHERE `+reviewable+`),
		       count(*) FILTER (WHERE c.status = 'draft'),
		       count(*) FILTER (WHERE `+reviewable+` AND c.fsrs_state IN (1, 3)),
		       count(*) FILTER (WHERE `+reviewable+` AND c.fsrs_state = 2 AND c.scheduled_days < $3),
		       count(*) FILTER (WHERE `+reviewable+` AND c.fsrs_state = 2 AND c.scheduled_days >= $3)
		FROM cards c WHERE `+deckFilter(ctx), deckID, now, MatureDays).Scan(&out.DueNow, &out.NewAvailable, &out.ActiveCards,
		&out.Drafts, &out.Maturity.Learning, &out.Maturity.Young, &out.Maturity.Mature); err != nil {
		return Stats{}, fmt.Errorf("failed to count cards: %w", err)
	}
	out.Maturity.New = out.NewAvailable

	if out.RemainingToday, _, err = s.remaining(ctx, st, deckID, ModeAll, now); err != nil {
		return Stats{}, err
	}

	var reviewed30, recalled30 int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE l.reviewed_at >= $2),
		       count(*) FILTER (WHERE l.reviewed_at >= $3 AND (l.state_before->>'state')::int = 2),
		       count(*) FILTER (WHERE l.reviewed_at >= $3 AND (l.state_before->>'state')::int = 2 AND l.rating > 1)
		FROM review_logs l JOIN cards c ON c.id = l.card_id WHERE `+deckFilter(ctx),
		deckID, dayStart, now.AddDate(0, 0, -30)).Scan(&out.ReviewedToday, &reviewed30, &recalled30); err != nil {
		return Stats{}, fmt.Errorf("failed to count reviews: %w", err)
	}
	if reviewed30 > 0 {
		r := float64(recalled30) / float64(reviewed30)
		out.Retention30d = &r
	}

	// A card matured this week when a review moved its interval from below MatureDays to at least MatureDays.
	if err := s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT l.card_id)
		FROM review_logs l JOIN cards c ON c.id = l.card_id
		WHERE `+deckFilter(ctx)+` AND l.reviewed_at >= $2
		  AND (l.state_after->>'state')::int = 2
		  AND (l.state_after->>'due')::timestamptz - l.reviewed_at >= make_interval(days => $3)
		  AND ((l.state_before->>'state')::int <> 2
		       OR (l.state_before->>'due')::timestamptz - (l.state_before->>'last_review')::timestamptz < make_interval(days => $3))`,
		deckID, now.AddDate(0, 0, -7), MatureDays).Scan(&out.Maturity.MaturedWeek); err != nil {
		return Stats{}, fmt.Errorf("failed to count matured cards: %w", err)
	}

	if out.MemoryBank, err = s.memoryBank(ctx, deckID, now, NewScheduler(st.DesiredRetention, st.MaxIntervalDays)); err != nil {
		return Stats{}, err
	}

	out.History, err = s.dayCounts(ctx, `SELECT `+fmt.Sprintf(localDay, "l.reviewed_at")+` AS d, count(*)
		FROM review_logs l JOIN cards c ON c.id = l.card_id
		WHERE `+deckFilter(ctx)+` AND l.reviewed_at >= $2 GROUP BY d ORDER BY d`, deckID, now.AddDate(-1, 0, 0), st.Timezone, st.DayRolloverHour)
	if err != nil {
		return Stats{}, err
	}
	out.StreakDays = streak(out.History, dayStart)
	out.BestStreak = max(bestStreak(out.History), out.StreakDays)

	forecast, err := s.dayCounts(ctx, `SELECT `+fmt.Sprintf(localDay, "GREATEST(c.due, $2)")+` AS d, count(*)
		FROM cards c WHERE `+deckFilter(ctx)+` AND `+reviewable+` AND c.fsrs_state <> 0 AND c.due < $2 + make_interval(days => $5)
		GROUP BY d ORDER BY d`, deckID, now, st.Timezone, st.DayRolloverHour, forecastDays)
	if err != nil {
		return Stats{}, err
	}
	out.Forecast = fillDays(forecast, today, forecastDays)

	if out.RatingsByDay, err = s.ratingsByDay(ctx, deckID, dayStart, today, st.Timezone, st.DayRolloverHour); err != nil {
		return Stats{}, err
	}
	if out.RetentionWeekly, err = s.retentionWeekly(ctx, deckID, dayStart, st.Timezone, st.DayRolloverHour); err != nil {
		return Stats{}, err
	}
	return out, nil
}

// memoryBank sums the recall probability of every reviewed card.
//
// @param ctx request context.
// @param deckID deck filter.
// @param now evaluation time.
// @param sched scheduler holding the forgetting curve.
// @returns the rounded expected number of recalled cards.
func (s *Service) memoryBank(ctx context.Context, deckID string, now time.Time, sched *Scheduler) (int, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.fsrs_state, c.stability, c.last_review
		FROM cards c WHERE `+reviewable+` AND c.fsrs_state <> 0 AND c.last_review IS NOT NULL AND `+deckFilter(ctx), deckID)
	if err != nil {
		return 0, fmt.Errorf("failed to load card memory: %w", err)
	}
	defer rows.Close()
	var sum float64
	for rows.Next() {
		var sc card.Schedule
		var last time.Time
		if err := rows.Scan(&sc.State, &sc.Stability, &last); err != nil {
			return 0, fmt.Errorf("failed to scan card memory: %w", err)
		}
		sc.LastReview = &last
		if r := sched.Retrievability(sc, now); !math.IsNaN(r) {
			sum += r
		}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("failed to read card memory: %w", err)
	}
	return int(math.Round(sum)), nil
}

// ratingsByDay counts ratings per local day for the last ratingDays days, zero-filled.
//
// @param ctx request context.
// @param deckID deck filter.
// @param dayStart start of the current review day.
// @param today current review day as a date.
// @param tz settings time zone.
// @param rollover settings day rollover hour.
func (s *Service) ratingsByDay(ctx context.Context, deckID string, dayStart, today time.Time, tz string, rollover int) ([]DayRatings, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+fmt.Sprintf(localDay, "l.reviewed_at")+` AS d,
		       count(*) FILTER (WHERE l.rating = 1), count(*) FILTER (WHERE l.rating = 2),
		       count(*) FILTER (WHERE l.rating = 3), count(*) FILTER (WHERE l.rating = 4)
		FROM review_logs l JOIN cards c ON c.id = l.card_id
		WHERE `+deckFilter(ctx)+` AND l.reviewed_at >= $2 GROUP BY d`,
		deckID, dayStart.AddDate(0, 0, -(ratingDays-1)), tz, rollover)
	if err != nil {
		return nil, fmt.Errorf("failed to query ratings per day: %w", err)
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DayRatings, error) {
		var d time.Time
		var x DayRatings
		if err := r.Scan(&d, &x.Again, &x.Hard, &x.Good, &x.Easy); err != nil {
			return x, err
		}
		x.Date = d.Format(time.DateOnly)
		return x, nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan ratings per day: %w", err)
	}
	byDate := make(map[string]DayRatings, len(got))
	for _, x := range got {
		byDate[x.Date] = x
	}
	out := make([]DayRatings, ratingDays)
	for i := range out {
		date := today.AddDate(0, 0, i-(ratingDays-1)).Format(time.DateOnly)
		x := byDate[date]
		x.Date = date
		out[i] = x
	}
	return out, nil
}

// retentionWeekly computes the weekly recall rate of mature-card reviews (cards in review state).
//
// @param ctx request context.
// @param deckID deck filter.
// @param dayStart start of the current review day.
// @param tz settings time zone.
// @param rollover settings day rollover hour.
func (s *Service) retentionWeekly(ctx context.Context, deckID string, dayStart time.Time, tz string, rollover int) ([]WeekRetention, error) {
	rows, err := s.pool.Query(ctx, `SELECT date_trunc('week', (`+fmt.Sprintf(localDay, "l.reviewed_at")+`)::timestamp)::date AS w,
		       count(*), count(*) FILTER (WHERE l.rating > 1)
		FROM review_logs l JOIN cards c ON c.id = l.card_id
		WHERE `+deckFilter(ctx)+` AND (l.state_before->>'state')::int = 2 AND l.reviewed_at >= $2
		GROUP BY w ORDER BY w`, deckID, dayStart.AddDate(0, 0, -7*retentionWeeks), tz, rollover)
	if err != nil {
		return nil, fmt.Errorf("failed to query weekly retention: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (WeekRetention, error) {
		var w time.Time
		var x WeekRetention
		var recalled int
		if err := r.Scan(&w, &x.Reviews, &recalled); err != nil {
			return x, err
		}
		x.Week = w.Format(time.DateOnly)
		x.Rate = float64(recalled) / float64(x.Reviews)
		return x, nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan weekly retention: %w", err)
	}
	if out == nil {
		out = []WeekRetention{}
	}
	return out, nil
}

// dayCounts runs a (date, count) query.
func (s *Service) dayCounts(ctx context.Context, sql string, args ...any) ([]DayCount, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query day counts: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DayCount, error) {
		var d time.Time
		var dc DayCount
		if err := r.Scan(&d, &dc.Count); err != nil {
			return dc, err
		}
		dc.Date = d.Format(time.DateOnly)
		return dc, nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan day counts: %w", err)
	}
	if out == nil {
		out = []DayCount{}
	}
	return out, nil
}

// dateOf returns the calendar date of t as midnight UTC, so date arithmetic ignores DST.
func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// fillDays returns n consecutive days starting at from, taking counts from data and 0 elsewhere.
//
// @param data sparse day counts.
// @param from first date (midnight UTC).
// @param n number of days.
func fillDays(data []DayCount, from time.Time, n int) []DayCount {
	byDate := make(map[string]int, len(data))
	for _, d := range data {
		byDate[d.Date] = d.Count
	}
	out := make([]DayCount, n)
	for i := range out {
		date := from.AddDate(0, 0, i).Format(time.DateOnly)
		out[i] = DayCount{Date: date, Count: byDate[date]}
	}
	return out
}

// streak counts consecutive review days ending today (or yesterday, so an
// unfinished today does not break the streak).
//
// @param history days with at least one review, any order.
// @param dayStart start of the current review day (its date is "today").
func streak(history []DayCount, dayStart time.Time) int {
	days := make(map[string]bool, len(history))
	for _, h := range history {
		days[h.Date] = true
	}
	d := dateOf(dayStart)
	if !days[d.Format(time.DateOnly)] {
		d = d.AddDate(0, 0, -1)
	}
	n := 0
	for days[d.Format(time.DateOnly)] {
		n++
		d = d.AddDate(0, 0, -1)
	}
	return n
}

// bestStreak returns the longest run of consecutive review days in history.
//
// @param history days with at least one review, any order, dates as YYYY-MM-DD.
func bestStreak(history []DayCount) int {
	days := make(map[string]bool, len(history))
	for _, h := range history {
		days[h.Date] = true
	}
	best := 0
	for _, h := range history {
		d, err := time.Parse(time.DateOnly, h.Date)
		if err != nil {
			// Dates come from dayCounts, so this only guards against malformed input.
			continue
		}
		// Only start counting at the first day of a run.
		if days[d.AddDate(0, 0, -1).Format(time.DateOnly)] {
			continue
		}
		n := 0
		for days[d.Format(time.DateOnly)] {
			n++
			d = d.AddDate(0, 0, 1)
		}
		best = max(best, n)
	}
	return best
}
