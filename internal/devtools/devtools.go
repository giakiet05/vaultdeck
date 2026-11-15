// Package devtools creates and removes mock data for development. Its routes are only
// registered when OFS_DEV_TOOLS is enabled, and it can only delete decks flagged is_mock.
package devtools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/review"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// Errors returned by Service.
var (
	// ErrMockExists is returned by Create when mock data is already present.
	ErrMockExists = errors.New("mock data already exists")
	// ErrNameTaken is returned when a real deck already uses a mock deck's name.
	ErrNameTaken = errors.New("a deck with a mock deck name already exists")
)

// historyDays is how far back the simulated review history goes.
const historyDays = 90

// recentStreakDays are the last days before today that are never skipped, so the streak shows.
const recentStreakDays = 6

// Summary counts mock data.
type Summary struct {
	Decks   int `json:"decks"`
	Cards   int `json:"cards"`
	Reviews int `json:"reviews"`
}

// Service creates and deletes mock data.
type Service struct {
	pool     *pgxpool.Pool
	settings settings.Store
	log      *slog.Logger
	now      func() time.Time
	// seed makes the simulated history reproducible.
	seed uint64
}

// NewService builds the dev tools service.
//
// @param pool database pool.
// @param st settings store (time zone, rollover hour and retention drive the simulation).
// @param log logger.
// @param now clock (time.Now in production).
func NewService(pool *pgxpool.Pool, st settings.Store, log *slog.Logger, now func() time.Time) *Service {
	return &Service{pool: pool, settings: st, log: log, now: now, seed: 42}
}

// Status counts the mock decks, their cards and their review logs.
//
// @param ctx request context.
func (s *Service) Status(ctx context.Context) (Summary, error) {
	var sum Summary
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM decks WHERE is_mock),
		       (SELECT count(*) FROM cards c JOIN decks d ON d.id = c.deck_id WHERE d.is_mock),
		       (SELECT count(*) FROM review_logs l JOIN cards c ON c.id = l.card_id JOIN decks d ON d.id = c.deck_id WHERE d.is_mock)`).
		Scan(&sum.Decks, &sum.Cards, &sum.Reviews)
	if err != nil {
		return Summary{}, fmt.Errorf("failed to count mock data: %w", err)
	}
	return sum, nil
}

// Create inserts the mock decks, cards and drafts, then replays a simulated review
// history through the real review service so schedules and logs are consistent.
// A partial failure removes whatever mock data was created.
//
// @param ctx request context.
// @returns counts of what was created; ErrMockExists or ErrNameTaken on conflicts.
func (s *Service) Create(ctx context.Context) (Summary, error) {
	existing, err := s.Status(ctx)
	if err != nil {
		return Summary{}, err
	}
	if existing.Decks > 0 {
		return Summary{}, ErrMockExists
	}
	cardIDs, err := s.insertContent(ctx)
	if err == nil {
		err = s.simulate(ctx, cardIDs)
	}
	if err != nil {
		if _, cleanupErr := s.Delete(ctx); cleanupErr != nil {
			s.log.ErrorContext(ctx, "failed to clean up partial mock data", "error", cleanupErr)
		}
		return Summary{}, err
	}
	sum, err := s.Status(ctx)
	if err != nil {
		return Summary{}, err
	}
	s.log.InfoContext(ctx, "mock data created", "decks", sum.Decks, "cards", sum.Cards, "reviews", sum.Reviews)
	return sum, nil
}

// Delete removes every mock deck; cards, review logs and jobs cascade with them.
// Decks without the is_mock flag are never touched.
//
// @param ctx request context.
// @returns counts of what was deleted.
func (s *Service) Delete(ctx context.Context) (Summary, error) {
	sum, err := s.Status(ctx)
	if err != nil {
		return Summary{}, err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM decks WHERE is_mock`); err != nil {
		return Summary{}, fmt.Errorf("failed to delete mock decks: %w", err)
	}
	s.log.InfoContext(ctx, "mock data deleted", "decks", sum.Decks, "cards", sum.Cards, "reviews", sum.Reviews)
	return sum, nil
}

// insertContent creates the mock decks (flagged right away, so cleanup always finds them),
// their active cards and their drafts.
//
// @returns the IDs of the active cards, in content order.
func (s *Service) insertContent(ctx context.Context) ([]string, error) {
	decks := deck.NewPGStore(s.pool)
	cards := card.NewPGStore(s.pool)
	var active []string
	for _, md := range mockDecks {
		d, err := decks.Create(ctx, deck.Input{Name: md.Name, Description: md.Description})
		if errors.Is(err, deck.ErrNameTaken) {
			return nil, fmt.Errorf("%w: %q", ErrNameTaken, md.Name)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to create mock deck %q: %w", md.Name, err)
		}
		if _, err := s.pool.Exec(ctx, `UPDATE decks SET is_mock = true WHERE id = $1`, d.ID); err != nil {
			return nil, fmt.Errorf("failed to flag mock deck %q: %w", md.Name, err)
		}
		for _, in := range md.Cards {
			c, err := createCard(ctx, cards, d.ID, in)
			if err != nil {
				return nil, err
			}
			active = append(active, c.ID)
		}
		for _, in := range md.Drafts {
			c, err := createCard(ctx, cards, d.ID, in)
			if err != nil {
				return nil, err
			}
			if err := cards.SetStatus(ctx, c.ID, card.StatusDraft); err != nil {
				return nil, fmt.Errorf("failed to mark mock draft: %w", err)
			}
		}
	}
	return active, nil
}

