// Package deck manages decks: named groups of note sources with their own options.
package deck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/database"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// ErrNotFound is returned when a deck does not exist.
var ErrNotFound = errors.New("deck not found")

// ErrNameTaken is returned when another deck already uses the name (case-insensitive).
var ErrNameTaken = errors.New("deck name already taken")

// Counts summarizes a deck's content.
type Counts struct {
	Notes   int `json:"notes"`
	Drafts  int `json:"drafts"`
	Active  int `json:"active"`
	Stale   int `json:"stale"`
	New     int `json:"new"`
	DueNow  int `json:"due_now"`
	Pending int `json:"pending_notes"` // notes that are new, changed or deleted since the last sync
	// Mature counts reviewable cards whose interval is at least 21 days (review.MatureDays).
	Mature int `json:"mature"`
}

// Deck is a deck with its overrides and counts.
type Deck struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Options     settings.DeckOverrides `json:"options"`
	NeedsSync   bool                   `json:"needs_sync"`
	IsMock      bool                   `json:"is_mock"` // created by the development mock-data tool
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`
	Counts      Counts                 `json:"counts"`
}

// Input is the writable part of a deck.
type Input struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Options     settings.DeckOverrides `json:"options"`
}

// Normalize trims fields and validates the input.
//
// @returns a 1-line description of the first problem found, or nil.
func (in *Input) Normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.Name == "" || len(in.Name) > 100 {
		return errors.New("name must be 1-100 characters")
	}
	if len(in.Description) > 1000 {
		return errors.New("description must be at most 1000 characters")
	}
	if err := in.Options.Validate(); err != nil {
		return fmt.Errorf("invalid options: %w", err)
	}
	return nil
}

// Store persists decks.
type Store interface {
	List(ctx context.Context) ([]Deck, error)
	Get(ctx context.Context, id string) (Deck, error)
	Create(ctx context.Context, in Input) (Deck, error)
	Update(ctx context.Context, id string, in Input) (Deck, error)
	Delete(ctx context.Context, id string) error
}

// PGStore is the PostgreSQL implementation of Store.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore builds a PGStore.
//
// @param pool database pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

// selectDeck reads decks with their counts in one query.
const selectDeck = `
SELECT d.id, d.name, d.description, d.options, d.needs_sync, d.is_mock, d.created_at, d.updated_at,
  (SELECT count(*) FROM deck_notes dn JOIN notes n ON n.id = dn.note_id
     WHERE dn.deck_id = d.id AND n.deleted_at IS NULL),
  (SELECT count(*) FROM cards c WHERE c.deck_id = d.id AND c.status = 'draft'),
  (SELECT count(*) FROM cards c WHERE c.deck_id = d.id AND c.status = 'active'),
  (SELECT count(*) FROM cards c WHERE c.deck_id = d.id AND c.status = 'stale'),
  (SELECT count(*) FROM cards c WHERE c.deck_id = d.id AND c.status IN ('active','stale') AND c.fsrs_state = 0),
  (SELECT count(*) FROM cards c WHERE c.deck_id = d.id AND c.status IN ('active','stale') AND c.fsrs_state <> 0 AND c.due <= now()),
  (SELECT count(*) FROM deck_notes dn WHERE dn.deck_id = d.id AND dn.status <> 'unchanged'),
  (SELECT count(*) FROM cards c WHERE c.deck_id = d.id AND c.status IN ('active','stale') AND c.fsrs_state = 2 AND c.scheduled_days >= 21)
FROM decks d`

// scanDeck reads one row produced by selectDeck.
func scanDeck(row pgx.Row) (Deck, error) {
	var d Deck
	var opts []byte
	c := &d.Counts
	if err := row.Scan(&d.ID, &d.Name, &d.Description, &opts, &d.NeedsSync, &d.IsMock, &d.CreatedAt, &d.UpdatedAt,
		&c.Notes, &c.Drafts, &c.Active, &c.Stale, &c.New, &c.DueNow, &c.Pending, &c.Mature); err != nil {
		return Deck{}, err
	}
	if err := json.Unmarshal(opts, &d.Options); err != nil {
		return Deck{}, fmt.Errorf("failed to decode options of deck %s: %w", d.ID, err)
	}
	return d, nil
}

// List implements Store.
func (s *PGStore) List(ctx context.Context) ([]Deck, error) {
	rows, err := s.pool.Query(ctx, selectDeck+` WHERE `+account.Predicate(ctx, "d.user_id")+` ORDER BY lower(d.name)`)
	if err != nil {
		return nil, fmt.Errorf("failed to list decks: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Deck, error) { return scanDeck(r) })
	if err != nil {
		return nil, fmt.Errorf("failed to scan decks: %w", err)
	}
	return out, nil
}

// Get implements Store.
func (s *PGStore) Get(ctx context.Context, id string) (Deck, error) {
	d, err := scanDeck(s.pool.QueryRow(ctx, selectDeck+` WHERE d.id = $1 AND `+account.Predicate(ctx, "d.user_id"), id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Deck{}, ErrNotFound
	}
	if err != nil {
		return Deck{}, fmt.Errorf("failed to get deck %s: %w", id, err)
	}
	return d, nil
}

// Create implements Store.
func (s *PGStore) Create(ctx context.Context, in Input) (Deck, error) {
	opts, err := json.Marshal(in.Options)
	if err != nil {
		return Deck{}, fmt.Errorf("failed to encode options: %w", err)
	}
	var id string
	err = s.pool.QueryRow(ctx,
		`INSERT INTO decks (name, description, options,user_id) VALUES ($1, $2, $3,$4) RETURNING id`,
		in.Name, in.Description, opts, account.ID(ctx)).Scan(&id)
	if database.IsUniqueViolation(err) {
		return Deck{}, ErrNameTaken
	}
	if err != nil {
		return Deck{}, fmt.Errorf("failed to create deck: %w", err)
	}
	return s.Get(ctx, id)
}

// Update implements Store.
func (s *PGStore) Update(ctx context.Context, id string, in Input) (Deck, error) {
	opts, err := json.Marshal(in.Options)
	if err != nil {
		return Deck{}, fmt.Errorf("failed to encode options: %w", err)
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE decks SET name = $2, description = $3, options = $4, updated_at = now() WHERE id = $1 AND `+account.Predicate(ctx, "user_id"),
		id, in.Name, in.Description, opts)
	if database.IsUniqueViolation(err) {
		return Deck{}, ErrNameTaken
	}
	if err != nil {
		return Deck{}, fmt.Errorf("failed to update deck %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return Deck{}, ErrNotFound
	}
	return s.Get(ctx, id)
}

// Delete implements Store. Cards, sources, memberships and jobs cascade.
func (s *PGStore) Delete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM decks WHERE id = $1 AND `+account.Predicate(ctx, "user_id"), id)
	if err != nil {
		return fmt.Errorf("failed to delete deck %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
