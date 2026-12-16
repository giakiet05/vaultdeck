package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/giakiet05/vaultdeck/internal/deck"
	"github.com/giakiet05/vaultdeck/internal/platform/httpx"
	"github.com/giakiet05/vaultdeck/internal/settings"
)

// Store is the persistence the source handlers need (implemented by PGStore).
type Store interface {
	ListVaults(ctx context.Context) ([]VaultSummary, error)
	ListVaultNotes(ctx context.Context, vaultID string) ([]VaultNote, error)
	RenameVault(ctx context.Context, id, name string) error
	EnsureVault(ctx context.Context, id, name string) error
	ListVaultSources(ctx context.Context, vaultID string) ([]Source, error)
	ListDeckSources(ctx context.Context, deckID string) ([]Source, error)
	AddSource(ctx context.Context, src Source, excludes []string) (Source, error)
	RemoveSource(ctx context.Context, id string, excludes []string) error
	UpsertNote(ctx context.Context, vaultID, path string, sum []byte, content string, excludes []string) (UpsertResult, error)
	DeleteNote(ctx context.Context, vaultID, path string) error
	RenameNote(ctx context.Context, vaultID, from, to string, excludes []string) error
	ActiveHashes(ctx context.Context, vaultID string) (map[string]string, error)
	ApplyReconcile(ctx context.Context, vaultID string, plan ReconcilePlan, excludes []string) error
	ListDeckNotes(ctx context.Context, deckID string) ([]DeckNote, error)
	GetNote(ctx context.Context, id string) (Note, error)
}

// Handler serves the plugin-facing ingest API and the admin source/note endpoints.
type Handler struct {
	store    Store
	settings settings.Store
	decks    deck.Store
}

// NewHandler builds the source HTTP handler.
//
// @param store source/note persistence.
// @param st global settings (excludes, size limit).
// @param decks deck persistence, for the plugin's deck picker.
func NewHandler(store Store, st settings.Store, decks deck.Store) *Handler {
	return &Handler{store: store, settings: st, decks: decks}
}

// Register adds the admin routes to mux and the ingest routes wrapped by auth.
//
// @param mux router.
// @param auth middleware that authenticates plugin tokens.
func (h *Handler) Register(mux *http.ServeMux, auth httpx.Middleware) {
	mux.HandleFunc("GET /api/decks/{id}/sources", h.listDeckSources)
	mux.HandleFunc("POST /api/decks/{id}/sources", h.addDeckSource)
	mux.HandleFunc("DELETE /api/sources/{id}", h.removeSource)
	mux.HandleFunc("GET /api/decks/{id}/notes", h.listDeckNotes)
	mux.HandleFunc("GET /api/notes/{id}", h.getNote)

	mux.Handle("GET /api/ingest/sources", auth(http.HandlerFunc(h.ingestSources)))
	mux.Handle("GET /api/ingest/decks", auth(http.HandlerFunc(h.ingestListDecks)))
	mux.Handle("POST /api/ingest/decks", auth(http.HandlerFunc(h.ingestCreateDeck)))
	mux.Handle("POST /api/ingest/sources", auth(http.HandlerFunc(h.ingestAddSource)))
	mux.Handle("PUT /api/ingest/files", auth(http.HandlerFunc(h.ingestUpsert)))
	mux.Handle("POST /api/ingest/files/delete", auth(http.HandlerFunc(h.ingestDelete)))
	mux.Handle("POST /api/ingest/files/rename", auth(http.HandlerFunc(h.ingestRename)))
	mux.Handle("POST /api/ingest/reconcile", auth(http.HandlerFunc(h.ingestReconcile)))
}

// mapError converts store errors into API errors.
func mapError(err error) error {
	switch {
	case errors.Is(err, ErrNotTracked):
		return httpx.Unprocessable("not_tracked", "no deck source selects this note")
	case errors.Is(err, ErrNoteNotFound):
		return httpx.NotFound("note_not_found", "note not found")
	case errors.Is(err, ErrSourceNotFound):
		return httpx.NotFound("source_not_found", "source not found")
	case errors.Is(err, ErrSourceExists):
		return httpx.Conflict("source_exists", "this deck already has that source")
	case errors.Is(err, ErrDeckNotFound):
		return httpx.NotFound("deck_not_found", "deck not found")
	default:
		return err
	}
}

// vaultRef identifies the vault in every ingest request.
type vaultRef struct {
	Vault     string `json:"vault"`
	VaultName string `json:"vault_name"`
}

// check validates the vault key and records the vault.
func (h *Handler) check(ctx context.Context, v vaultRef) error {
	if !httpx.IsUUID(v.Vault) {
		return httpx.BadRequest("invalid_vault", "vault must be the plugin's vault key (UUID)")
	}
	if len(v.VaultName) > 200 {
		return httpx.BadRequest("invalid_vault", "vault_name must be at most 200 characters")
	}
	return h.store.EnsureVault(ctx, v.Vault, v.VaultName)
}

