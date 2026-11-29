package generation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/database"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// Errors returned by Service.
var (
	ErrDeckNotFound = errors.New("deck not found")
	ErrJobNotFound  = errors.New("job not found")
	ErrNoNote       = errors.New("card has no source note to regenerate from")
	ErrNoCandidate  = errors.New("the model did not return a usable card")
)

// Job is a generation run for one deck.
type Job struct {
	ID           string     `json:"id"`
	DeckID       string     `json:"deck_id"`
	Status       string     `json:"status"`
	NotesTotal   int        `json:"notes_total"`
	NotesDone    int        `json:"notes_done"`
	CardsCreated int        `json:"cards_created"`
	TokensIn     int64      `json:"tokens_in"`
	TokensOut    int64      `json:"tokens_out"`
	Error        *string    `json:"error"`
	CreatedAt    time.Time  `json:"created_at"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

// Config tunes the service.
type Config struct {
	// Workers is the number of jobs processed concurrently.
	Workers int
	// MaxChunkChars bounds the text sent per model request.
	MaxChunkChars int
}

// Service creates generation jobs and runs them on background workers.
type Service struct {
	pool     *pgxpool.Pool
	settings settings.Store
	llm      llm.Client
	log      *slog.Logger
	cfg      Config
	queue    chan string
	wg       sync.WaitGroup
}

// NewService builds the generation service; call Start to run workers.
//
// @param pool database pool.
// @param st global settings.
// @param client LLM provider.
// @param log logger.
// @param cfg tunables (zero values get sensible defaults).
func NewService(pool *pgxpool.Pool, st settings.Store, client llm.Client, log *slog.Logger, cfg Config) *Service {
	if cfg.Workers <= 0 {
		cfg.Workers = 2
	}
	if cfg.MaxChunkChars <= 0 {
		cfg.MaxChunkChars = 12_000
	}
	return &Service{pool: pool, settings: st, llm: client, log: log, cfg: cfg, queue: make(chan string, 1024)}
}

// Start marks jobs left over from a previous process as failed and launches
// the workers; they stop when ctx is cancelled. Call Wait after cancelling.
//
// @param ctx lifetime of the workers.
// @returns an error if leftover jobs could not be cleaned up.
func (s *Service) Start(ctx context.Context) error {
	tag, err := s.pool.Exec(ctx, `UPDATE generation_jobs SET status = 'failed', error = 'interrupted by server restart; press Sync again',
		finished_at = now() WHERE status IN ('queued', 'running')`)
	if err != nil {
		return fmt.Errorf("failed to clean up interrupted jobs: %w", err)
	}
	if n := tag.RowsAffected(); n > 0 {
		s.log.WarnContext(ctx, "marked interrupted generation jobs as failed", "jobs", n)
	}
	for i := 0; i < s.cfg.Workers; i++ {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case id := <-s.queue:
					s.run(ctx, id)
				}
			}
		}()
	}
	return nil
}

// Wait blocks until every worker has stopped.
func (s *Service) Wait() { s.wg.Wait() }

// jobColumns is the column list matching scanJob.
const jobColumns = `id, deck_id, status, notes_total, notes_done, cards_created, tokens_in, tokens_out, error, created_at, started_at, finished_at`

// scanJob reads one job row.
func scanJob(row pgx.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.DeckID, &j.Status, &j.NotesTotal, &j.NotesDone, &j.CardsCreated, &j.TokensIn, &j.TokensOut,
		&j.Error, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	return j, err
}

// Sync starts a generation job for a deck, or returns the job already running.
//
// @param ctx request context.
// @param deckID deck to generate.
// @returns the job and whether it was newly created.
func (s *Service) Sync(ctx context.Context, deckID string) (Job, bool, error) {
	if err := account.Require(ctx, s.pool, "deck", deckID); err != nil {
		var apiErr *httpx.Error
		if errors.As(err, &apiErr) && apiErr.Status == 404 {
			return Job{}, false, ErrDeckNotFound
		}
		return Job{}, false, err
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM decks WHERE id = $1)`, deckID).Scan(&exists); err != nil {
		return Job{}, false, fmt.Errorf("failed to check deck: %w", err)
	}
	if !exists {
		return Job{}, false, ErrDeckNotFound
	}
	job, err := scanJob(s.pool.QueryRow(ctx, `
		INSERT INTO generation_jobs (deck_id, notes_total)
		VALUES ($1, (SELECT count(*) FROM deck_notes WHERE deck_id = $1 AND status <> 'unchanged'))
		RETURNING `+jobColumns, deckID))
	if database.IsUniqueViolation(err) {
		job, err = scanJob(s.pool.QueryRow(ctx, `SELECT `+jobColumns+` FROM generation_jobs
			WHERE deck_id = $1 AND status IN ('queued', 'running')`, deckID))
		if err != nil {
			return Job{}, false, fmt.Errorf("failed to load active job: %w", err)
		}
		return job, false, nil
	}
	if err != nil {
		return Job{}, false, fmt.Errorf("failed to create job: %w", err)
	}
	select {
	case s.queue <- job.ID:
	case <-ctx.Done():
		return Job{}, false, ctx.Err()
	}
	s.log.InfoContext(ctx, "generation job queued", "job_id", job.ID, "deck_id", deckID, "notes", job.NotesTotal)
	return job, true, nil
}

