// Package export produces a full JSON backup of decks, sources, cards and review history.
package export

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Version identifies the backup format.
const Version = 2

// tables lists what is exported, in dependency order. Note contents are
// included so a backup can restore cards' source links; tokens are excluded.
var tables = []string{"settings", "vaults", "decks", "deck_sources", "notes", "deck_notes", "cards", "review_logs", "generation_jobs"}

// pgxTxReadOnly gives the dump one consistent snapshot of every table.
var pgxTxReadOnly = pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}

// Handler serves GET /api/export.
type Handler struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewHandler builds the export handler.
//
// @param pool database pool.
func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool, now: time.Now} }

// Register adds the export route to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/export", h.export)
}

// Dump reads every exported table as JSON rows inside one read-only snapshot.
//
// @param ctx request context.
// @returns table name -> rows (each row a JSON object).
func (h *Handler) Dump(ctx context.Context) (map[string]json.RawMessage, error) {
	tx, err := h.pool.BeginTx(ctx, pgxTxReadOnly)
	if err != nil {
		return nil, fmt.Errorf("failed to start snapshot: %w", err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "export: rollback of read-only snapshot failed", "error", err)
		}
	}()
	out := make(map[string]json.RawMessage, len(tables))
	for _, t := range tables {
		var raw []byte
		// Table names come from the fixed list above, never from input.
		table, predicate := exportScope(ctx, t)
		if err := tx.QueryRow(ctx, `SELECT COALESCE(json_agg(t), '[]'::json) FROM `+table+` t WHERE `+predicate).Scan(&raw); err != nil {
			return nil, fmt.Errorf("failed to export %s: %w", t, err)
		}
		out[t] = raw
	}
	return out, nil
}

// export streams the backup as a downloadable JSON file.
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	data, err := h.Dump(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	now := h.now().UTC()
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="ofs-backup-%s.json"`, now.Format("20060102-150405")))
	httpx.WriteJSON(w, r, http.StatusOK, map[string]any{
		"format":      "ofs-backup",
		"version":     Version,
		"exported_at": now,
		"tables":      data,
	})
	slog.InfoContext(r.Context(), "backup exported", "request_id", httpx.RequestID(r.Context()))
}

// exportScope maps fixed export table names to account-scoped snapshot predicates.
func exportScope(ctx context.Context, table string) (string, string) {
	switch table {
	case "settings":
		return "user_settings", account.Predicate(ctx, "t.user_id")
	case "decks", "vaults":
		return table, account.Predicate(ctx, "t.user_id")
	case "notes":
		return table, "t.vault_id IN (SELECT id FROM vaults WHERE " + account.Predicate(ctx, "user_id") + ")"
	case "review_logs":
		return table, "t.card_id IN (SELECT id FROM cards WHERE " + account.DeckPredicate(ctx, "deck_id") + ")"
	default:
		return table, account.DeckPredicate(ctx, "t.deck_id")
	}
}