// rulesResponse is the plugin's tracking configuration.
type rulesResponse struct {
	Sources      []Source `json:"sources"`
	Excludes     []string `json:"excludes"`
	MaxNoteBytes int      `json:"max_note_bytes"`
}

// ingestSources returns the tracking rules of a vault.
func (h *Handler) ingestSources(w http.ResponseWriter, r *http.Request) {
	ref := vaultRef{Vault: r.URL.Query().Get("vault"), VaultName: r.URL.Query().Get("vault_name")}
	if err := h.check(r.Context(), ref); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	srcs, err := h.store.ListVaultSources(r.Context(), ref.Vault)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, rulesResponse{Sources: srcs, Excludes: st.Excludes, MaxNoteBytes: st.MaxNoteBytes})
}

// deckSummary is the minimal deck view the plugin needs.
type deckSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ingestListDecks lists decks for the plugin's picker.
func (h *Handler) ingestListDecks(w http.ResponseWriter, r *http.Request) {
	ds, err := h.decks.List(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]deckSummary, 0, len(ds))
	for _, d := range ds {
		out = append(out, deckSummary{ID: d.ID, Name: d.Name})
	}
	httpx.WriteJSON(w, r, http.StatusOK, out)
}

// ingestCreateDeck creates a deck from the plugin with default options.
func (h *Handler) ingestCreateDeck(w http.ResponseWriter, r *http.Request) {
	var in deck.Input
	if err := httpx.DecodeJSON(w, r, &in, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := in.Normalize(); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_deck", err.Error()))
		return
	}
	d, err := h.decks.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, deck.MapError(err))
		return
	}
	slog.InfoContext(r.Context(), "deck created from plugin", "deck_id", d.ID, "name", d.Name)
	httpx.WriteJSON(w, r, http.StatusCreated, deckSummary{ID: d.ID, Name: d.Name})
}

// addSourceRequest adds a note or folder to a deck.
type addSourceRequest struct {
	vaultRef
	DeckID  string   `json:"deck_id"`
	Path    string   `json:"path"`
	Kind    string   `json:"kind"`
	Exclude []string `json:"exclude"`
}

// ingestAddSource adds a source; the plugin then reconciles to upload matching notes.
func (h *Handler) ingestAddSource(w http.ResponseWriter, r *http.Request) {
	var req addSourceRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !httpx.IsUUID(req.DeckID) {
		httpx.WriteError(w, r, httpx.NotFound("deck_not_found", "deck not found"))
		return
	}
	if err := ValidateSourcePath(req.Path, req.Kind); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_path", err.Error()))
		return
	}
	if len(req.Exclude) > 50 {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_exclude", "at most 50 exclude patterns"))
		return
	}
	if err := h.check(r.Context(), req.vaultRef); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	src, err := h.store.AddSource(r.Context(), Source{DeckID: req.DeckID, VaultID: req.Vault, Path: req.Path,
		Kind: req.Kind, Exclude: req.Exclude}, st.Excludes)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	slog.InfoContext(r.Context(), "source added", "deck_id", src.DeckID, "vault_id", src.VaultID, "path", src.Path, "kind", src.Kind)
	httpx.WriteJSON(w, r, http.StatusCreated, src)
}

// upsertRequest uploads one note.
type upsertRequest struct {
	vaultRef
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Content string `json:"content"`
}

// ingestUpsert stores a note's content.
func (h *Handler) ingestUpsert(w http.ResponseWriter, r *http.Request) {
	var req upsertRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := ValidateNotePath(req.Path); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_path", err.Error()))
		return
	}
	sum := sha256.Sum256([]byte(req.Content))
	if req.SHA256 != "" && !strings.EqualFold(req.SHA256, hex.EncodeToString(sum[:])) {
		httpx.WriteError(w, r, httpx.BadRequest("hash_mismatch", "sha256 does not match the content"))
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if len(req.Content) > st.MaxNoteBytes {
		httpx.WriteError(w, r, httpx.Unprocessable("note_too_large", "note exceeds max_note_bytes"))
		return
	}
	if err := h.check(r.Context(), req.vaultRef); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := h.store.UpsertNote(r.Context(), req.Vault, req.Path, sum[:], req.Content, st.Excludes)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	if res.Changed {
		slog.InfoContext(r.Context(), "note stored", "vault_id", req.Vault, "path", req.Path,
			"note_id", res.NoteID, "decks", len(res.DeckIDs), "bytes", len(req.Content))
	}
	httpx.WriteJSON(w, r, http.StatusOK, res)
}

// pathRequest names one note.
type pathRequest struct {
	vaultRef
	Path string `json:"path"`
}