// GetJob returns one job.
//
// @param ctx request context.
// @param id job ID.
func (s *Service) GetJob(ctx context.Context, id string) (Job, error) {
	if err := account.Require(ctx, s.pool, "job", id); err != nil {
		return Job{}, err
	}
	j, err := scanJob(s.pool.QueryRow(ctx, `SELECT `+jobColumns+` FROM generation_jobs WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrJobNotFound
	}
	if err != nil {
		return Job{}, fmt.Errorf("failed to get job %s: %w", id, err)
	}
	return j, nil
}

// ListJobs returns the most recent jobs of a deck (or of every deck when deckID is "").
//
// @param ctx request context.
// @param deckID deck filter.
// @param limit maximum rows.
func (s *Service) ListJobs(ctx context.Context, deckID string, limit int) ([]Job, error) {
	if deckID != "" {
		if err := account.Require(ctx, s.pool, "deck", deckID); err != nil {
			return nil, err
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT `+jobColumns+` FROM generation_jobs
		WHERE ($1 = '' OR deck_id::text = $1) AND `+account.DeckPredicate(ctx, "deck_id")+` ORDER BY created_at DESC LIMIT $2`, deckID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Job, error) { return scanJob(r) })
	if err != nil {
		return nil, fmt.Errorf("failed to scan jobs: %w", err)
	}
	if out == nil {
		out = []Job{}
	}
	return out, nil
}

// pendingNote is a deck note that needs work.
type pendingNote struct {
	id, path, status, content string
	sum                       []byte
	deleted                   bool
}

// run executes one job; failures are recorded on the job row.
func (s *Service) run(ctx context.Context, jobID string) {
	log := s.log.With("job_id", jobID)
	var owner string
	if err := s.pool.QueryRow(ctx, `SELECT d.user_id FROM generation_jobs j JOIN decks d ON d.id=j.deck_id WHERE j.id=$1`, jobID).Scan(&owner); err != nil {
		log.ErrorContext(ctx, "failed to load job owner", "error", err)
		return
	}
	ctx = account.WithID(ctx, owner)
	var deckID string
	err := s.pool.QueryRow(ctx, `UPDATE generation_jobs SET status = 'running', started_at = now()
		WHERE id = $1 AND status = 'queued' RETURNING deck_id`, jobID).Scan(&deckID)
	if err != nil {
		log.ErrorContext(ctx, "failed to start job", "error", err)
		return
	}
	log = log.With("deck_id", deckID)
	log.InfoContext(ctx, "generation job started")

	failures, err := s.process(ctx, log, jobID, deckID)
	status, msg := "done", strings.Join(failures, "\n")
	if err != nil {
		status, msg = "failed", err.Error()
	}
	var errText *string
	if msg != "" {
		errText = &msg
	}
	// Use a fresh context so the final state is recorded even during shutdown.
	finishCtx, cancel := context.WithTimeout(account.WithID(context.Background(), account.ID(ctx)), 10*time.Second)
	defer cancel()
	if _, ferr := s.pool.Exec(finishCtx, `UPDATE generation_jobs SET status = $2, error = $3, finished_at = now() WHERE id = $1`,
		jobID, status, errText); ferr != nil {
		log.ErrorContext(finishCtx, "failed to record job result", "error", ferr)
	}
	if _, ferr := s.pool.Exec(finishCtx, `UPDATE decks SET needs_sync = EXISTS (
		SELECT 1 FROM deck_notes dn WHERE dn.deck_id = decks.id AND dn.status <> 'unchanged') WHERE id = $1`, deckID); ferr != nil {
		log.ErrorContext(finishCtx, "failed to refresh needs_sync", "error", ferr)
	}
	log.InfoContext(finishCtx, "generation job finished", "status", status, "failed_notes", len(failures))
}

