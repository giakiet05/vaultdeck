// Package review schedules cards with FSRS, serves the review queue and computes stats.
package review

import (
	"time"

	fsrs "github.com/open-spaced-repetition/go-fsrs/v3"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
)

// Rating is the user's answer: 1 Again, 2 Hard, 3 Good, 4 Easy.
type Rating int

// Ratings in FSRS order.
const (
	Again Rating = 1
	Hard  Rating = 2
	Good  Rating = 3
	Easy  Rating = 4
)

// Valid reports whether r is 1-4.
func (r Rating) Valid() bool { return r >= Again && r <= Easy }

// Scheduler wraps go-fsrs with the user's retention and interval settings.
type Scheduler struct {
	f *fsrs.FSRS
}

// NewScheduler builds a scheduler.
//
// @param retention desired recall probability (0.7-0.99).
// @param maxIntervalDays longest allowed interval.
func NewScheduler(retention float64, maxIntervalDays int) *Scheduler {
	p := fsrs.DefaultParam()
	p.RequestRetention = retention
	p.MaximumInterval = float64(maxIntervalDays)
	return &Scheduler{f: fsrs.NewFSRS(p)}
}

// toFSRS converts our stored schedule to a go-fsrs card.
func toFSRS(s card.Schedule) fsrs.Card {
	c := fsrs.Card{
		Due:           s.Due,
		Stability:     s.Stability,
		Difficulty:    s.Difficulty,
		ElapsedDays:   uint64(max(0, s.ElapsedDays)),
		ScheduledDays: uint64(max(0, s.ScheduledDays)),
		Reps:          uint64(max(0, s.Reps)),
		Lapses:        uint64(max(0, s.Lapses)),
		State:         fsrs.State(s.State),
	}
	if s.LastReview != nil {
		c.LastReview = *s.LastReview
	}
	return c
}

// fromFSRS converts a go-fsrs card back to our schedule.
func fromFSRS(c fsrs.Card) card.Schedule {
	s := card.Schedule{
		State:         int(c.State),
		Due:           c.Due,
		Stability:     c.Stability,
		Difficulty:    c.Difficulty,
		ElapsedDays:   int(c.ElapsedDays),
		ScheduledDays: int(c.ScheduledDays),
		Reps:          int(c.Reps),
		Lapses:        int(c.Lapses),
	}
	if !c.LastReview.IsZero() {
		lr := c.LastReview
		s.LastReview = &lr
	}
	return s
}

// Rate applies a rating at now.
//
// @param s current schedule.
// @param now review time.
// @param r the rating.
// @returns the next schedule.
func (sc *Scheduler) Rate(s card.Schedule, now time.Time, r Rating) card.Schedule {
	return fromFSRS(sc.f.Next(toFSRS(s), now, fsrs.Rating(r)).Card)
}

// Preview returns the next due time for each rating, shown on the answer buttons.
//
// @param s current schedule.
// @param now review time.
func (sc *Scheduler) Preview(s card.Schedule, now time.Time) map[Rating]time.Time {
	log := sc.f.Repeat(toFSRS(s), now)
	out := make(map[Rating]time.Time, 4)
	for _, r := range []Rating{Again, Hard, Good, Easy} {
		out[r] = log[fsrs.Rating(r)].Card.Due
	}
	return out
}

// Retrievability is the estimated probability of recalling the card at now (0 for new cards).
//
// @param s current schedule.
// @param now evaluation time.
func (sc *Scheduler) Retrievability(s card.Schedule, now time.Time) float64 {
	return sc.f.GetRetrievability(toFSRS(s), now)
}
