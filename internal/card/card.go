// Package card stores flashcards and exposes card CRUD plus draft approval.
package card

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

// Card statuses.
const (
	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusStale    = "stale"
	StatusArchived = "archived"
)

// ErrNotFound is returned when a card does not exist.
var ErrNotFound = errors.New("card not found")

// ErrDeckNotFound is returned when creating a card in a missing deck.
var ErrDeckNotFound = errors.New("deck not found")

// Data holds type-specific card fields (stored as JSONB).
type Data struct {
	// Options are MCQ choices.
	Options []string `json:"options,omitempty"`
	// AnswerIndex is the correct MCQ option.
	AnswerIndex *int `json:"answer_index,omitempty"`
	// Variations are alternative fronts shown at random during review.
	Variations []string `json:"variations,omitempty"`
	// Reversed is true for the back->front half of a reversed pair.
	Reversed bool `json:"reversed,omitempty"`
	// Rubric lists the key points a challenge answer must cover (challenge only).
	Rubric []string `json:"rubric,omitempty"`
}

// Rubric limits for challenge cards.
const (
	MinRubricPoints = 2
	MaxRubricPoints = 6
	MaxRubricLen    = 500
)

// Schedule is the FSRS state of a card.
type Schedule struct {
	State         int        `json:"state"`
	Due           time.Time  `json:"due"`
	Stability     float64    `json:"stability"`
	Difficulty    float64    `json:"difficulty"`
	ElapsedDays   int        `json:"elapsed_days"`
	ScheduledDays int        `json:"scheduled_days"`
	Reps          int        `json:"reps"`
	Lapses        int        `json:"lapses"`
	LastReview    *time.Time `json:"last_review"`
}

