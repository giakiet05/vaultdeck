package source

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/giakiet05/vaultdeck/internal/account"
	"github.com/giakiet05/vaultdeck/internal/platform/httpx"
)

// VaultSummary is an account's logical vault, independent of client machines.
type VaultSummary struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	LastSeenAt time.Time   `json:"last_seen_at"`
	Notes      int         `json:"notes"`
	Decks      []VaultDeck `json:"decks"`
}

// VaultDeck identifies a deck using a vault as a source.
type VaultDeck struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// VaultNote is a synced note inside a vault for the Vault Explorer and Edit Sources tree.
type VaultNote struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Size      int       `json:"size"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
	DeckIDs   []string  `json:"deck_ids"`
}

// RegisterVaults installs authenticated vault listing, note tree browsing, and display-name editing.
func (h *Handler) RegisterVaults(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/vaults", h.listVaults)
	mux.HandleFunc("GET /api/vaults/{id}/notes", h.listVaultNotes)
	mux.HandleFunc("PATCH /api/vaults/{id}", h.renameVault)
}

// listVaultNotes returns all active notes in a vault along with aggregated sync status and deck links.
func (h *Handler) listVaultNotes(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	notes, err := h.store.ListVaultNotes(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, notes)
}

// ListVaultNotes returns active notes of an account-owned vault with aggregated sync status.
//
// @param ctx request context carrying the account ID.
// @param vaultID vault UUID.
// @returns notes sorted by path.
func (s *PGStore) ListVaultNotes(ctx context.Context, vaultID string) ([]VaultNote, error) {
	if err := account.Require(ctx, s.pool, "vault", vaultID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT n.id, n.path, octet_length(n.content), n.updated_at,
		       COALESCE(
		         CASE
		           WHEN bool_or(dn.status = 'changed') THEN 'changed'
		           WHEN bool_or(dn.status = 'new') THEN 'new'
		           ELSE 'unchanged'
		         END, 'unchanged'),
		       COALESCE(array_agg(DISTINCT dn.deck_id::text) FILTER (WHERE dn.deck_id IS NOT NULL AND dn.status <> 'deleted'), '{}')
		FROM notes n
		LEFT JOIN deck_notes dn ON dn.note_id = n.id
		WHERE n.vault_id = $1 AND n.deleted_at IS NULL
		GROUP BY n.id
		ORDER BY n.path`, vaultID)
	if err != nil {
		return nil, err
	}
	notes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (VaultNote, error) {
		var n VaultNote
		err := row.Scan(&n.ID, &n.Path, &n.Size, &n.UpdatedAt, &n.Status, &n.DeckIDs)
		if n.DeckIDs == nil {
			n.DeckIDs = []string{}
		}
		return n, err
	})
	if err != nil {
		return nil, err
	}
	if notes == nil {
		notes = []VaultNote{}
	}
	return notes, nil
}

// listVaults returns only the caller's vaults and linked deck summaries.
func (h *Handler) listVaults(w http.ResponseWriter, r *http.Request) {
	vaults, err := h.store.ListVaults(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, 200, vaults)
}

// ListVaults returns the caller's logical vaults and owned deck references.
func (s *PGStore) ListVaults(ctx context.Context) ([]VaultSummary, error) {
	rows, err := s.pool.Query(ctx, `SELECT v.id,v.name,v.last_seen_at,(SELECT count(*) FROM notes n WHERE n.vault_id=v.id AND n.deleted_at IS NULL) FROM vaults v WHERE v.user_id=$1 ORDER BY lower(v.name),v.id`, account.ID(ctx))
	if err != nil {
		return nil, err
	}
	vaults, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (VaultSummary, error) {
		var v VaultSummary
		err := row.Scan(&v.ID, &v.Name, &v.LastSeenAt, &v.Notes)
		v.Decks = []VaultDeck{}
		return v, err
	})
	if err != nil {
		return nil, err
	}
	if vaults == nil {
		vaults = []VaultSummary{}
	}
	for i := range vaults {
		rows, err := s.pool.Query(ctx, `SELECT DISTINCT d.id,d.name FROM deck_sources s JOIN decks d ON d.id=s.deck_id WHERE s.vault_id=$1 AND d.user_id=$2 ORDER BY d.name`, vaults[i].ID, account.ID(ctx))
		if err != nil {
			return nil, err
		}
		decks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (VaultDeck, error) {
			var d VaultDeck
			err := row.Scan(&d.ID, &d.Name)
			return d, err
		})
		if err != nil {
			return nil, err
		}
		if decks != nil {
			vaults[i].Decks = decks
		}
	}
	return vaults, nil
}

// renameVault changes the display name without changing UUIDs or note paths.
func (h *Handler) renameVault(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 200 {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_name", "name must be 1-200 bytes"))
		return
	}
	if err := h.store.RenameVault(r.Context(), id, req.Name); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RenameVault updates a display name while preserving vault identity and account ownership.
func (s *PGStore) RenameVault(ctx context.Context, id, name string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE vaults SET name=$2,name_customized=true WHERE id=$1 AND user_id=$3`, id, name, account.ID(ctx))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("vault_not_found", "vault not found")
	}
	return nil
}
