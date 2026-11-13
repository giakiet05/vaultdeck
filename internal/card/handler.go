package card

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Store is the persistence the card handlers need (implemented by PGStore).
type Store interface {
	List(ctx context.Context, f Filter) (Page, error)
	Get(ctx context.Context, id string) (Card, error)
	Create(ctx context.Context, deckID string, in Input) (Card, error)
	Update(ctx context.Context, id string, in Input) (Card, error)
	Delete(ctx context.Context, id string) error
	SetStatus(ctx context.Context, id, status string) error
	ApproveDrafts(ctx context.Context, deckID string, ids []string) (approved, archived int, err error)
	RejectDrafts(ctx context.Context, deckID string, ids []string) (int, error)
}

// Handler exposes card endpoints.
type Handler struct {
	store Store
}

// NewHandler builds the card HTTP handler.
//
// @param store card persistence.
func NewHandler(store Store) *Handler { return &Handler{store: store} }

// Register adds the card routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cards", h.list)
	mux.HandleFunc("POST /api/decks/{id}/cards", h.create)
	mux.HandleFunc("GET /api/cards/{id}", h.get)
	mux.HandleFunc("PUT /api/cards/{id}", h.update)
	mux.HandleFunc("DELETE /api/cards/{id}", h.delete)
	mux.HandleFunc("POST /api/cards/{id}/archive", h.setStatus(StatusArchived))
	mux.HandleFunc("POST /api/cards/{id}/unarchive", h.setStatus(StatusActive))
	mux.HandleFunc("POST /api/decks/{id}/drafts/approve", h.approve)
	mux.HandleFunc("POST /api/decks/{id}/drafts/reject", h.reject)
}

// mapError converts store errors into API errors.
func mapError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return httpx.NotFound("card_not_found", "card not found")
	case errors.Is(err, ErrDeckNotFound):
		return httpx.NotFound("deck_not_found", "deck not found")
	default:
		return err
	}
}

// list returns a filtered page of cards.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := Filter{DeckID: q.Get("deck_id"), NoteID: q.Get("note_id"), Status: q.Get("status"), Type: q.Get("type"), Query: q.Get("q")}
	for _, id := range []string{f.DeckID, f.NoteID} {
		if id != "" && !httpx.IsUUID(id) {
			httpx.WriteError(w, r, httpx.BadRequest("invalid_query", "deck_id and note_id must be UUIDs"))
			return
		}
	}
	switch f.Status {
	case "", StatusDraft, StatusActive, StatusStale, StatusArchived:
	default:
		httpx.WriteError(w, r, httpx.BadRequest("invalid_query", "unknown status"))
		return
	}
	var err error
	if f.Limit, err = httpx.QueryInt(r, "limit", 50, 1, 500); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if f.Offset, err = httpx.QueryInt(r, "offset", 0, 0, 1_000_000); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	page, err := h.store.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, page)
}

// get returns one card.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.store.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, c)
}

// decodeInput reads and validates a card body.
func decodeInput(w http.ResponseWriter, r *http.Request) (Input, error) {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in, 0); err != nil {
		return Input{}, err
	}
	if err := in.Normalize(); err != nil {
		return Input{}, httpx.BadRequest("invalid_card", err.Error())
	}
	return in, nil
}

// create adds a manual card to a deck.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	deckID, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	in, err := decodeInput(w, r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.store.Create(r.Context(), deckID, in)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusCreated, c)
}

// update edits a card's content.
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	in, err := decodeInput(w, r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.store.Update(r.Context(), id, in)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, c)
}

// delete removes a card.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.store.Delete(r.Context(), id); err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setStatus returns a handler that moves a card to status.
func (h *Handler) setStatus(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.PathUUID(r, "id")
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if err := h.store.SetStatus(r.Context(), id, status); err != nil {
			httpx.WriteError(w, r, mapError(err))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// idsRequest optionally limits a bulk draft action to some cards.
type idsRequest struct {
	IDs []string `json:"ids"`
}

// decodeIDs reads an optional {"ids": [...]} body.
func decodeIDs(w http.ResponseWriter, r *http.Request) ([]string, error) {
	var req idsRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
			return nil, err
		}
	}
	for _, id := range req.IDs {
		if !httpx.IsUUID(id) {
			return nil, httpx.BadRequest("invalid_ids", "ids must be UUIDs")
		}
	}
	return req.IDs, nil
}

// approve activates drafts.
func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	deckID, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ids, err := decodeIDs(w, r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	approved, archived, err := h.store.ApproveDrafts(r.Context(), deckID, ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	slog.InfoContext(r.Context(), "drafts approved", "deck_id", deckID, "approved", approved, "stale_archived", archived)
	httpx.WriteJSON(w, r, http.StatusOK, map[string]int{"approved": approved, "archived": archived})
}

// reject deletes drafts.
func (h *Handler) reject(w http.ResponseWriter, r *http.Request) {
	deckID, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ids, err := decodeIDs(w, r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	n, err := h.store.RejectDrafts(r.Context(), deckID, ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	slog.InfoContext(r.Context(), "drafts rejected", "deck_id", deckID, "rejected", n)
	httpx.WriteJSON(w, r, http.StatusOK, map[string]int{"rejected": n})
}