// Card is a flashcard with its source note and schedule.
type Card struct {
	ID        string            `json:"id"`
	DeckID    string            `json:"deck_id"`
	NoteID    *string           `json:"note_id"`
	NotePath  *string           `json:"note_path"`
	VaultName *string           `json:"vault_name"`
	PairID    *string           `json:"pair_id"`
	Type      settings.CardType `json:"type"`
	Front     string            `json:"front"`
	Back      string            `json:"back"`
	Data      Data              `json:"data"`
	Tags      []string          `json:"tags"`
	Status    string            `json:"status"`
	Schedule  Schedule          `json:"schedule"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// Input is the editable part of a card.
type Input struct {
	Type  settings.CardType `json:"type"`
	Front string            `json:"front"`
	Back  string            `json:"back"`
	Data  Data              `json:"data"`
	Tags  []string          `json:"tags"`
}

// Normalize trims and validates a card edit.
//
// @returns a description of the first problem, or nil.
func (in *Input) Normalize() error {
	in.Front = strings.TrimSpace(in.Front)
	in.Back = strings.TrimSpace(in.Back)
	if in.Tags == nil {
		in.Tags = []string{}
	}
	switch {
	case !in.Type.Valid():
		return fmt.Errorf("type must be one of basic, cloze, mcq, reversed, challenge")
	case in.Front == "" || len(in.Front) > 4000:
		return errors.New("front must be 1-4000 characters")
	case len(in.Back) > 8000:
		return errors.New("back must be at most 8000 characters")
	case len(in.Tags) > 10:
		return errors.New("at most 10 tags")
	}
	if in.Type != settings.CardChallenge {
		in.Data.Rubric = nil
	}
	switch in.Type {
	case settings.CardMCQ:
		if len(in.Data.Options) < 2 || len(in.Data.Options) > 6 {
			return errors.New("mcq needs 2-6 options")
		}
		if in.Data.AnswerIndex == nil || *in.Data.AnswerIndex < 0 || *in.Data.AnswerIndex >= len(in.Data.Options) {
			return errors.New("mcq answer_index must point at an option")
		}
	case settings.CardCloze:
		if !strings.Contains(in.Front, "{{") || !strings.Contains(in.Front, "}}") {
			return errors.New("cloze front needs at least one {{deletion}}")
		}
	case settings.CardChallenge:
		if in.Back == "" {
			return errors.New("challenge needs a reference answer")
		}
		rubric := make([]string, 0, len(in.Data.Rubric))
		for _, p := range in.Data.Rubric {
			if p = strings.TrimSpace(p); p != "" {
				rubric = append(rubric, p)
			}
		}
		if len(rubric) < MinRubricPoints || len(rubric) > MaxRubricPoints {
			return fmt.Errorf("challenge needs %d-%d rubric points", MinRubricPoints, MaxRubricPoints)
		}
		for _, p := range rubric {
			if len([]rune(p)) > MaxRubricLen {
				return fmt.Errorf("rubric points must be at most %d characters", MaxRubricLen)
			}
		}
		in.Data.Rubric = rubric
	default:
		if in.Back == "" {
			return errors.New("back must not be empty")
		}
	}
	return nil
}

// Filter selects cards in List.
type Filter struct {
	DeckID string
	NoteID string
	Status string
	Type   string
	Query  string
	Limit  int
	Offset int
}

// Page is a page of cards with the total match count.
type Page struct {
	Cards []Card `json:"cards"`
	Total int    `json:"total"`
}

// PGStore is the PostgreSQL card store.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore builds a PGStore.
//
// @param pool database pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

// selectCard reads cards with their note path and vault name.
const selectCard = `
SELECT c.id, c.deck_id, c.note_id, n.path, v.name, c.pair_id, c.type, c.front, c.back, c.data, c.tags, c.status,
       c.fsrs_state, c.due, c.stability, c.difficulty, c.elapsed_days, c.scheduled_days, c.reps, c.lapses, c.last_review,
       c.created_at, c.updated_at
FROM cards c LEFT JOIN notes n ON n.id = c.note_id LEFT JOIN vaults v ON v.id = n.vault_id`

// ScanCard reads one row produced by selectCard. Exported for the review package.
//
// @param row a pgx row.
func ScanCard(row pgx.Row) (Card, error) {
	var c Card
	var data []byte
	s := &c.Schedule
	if err := row.Scan(&c.ID, &c.DeckID, &c.NoteID, &c.NotePath, &c.VaultName, &c.PairID, &c.Type, &c.Front, &c.Back,
		&data, &c.Tags, &c.Status, &s.State, &s.Due, &s.Stability, &s.Difficulty, &s.ElapsedDays, &s.ScheduledDays,
		&s.Reps, &s.Lapses, &s.LastReview, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return Card{}, err
	}
	if err := json.Unmarshal(data, &c.Data); err != nil {
		return Card{}, fmt.Errorf("failed to decode data of card %s: %w", c.ID, err)
	}
	return c, nil
}

// SelectCardSQL exposes the card projection for other packages' queries.
const SelectCardSQL = selectCard

// List returns cards matching f, newest first.
//
// @param ctx request context.
// @param f filter; Limit defaults to 50 (max 500).
func (s *PGStore) List(ctx context.Context, f Filter) (Page, error) {
	where := []string{account.DeckPredicate(ctx, "c.deck_id")}
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.DeckID != "" {
		add("c.deck_id = $%d", f.DeckID)
	}
	if f.NoteID != "" {
		add("c.note_id = $%d", f.NoteID)
	}
	if f.Status != "" {
		add("c.status = $%d", f.Status)
	} else {
		where = append(where, "c.status <> 'archived'")
	}
	if f.Type != "" {
		add("c.type = $%d", f.Type)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		add("c.search @@ plainto_tsquery('simple', $%d)", q)
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 50
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM cards c`+cond, args...).Scan(&total); err != nil {
		return Page{}, fmt.Errorf("failed to count cards: %w", err)
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, selectCard+cond+fmt.Sprintf(` ORDER BY c.created_at DESC, c.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return Page{}, fmt.Errorf("failed to list cards: %w", err)
	}
	cards, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Card, error) { return ScanCard(r) })
	if err != nil {
		return Page{}, fmt.Errorf("failed to scan cards: %w", err)
	}
	if cards == nil {
		cards = []Card{}
	}
	return Page{Cards: cards, Total: total}, nil
}

// Get returns one card.
//
// @param ctx request context.
// @param id card ID.
// @returns ErrNotFound if missing.
func (s *PGStore) Get(ctx context.Context, id string) (Card, error) {
	if err := account.Require(ctx, s.pool, "card", id); err != nil {
		return Card{}, err
	}
	c, err := ScanCard(s.pool.QueryRow(ctx, selectCard+` WHERE c.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, ErrNotFound
	}
	if err != nil {
		return Card{}, fmt.Errorf("failed to get card %s: %w", id, err)
	}
	return c, nil
}

