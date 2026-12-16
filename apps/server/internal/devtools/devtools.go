// Package devtools creates and removes mock data for development. Its routes are only
// registered when APP_MODE=dev is enabled, and it can only delete decks flagged is_mock.
package devtools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/vaultdeck/internal/account"
	"github.com/giakiet05/vaultdeck/internal/card"
	"github.com/giakiet05/vaultdeck/internal/deck"
	"github.com/giakiet05/vaultdeck/internal/llm"
	"github.com/giakiet05/vaultdeck/internal/review"
	"github.com/giakiet05/vaultdeck/internal/settings"
	"github.com/giakiet05/vaultdeck/internal/source"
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

// Status counts the mock decks, their cards and their review logs for the active account.
//
// @param ctx request context carrying the account ID.
// @returns summary counts of mock records belonging to the active account.
func (s *Service) Status(ctx context.Context) (Summary, error) {
	uid := account.ID(ctx)
	var sum Summary
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM decks WHERE is_mock AND user_id = $1),
		       (SELECT count(*) FROM cards c JOIN decks d ON d.id = c.deck_id WHERE d.is_mock AND d.user_id = $1),
		       (SELECT count(*) FROM review_logs l JOIN cards c ON c.id = l.card_id JOIN decks d ON d.id = c.deck_id WHERE d.is_mock AND d.user_id = $1)`, uid).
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

// Reset deletes existing mock decks for the active account and generates a fresh mock set.
//
// @param ctx request context.
// @returns summary counts of the newly created mock records.
func (s *Service) Reset(ctx context.Context) (Summary, error) {
	if _, err := s.Delete(ctx); err != nil {
		return Summary{}, err
	}
	return s.Create(ctx)
}

// mockVaultID derives a deterministic per-account UUID for a mock vault key so multiple
// accounts never collide and Delete can remove only mock vaults without touching real ones.
func mockVaultID(userID, key string) string {
	sum := sha256.Sum256([]byte("vaultdeck:mock-vault:" + userID + ":" + key))
	// Set RFC 4122 version 5 and variant bits so UUID validators accept it cleanly.
	sum[6] = (sum[6] & 0x0f) | 0x50
	sum[8] = (sum[8] & 0x3f) | 0x80
	h := hex.EncodeToString(sum[:16])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

// Delete removes every mock deck and deterministic mock vault owned by the active account.
// Cards, review logs, jobs, sources and mock notes cascade. Real decks and real vaults are never touched.
//
// @param ctx request context.
// @returns counts of what was deleted.
func (s *Service) Delete(ctx context.Context) (Summary, error) {
	uid := account.ID(ctx)
	sum, err := s.Status(ctx)
	if err != nil {
		return Summary{}, err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM decks WHERE is_mock AND user_id = $1`, uid); err != nil {
		return Summary{}, fmt.Errorf("failed to delete mock decks: %w", err)
	}
	vaultIDs := make([]string, 0, len(mockVaults))
	for _, mv := range mockVaults {
		vaultIDs = append(vaultIDs, mockVaultID(uid, mv.Key))
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM vaults WHERE id = ANY($1::uuid[]) AND user_id = $2`, vaultIDs, uid); err != nil {
		return Summary{}, fmt.Errorf("failed to delete mock vaults: %w", err)
	}
	s.log.InfoContext(ctx, "mock data deleted", "decks", sum.Decks, "cards", sum.Cards, "reviews", sum.Reviews)
	return sum, nil
}

// insertContent creates the mock vaults, nested folders/notes, mock decks, deck sources,
// generation jobs, active cards (linked to mock notes) and drafts.
//
// @returns the IDs of the active cards, in content order.
func (s *Service) insertContent(ctx context.Context) ([]string, error) {
	uid := account.ID(ctx)
	decks := deck.NewPGStore(s.pool)
	cards := card.NewPGStore(s.pool)
	sources := source.NewPGStore(s.pool)

	// 1. Create mock vaults and their synced notes.
	vaultIDByKey := make(map[string]string, len(mockVaults))
	noteStatusByID := make(map[string]string)
	for _, mv := range mockVaults {
		vid := mockVaultID(uid, mv.Key)
		vaultIDByKey[mv.Key] = vid
		if err := sources.EnsureVault(ctx, vid, mv.Name); err != nil {
			return nil, fmt.Errorf("failed to create mock vault %q: %w", mv.Name, err)
		}
		for _, mn := range mv.Notes {
			sum := sha256.Sum256([]byte(mn.Content))
			var noteID string
			if err := s.pool.QueryRow(ctx, `
				INSERT INTO notes (vault_id, path, sha256, content)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (vault_id, path) WHERE deleted_at IS NULL
				DO UPDATE SET sha256 = EXCLUDED.sha256, content = EXCLUDED.content, updated_at = now()
				RETURNING id`, vid, mn.Path, sum[:], mn.Content).Scan(&noteID); err != nil {
				return nil, fmt.Errorf("failed to insert mock note %q: %w", mn.Path, err)
			}
			noteStatusByID[noteID] = mn.Status
		}
	}

	// 2. Create mock decks, attach sources, seed generation jobs, and link cards to notes.
	now := s.now().UTC()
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

		for _, ms := range md.Sources {
			vid := vaultIDByKey[ms.VaultKey]
			if _, err := sources.AddSource(ctx, source.Source{
				DeckID:  d.ID,
				VaultID: vid,
				Kind:    ms.Kind,
				Path:    ms.Path,
			}, nil); err != nil {
				return nil, fmt.Errorf("failed to attach mock source %q to %q: %w", ms.Path, md.Name, err)
			}
		}

		// Apply realistic per-note statuses (new / changed / unchanged) and refresh needs_sync.
		deckNotes, err := sources.ListDeckNotes(ctx, d.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to list mock deck notes: %w", err)
		}
		var noteIDs []string
		hasPending := false
		for _, dn := range deckNotes {
			noteIDs = append(noteIDs, dn.ID)
			st := noteStatusByID[dn.ID]
			if st == "" {
				st = "unchanged"
			}
			if st != "unchanged" {
				hasPending = true
			}
			if _, err := s.pool.Exec(ctx, `
				UPDATE deck_notes SET status = $3,
				  last_generated_sha256 = CASE WHEN $3 = 'unchanged' THEN (SELECT sha256 FROM notes WHERE id = $2) ELSE last_generated_sha256 END
				WHERE deck_id = $1 AND note_id = $2`, d.ID, dn.ID, st); err != nil {
				return nil, fmt.Errorf("failed to set mock note status: %w", err)
			}
		}
		if _, err := s.pool.Exec(ctx, `UPDATE decks SET needs_sync = $2 WHERE id = $1`, d.ID, hasPending); err != nil {
			return nil, fmt.Errorf("failed to update mock deck needs_sync: %w", err)
		}

		// Seed recent generation jobs so Deck Overview shows history.
		noteCount := max(1, len(noteIDs))
		for _, j := range []struct {
			status        string
			notesDone     int
			notesTotal    int
			cardsCreated  int
			tokensIn      int
			tokensOut     int
			errMsg        *string
			ago           time.Duration
		}{
			{"done", noteCount, noteCount, len(md.Cards) / 2, 3420, 1480, nil, 2 * time.Hour},
			{"done", noteCount, noteCount, len(md.Cards) - len(md.Cards)/2, 4190, 1960, nil, 72 * time.Hour},
		} {
			created := now.Add(-j.ago)
			finished := created.Add(14 * time.Second)
			if _, err := s.pool.Exec(ctx, `
				INSERT INTO generation_jobs (deck_id, status, notes_total, notes_done, cards_created, tokens_in, tokens_out, error, created_at, started_at, finished_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9, $10)`,
				d.ID, j.status, j.notesTotal, j.notesDone, j.cardsCreated, j.tokensIn, j.tokensOut, j.errMsg, created, finished); err != nil {
				return nil, fmt.Errorf("failed to insert mock generation job: %w", err)
			}
		}

		for i, in := range md.Cards {
			c, err := createCard(ctx, cards, d.ID, in)
			if err != nil {
				return nil, err
			}
			if len(noteIDs) > 0 {
				nid := noteIDs[i%len(noteIDs)]
				if _, err := s.pool.Exec(ctx, `UPDATE cards SET note_id = $2 WHERE id = $1`, c.ID, nid); err != nil {
					return nil, fmt.Errorf("failed to link mock card to note: %w", err)
				}
			}
			active = append(active, c.ID)
		}
		for i, in := range md.Drafts {
			c, err := createCard(ctx, cards, d.ID, in)
			if err != nil {
				return nil, err
			}
			if len(noteIDs) > 0 {
				nid := noteIDs[i%len(noteIDs)]
				if _, err := s.pool.Exec(ctx, `UPDATE cards SET note_id = $2 WHERE id = $1`, c.ID, nid); err != nil {
					return nil, fmt.Errorf("failed to link mock draft to note: %w", err)
				}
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