// ingestDelete soft-deletes a note.
func (h *Handler) ingestDelete(w http.ResponseWriter, r *http.Request) {
	var req pathRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.check(r.Context(), req.vaultRef); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.store.DeleteNote(r.Context(), req.Vault, req.Path); err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	slog.InfoContext(r.Context(), "note deleted", "vault_id", req.Vault, "path", req.Path)
	w.WriteHeader(http.StatusNoContent)
}

// renameRequest moves a note.
type renameRequest struct {
	vaultRef
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
}

// ingestRename moves a note, keeping its cards.
func (h *Handler) ingestRename(w http.ResponseWriter, r *http.Request) {
	var req renameRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := ValidateNotePath(req.NewPath); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_path", err.Error()))
		return
	}
	if err := h.check(r.Context(), req.vaultRef); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.store.RenameNote(r.Context(), req.Vault, req.OldPath, req.NewPath, st.Excludes); err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	slog.InfoContext(r.Context(), "note renamed", "vault_id", req.Vault, "from", req.OldPath, "to", req.NewPath)
	w.WriteHeader(http.StatusNoContent)
}

// reconcileRequest carries the client's view of all tracked notes.
type reconcileRequest struct {
	vaultRef
	Hashes map[string]string `json:"hashes"`
}

// ingestReconcile plans and applies renames/deletions and tells the client what to upload.
func (h *Handler) ingestReconcile(w http.ResponseWriter, r *http.Request) {
	var req reconcileRequest
	if err := httpx.DecodeJSON(w, r, &req, 8<<20); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	for p, sum := range req.Hashes {
		if err := ValidateNotePath(p); err != nil {
			httpx.WriteError(w, r, httpx.BadRequest("invalid_path", p+": "+err.Error()))
			return
		}
		if _, err := hex.DecodeString(sum); err != nil || len(sum) != 64 {
			httpx.WriteError(w, r, httpx.BadRequest("invalid_hash", p+": sha256 must be 64 hex characters"))
			return
		}
		req.Hashes[p] = strings.ToLower(sum)
	}
	if err := h.check(r.Context(), req.vaultRef); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	stored, err := h.store.ActiveHashes(r.Context(), req.Vault)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	plan := PlanReconcile(stored, req.Hashes)
	if err := h.store.ApplyReconcile(r.Context(), req.Vault, plan, st.Excludes); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	slog.InfoContext(r.Context(), "vault reconciled", "vault_id", req.Vault, "client_notes", len(req.Hashes),
		"need", len(plan.Need), "gone", len(plan.Gone), "renames", len(plan.Renames))
	if plan.Need == nil {
		plan.Need = []string{}
	}
	if plan.Gone == nil {
		plan.Gone = []string{}
	}
	if plan.Renames == nil {
		plan.Renames = []Rename{}
	}
	httpx.WriteJSON(w, r, http.StatusOK, plan)
}

// listDeckSources returns a deck's sources.
func (h *Handler) listDeckSources(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	srcs, err := h.store.ListDeckSources(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, srcs)
}

// addDeckSource attaches a synced vault folder or note to a deck from the web UI.
func (h *Handler) addDeckSource(w http.ResponseWriter, r *http.Request) {
	deckID, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req struct {
		VaultID string   `json:"vault_id"`
		Path    string   `json:"path"`
		Kind    string   `json:"kind"`
		Exclude []string `json:"exclude"`
	}
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !httpx.IsUUID(req.VaultID) {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_vault", "vault_id must be a UUID"))
		return
	}
	if err := ValidateSourcePath(req.Path, req.Kind); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_path", err.Error()))
		return
	}
	if len(req.Exclude) > 50 {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_exclude", "at most 50 exclude patterns"))
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	src, err := h.store.AddSource(r.Context(), Source{
		DeckID:  deckID,
		VaultID: req.VaultID,
		Path:    req.Path,
		Kind:    req.Kind,
		Exclude: req.Exclude,
	}, st.Excludes)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	slog.InfoContext(r.Context(), "deck source attached", "deck_id", deckID, "vault_id", req.VaultID, "kind", req.Kind, "path", req.Path)
	httpx.WriteJSON(w, r, http.StatusCreated, src)
}

// removeSource deletes a source.
func (h *Handler) removeSource(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.store.RemoveSource(r.Context(), id, st.Excludes); err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	slog.InfoContext(r.Context(), "source removed", "source_id", id)
	w.WriteHeader(http.StatusNoContent)
}

// listDeckNotes returns a deck's notes, each tagged with the deck sources that select it.
func (h *Handler) listDeckNotes(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	notes, err := h.store.ListDeckNotes(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	srcs, err := h.store.ListDeckSources(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.settings.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	AssignSources(notes, srcs, st.Excludes)
	httpx.WriteJSON(w, r, http.StatusOK, notes)
}

// getNote returns a note with its content.
func (h *Handler) getNote(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	n, err := h.store.GetNote(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, n)
}