// process generates cards for every pending note of the deck.
//
// @returns per-note failure messages, or an error that failed the whole job.
func (s *Service) process(ctx context.Context, log *slog.Logger, jobID, deckID string) ([]string, error) {
	st, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	var rawOpts []byte
	if err := s.pool.QueryRow(ctx, `SELECT options FROM decks WHERE id = $1`, deckID).Scan(&rawOpts); err != nil {
		return nil, fmt.Errorf("failed to load deck: %w", err)
	}
	var overrides settings.DeckOverrides
	if err := json.Unmarshal(rawOpts, &overrides); err != nil {
		return nil, fmt.Errorf("failed to decode deck options: %w", err)
	}
	ctx = llm.WithModel(ctx, st.LLMModel)
	opts := settings.Merge(st, overrides).Generation

	rows, err := s.pool.Query(ctx, `
		SELECT n.id, n.path, dn.status, n.content, n.sha256, n.deleted_at IS NOT NULL
		FROM deck_notes dn JOIN notes n ON n.id = dn.note_id
		WHERE dn.deck_id = $1 AND dn.status <> 'unchanged' ORDER BY n.path`, deckID)
	if err != nil {
		return nil, fmt.Errorf("failed to list pending notes: %w", err)
	}
	notes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pendingNote, error) {
		var n pendingNote
		return n, r.Scan(&n.id, &n.path, &n.status, &n.content, &n.sum, &n.deleted)
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan pending notes: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE generation_jobs SET notes_total = $2 WHERE id = $1`, jobID, len(notes)); err != nil {
		return nil, fmt.Errorf("failed to update job total: %w", err)
	}

	var failures []string
	for _, n := range notes {
		if ctx.Err() != nil {
			return failures, fmt.Errorf("stopped: %w", ctx.Err())
		}
		var created int
		var usage llm.Usage
		var nerr error
		if n.status == "deleted" || n.deleted {
			nerr = s.retireNote(ctx, deckID, n.id)
		} else {
			created, usage, nerr = s.generateNote(ctx, deckID, n, opts)
		}
		if nerr != nil {
			log.WarnContext(ctx, "note generation failed", "note_id", n.id, "path", n.path, "error", nerr)
			failures = append(failures, n.path+": "+nerr.Error())
		}
		if _, err := s.pool.Exec(ctx, `UPDATE generation_jobs SET notes_done = notes_done + 1, cards_created = cards_created + $2,
			tokens_in = tokens_in + $3, tokens_out = tokens_out + $4 WHERE id = $1`,
			jobID, created, usage.InputTokens, usage.OutputTokens); err != nil {
			return failures, fmt.Errorf("failed to update job progress: %w", err)
		}
	}
	if len(notes) > 0 && len(failures) == len(notes) {
		return failures, fmt.Errorf("all %d notes failed; first error: %s", len(notes), failures[0])
	}
	return failures, nil
}

// retireNote archives a deleted (or no longer selected) note's cards and drops its membership.
func (s *Service) retireNote(ctx context.Context, deckID, noteID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM cards WHERE deck_id = $1 AND note_id = $2 AND status = 'draft'`, deckID, noteID); err != nil {
			return fmt.Errorf("failed to delete drafts: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE cards SET status = 'archived', updated_at = now()
			WHERE deck_id = $1 AND note_id = $2 AND status IN ('active', 'stale')`, deckID, noteID); err != nil {
			return fmt.Errorf("failed to archive cards: %w", err)
		}
		// Only drop the row if it is still 'deleted' (the note may have come back meanwhile).
		if _, err := tx.Exec(ctx, `DELETE FROM deck_notes dn USING notes n WHERE dn.deck_id = $1 AND dn.note_id = $2
			AND n.id = dn.note_id AND (dn.status = 'deleted' OR n.deleted_at IS NOT NULL)`, deckID, noteID); err != nil {
			return fmt.Errorf("failed to drop membership: %w", err)
		}
		return nil
	})
}

// generateNote asks the model for cards from one note and stores them as drafts.
//
// @returns the number of drafts created and the tokens used.
func (s *Service) generateNote(ctx context.Context, deckID string, n pendingNote, opts settings.GenerationOptions) (int, llm.Usage, error) {
	parsed := ParseNote(n.path, n.content)
	var drafts []llm.CardDraft
	var usage llm.Usage
	if !parsed.Skip {
		chunks := ChunkNote(parsed.Body, s.cfg.MaxChunkChars)
		targets := TargetCards(chunks, opts.Density, opts.MaxCardsPerNote)
		seen := map[string]bool{}
		for i, c := range chunks {
			if targets[i] == 0 {
				continue
			}
			res, err := s.llm.Generate(ctx, llm.Request{
				NoteTitle: parsed.Title, Section: c.Section, Content: c.Text, Tags: parsed.Tags,
				Options: opts, TargetCards: targets[i],
			})
			usage.InputTokens += res.Usage.InputTokens
			usage.OutputTokens += res.Usage.OutputTokens
			if err != nil {
				return 0, usage, err
			}
			ok, _ := Validate(res.Cards, opts, seen)
			drafts = append(drafts, ok...)
		}
		if len(drafts) > opts.MaxCardsPerNote {
			drafts = drafts[:opts.MaxCardsPerNote]
		}
	}

	created := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM cards WHERE deck_id = $1 AND note_id = $2 AND status = 'draft'`, deckID, n.id); err != nil {
			return fmt.Errorf("failed to clear old drafts: %w", err)
		}
		// Old cards stay reviewable as 'stale' until the new drafts are approved.
		staleTo := "stale"
		if parsed.Skip {
			staleTo = "archived"
		}
		if _, err := tx.Exec(ctx, `UPDATE cards SET status = $3, updated_at = now()
			WHERE deck_id = $1 AND note_id = $2 AND status = 'active'`, deckID, n.id, staleTo); err != nil {
			return fmt.Errorf("failed to mark old cards: %w", err)
		}
		for _, d := range drafts {
			k, err := insertDraft(ctx, tx, deckID, n.id, d)
			if err != nil {
				return err
			}
			created += k
		}
		// If the note changed again while we were generating, keep it pending.
		if _, err := tx.Exec(ctx, `UPDATE deck_notes SET last_generated_sha256 = $3,
			status = CASE WHEN (SELECT sha256 FROM notes WHERE id = $2) = $3 THEN 'unchanged' ELSE 'changed' END
			WHERE deck_id = $1 AND note_id = $2`, deckID, n.id, n.sum); err != nil {
			return fmt.Errorf("failed to update membership: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, usage, err
	}
	return created, usage, nil
}

// insertDraft stores one draft; a reversed draft becomes two linked cards.
//
// @returns the number of rows inserted.
func insertDraft(ctx context.Context, tx pgx.Tx, deckID, noteID string, d llm.CardDraft) (int, error) {
	if d.Type != settings.CardReversed {
		return 1, insertCard(ctx, tx, deckID, noteID, nil, d.Type, d.Front, d.Back, draftData(d), d.Tags)
	}
	var pair string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()`).Scan(&pair); err != nil {
		return 0, fmt.Errorf("failed to allocate pair id: %w", err)
	}
	if err := insertCard(ctx, tx, deckID, noteID, &pair, d.Type, d.Front, d.Back, card.Data{}, d.Tags); err != nil {
		return 0, err
	}
	if err := insertCard(ctx, tx, deckID, noteID, &pair, d.Type, d.Back, d.Front, card.Data{Reversed: true}, d.Tags); err != nil {
		return 0, err
	}
	return 2, nil
}

// insertCard inserts one draft row.
func insertCard(ctx context.Context, tx pgx.Tx, deckID, noteID string, pairID *string, t settings.CardType,
	front, back string, data card.Data, tags []string) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to encode card data: %w", err)
	}
	if tags == nil {
		tags = []string{}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO cards (deck_id, note_id, pair_id, type, front, back, data, tags, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'draft')`, deckID, noteID, pairID, t, front, back, raw, tags); err != nil {
		return fmt.Errorf("failed to insert draft: %w", err)
	}
	return nil
}