// createCard validates and inserts one mock card.
func createCard(ctx context.Context, cards *card.PGStore, deckID string, in card.Input) (card.Card, error) {
	if err := in.Normalize(); err != nil {
		return card.Card{}, fmt.Errorf("invalid mock card %q: %w", in.Front, err)
	}
	c, err := cards.Create(ctx, deckID, in)
	if err != nil {
		return card.Card{}, fmt.Errorf("failed to create mock card: %w", err)
	}
	return c, nil
}

// simCard tracks one card during the simulation.
type simCard struct {
	id      string
	started bool
	due     time.Time
	// recall is this card's chance of being remembered when due, so some cards are "hard".
	recall float64
}

// simulate replays historyDays of study: on most days a few new cards are learned and
// due cards are reviewed. Ratings are random but weighted per card. Today is left
// unreviewed so the dashboard shows a queue.
//
// @param ctx request context.
// @param ids active mock card IDs.
func (s *Service) simulate(ctx context.Context, ids []string) error {
	st, err := s.settings.Get(ctx)
	if err != nil {
		return fmt.Errorf("failed to load settings: %w", err)
	}
	rng := rand.New(rand.NewPCG(s.seed, s.seed^0x9e3779b97f4a7c15))
	cards := make([]*simCard, len(ids))
	for i, id := range ids {
		cards[i] = &simCard{id: id, recall: 0.72 + rng.Float64()*0.25}
	}
	rng.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })

	var clock time.Time
	rv := review.NewService(s.pool, s.settings, llm.Unconfigured{}, func() time.Time { return clock })
	rate := func(c *simCard, r review.Rating) error {
		next, err := rv.Rate(ctx, c.id, r)
		if err != nil {
			return fmt.Errorf("failed to replay mock review: %w", err)
		}
		c.started, c.due = true, next.Due
		clock = clock.Add(time.Duration(15+rng.IntN(60)) * time.Second)
		return nil
	}

	// Leave about a fifth of the cards new so the queue still has new cards today.
	maxStarted := len(cards) * 4 / 5
	started := 0
	today := st.DayStart(s.now())
	for day := historyDays; day >= 1; day-- {
		if day > recentStreakDays && rng.Float64() < 0.2 {
			continue
		}
		// Somewhere between 08:00 and 20:00 of that review day.
		clock = today.AddDate(0, 0, -day).Add(time.Duration(4+rng.IntN(12))*time.Hour + time.Duration(rng.IntN(60))*time.Minute)

		var relearn []*simCard
		reviewed := 0
		for _, c := range cards {
			if !c.started || c.due.After(clock) {
				continue
			}
			reviewed++
			r := dueRating(rng, c.recall)
			if err := rate(c, r); err != nil {
				return err
			}
			if r == review.Again {
				relearn = append(relearn, c)
			}
		}
		// New cards are spread over the whole history so the deck has young and mature cards,
		// and the last days always see some study so the streak survives.
		target := maxStarted * (historyDays - day + 1) / historyDays
		if day <= recentStreakDays && reviewed == 0 {
			target = max(target, started+1)
		}
		for started < min(target, maxStarted) {
			c := cards[started]
			started++
			r := newRating(rng)
			if err := rate(c, r); err != nil {
				return err
			}
			if r == review.Again || r == review.Hard {
				relearn = append(relearn, c)
			}
		}
		// Later in the session the forgotten and shaky cards come back once more.
		clock = clock.Add(10 * time.Minute)
		for _, c := range relearn {
			r := review.Good
			if rng.Float64() < 0.25 {
				r = review.Hard
			}
			if err := rate(c, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// dueRating picks the rating of a due review: Again with probability 1-recall, otherwise mostly Good.
func dueRating(rng *rand.Rand, recall float64) review.Rating {
	if rng.Float64() > recall {
		return review.Again
	}
	switch x := rng.Float64(); {
	case x < 0.15:
		return review.Hard
	case x < 0.85:
		return review.Good
	default:
		return review.Easy
	}
}

// newRating picks the first rating of a new card.
func newRating(rng *rand.Rand) review.Rating {
	switch x := rng.Float64(); {
	case x < 0.2:
		return review.Again
	case x < 0.35:
		return review.Hard
	case x < 0.9:
		return review.Good
	default:
		return review.Easy
	}
}