// Create adds a manual card; it is active (ready for review) immediately.
//
// @param ctx request context.
// @param deckID target deck.
// @param in validated input.
func (s *PGStore) Create(ctx context.Context, deckID string, in Input) (Card, error) {
	if err := account.Require(ctx, s.pool, "deck", deckID); err != nil {
		return Card{}, err
	}
	if in.Tags == nil {
		// The column is NOT NULL; callers that skip Normalize must not break inserts.
		in.Tags = []string{}
	}
	data, err := json.Marshal(in.Data)
	if err != nil {
		return Card{}, fmt.Errorf("failed to encode card data: %w", err)
	}
	var id string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO cards (deck_id, type, front, back, data, tags, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'active') RETURNING id`,
		deckID, in.Type, in.Front, in.Back, data, in.Tags).Scan(&id)
	if database.IsForeignKeyViolation(err) {
		return Card{}, ErrDeckNotFound
	}
	if err != nil {
		return Card{}, fmt.Errorf("failed to create card: %w", err)
	}
	return s.Get(ctx, id)
}

// Update replaces a card's content (not its schedule or status).
//
// @param ctx request context.
// @param id card ID.
// @param in validated input.
func (s *PGStore) Update(ctx context.Context, id string, in Input) (Card, error) {
	if err := account.Require(ctx, s.pool, "card", id); err != nil {
		return Card{}, err
	}
	if in.Tags == nil {
		// The column is NOT NULL; callers that skip Normalize must not break inserts.
		in.Tags = []string{}
	}
	data, err := json.Marshal(in.Data)
	if err != nil {
		return Card{}, fmt.Errorf("failed to encode card data: %w", err)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE cards SET type = $2, front = $3, back = $4, data = $5, tags = $6, updated_at = now() WHERE id = $1`,
		id, in.Type, in.Front, in.Back, data, in.Tags)
	if err != nil {
		return Card{}, fmt.Errorf("failed to update card %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return Card{}, ErrNotFound
	}
	return s.Get(ctx, id)
}

// Delete removes a card and its review history.
//
// @param ctx request context.
// @param id card ID.
func (s *PGStore) Delete(ctx context.Context, id string) error {
	if err := account.Require(ctx, s.pool, "card", id); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM cards WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete card %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetStatus moves a card to another status (e.g. archive/unarchive).
//
// @param ctx request context.
// @param id card ID.
// @param status one of active, archived.
func (s *PGStore) SetStatus(ctx context.Context, id, status string) error {
	if err := account.Require(ctx, s.pool, "card", id); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE cards SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return fmt.Errorf("failed to set status of card %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ApproveDrafts activates drafts of a deck (all, or only ids plus their reversed
// partners) and archives the stale cards of every note whose drafts were approved,
// keeping their review history.
//
// @param ctx request context.
// @param deckID deck ID.
// @param ids draft IDs; empty approves every draft of the deck.
// @returns the number of approved cards and archived stale cards.
func (s *PGStore) ApproveDrafts(ctx context.Context, deckID string, ids []string) (approved, archived int, err error) {
	if err := account.Require(ctx, s.pool, "deck", deckID); err != nil {
		return 0, 0, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		sel := `deck_id = $1 AND status = 'draft'`
		args := []any{deckID}
		if len(ids) > 0 {
			sel += ` AND (id = ANY($2::uuid[]) OR pair_id IN (SELECT pair_id FROM cards WHERE id = ANY($2::uuid[]) AND pair_id IS NOT NULL))`
			args = append(args, ids)
		}
		rows, err := tx.Query(ctx, `UPDATE cards SET status = 'active', due = now(), updated_at = now() WHERE `+sel+` RETURNING note_id`, args...)
		if err != nil {
			return fmt.Errorf("failed to approve drafts: %w", err)
		}
		notes, err := pgx.CollectRows(rows, pgx.RowTo[*string])
		if err != nil {
			return fmt.Errorf("failed to scan approved drafts: %w", err)
		}
		approved = len(notes)
		var noteIDs []string
		for _, n := range notes {
			if n != nil {
				noteIDs = append(noteIDs, *n)
			}
		}
		if len(noteIDs) == 0 {
			return nil
		}
		tag, err := tx.Exec(ctx, `UPDATE cards SET status = 'archived', updated_at = now()
			WHERE deck_id = $1 AND status = 'stale' AND note_id = ANY($2::uuid[])`, deckID, noteIDs)
		if err != nil {
			return fmt.Errorf("failed to archive stale cards: %w", err)
		}
		archived = int(tag.RowsAffected())
		return nil
	})
	return approved, archived, err
}

// RejectDrafts deletes drafts of a deck (all, or only ids plus their reversed partners).
//
// @param ctx request context.
// @param deckID deck ID.
// @param ids draft IDs; empty rejects every draft.
// @returns the number of deleted drafts.
func (s *PGStore) RejectDrafts(ctx context.Context, deckID string, ids []string) (int, error) {
	if err := account.Require(ctx, s.pool, "deck", deckID); err != nil {
		return 0, err
	}
	sel := `deck_id = $1 AND status = 'draft'`
	args := []any{deckID}
	if len(ids) > 0 {
		sel += ` AND (id = ANY($2::uuid[]) OR pair_id IN (SELECT pair_id FROM cards WHERE id = ANY($2::uuid[]) AND pair_id IS NOT NULL))`
		args = append(args, ids)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM cards WHERE `+sel, args...)
	if err != nil {
		return 0, fmt.Errorf("failed to reject drafts: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