// RegenerateCard asks the model for a replacement of one card (same type, same
// note) and overwrites its content in place; schedule and status are kept.
//
// @param ctx request context.
// @param cardID card to replace.
// @returns ErrNoNote if the card is manual or its note is gone; ErrNoCandidate if
// the model returned nothing usable.
func (s *Service) RegenerateCard(ctx context.Context, cardID string) error {
	if err := account.Require(ctx, s.pool, "card", cardID); err != nil {
		return err
	}
	var deckID, front string
	var cardType settings.CardType
	var noteID, path, content *string
	var rawOpts []byte
	var pairID *string
	err := s.pool.QueryRow(ctx, `
		SELECT c.deck_id, c.type, c.front, c.pair_id, n.id, n.path, n.content, d.options
		FROM cards c JOIN decks d ON d.id = c.deck_id LEFT JOIN notes n ON n.id = c.note_id AND n.deleted_at IS NULL
		WHERE c.id = $1`, cardID).Scan(&deckID, &cardType, &front, &pairID, &noteID, &path, &content, &rawOpts)
	if errors.Is(err, pgx.ErrNoRows) {
		return card.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to load card: %w", err)
	}
	if noteID == nil {
		return ErrNoNote
	}
	st, err := s.settings.Get(ctx)
	if err != nil {
		return err
	}
	var overrides settings.DeckOverrides
	if err := json.Unmarshal(rawOpts, &overrides); err != nil {
		return fmt.Errorf("failed to decode deck options: %w", err)
	}
	ctx = llm.WithModel(ctx, st.LLMModel)
	opts := settings.Merge(st, overrides).Generation
	opts.CardTypes = map[settings.CardType]int{cardType: 1}

	parsed := ParseNote(*path, *content)
	body := parsed.Body
	if r := []rune(body); len(r) > s.cfg.MaxChunkChars {
		body = string(r[:s.cfg.MaxChunkChars])
	}
	res, err := s.llm.Generate(ctx, llm.Request{
		NoteTitle: parsed.Title, Content: body, Tags: parsed.Tags, Options: opts, TargetCards: 1, Avoid: []string{front},
	})
	if err != nil {
		return err
	}
	ok, _ := Validate(res.Cards, opts, map[string]bool{strings.ToLower(front): true})
	if len(ok) == 0 {
		return ErrNoCandidate
	}
	d := ok[0]
	data := draftData(d)
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if pairID != nil {
			// Rewrite both halves of a reversed pair, keeping their direction.
			if _, err := tx.Exec(ctx, `UPDATE cards SET
				front = CASE WHEN (data->>'reversed')::boolean IS TRUE THEN $3 ELSE $2 END,
				back  = CASE WHEN (data->>'reversed')::boolean IS TRUE THEN $2 ELSE $3 END,
				tags = $4, updated_at = now() WHERE pair_id = $1`, *pairID, d.Front, d.Back, d.Tags); err != nil {
				return fmt.Errorf("failed to update reversed pair: %w", err)
			}
			return nil
		}
		raw, err := json.Marshal(data)
		if err != nil {
			return fmt.Errorf("failed to encode card data: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE cards SET front = $2, back = $3, data = $4, tags = $5, updated_at = now() WHERE id = $1`,
			cardID, d.Front, d.Back, raw, d.Tags); err != nil {
			return fmt.Errorf("failed to update card: %w", err)
		}
		return nil
	})
}
