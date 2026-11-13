package deck

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Handler exposes deck CRUD.
type Handler struct {
	store Store
}

// NewHandler builds the deck HTTP handler.
//
// @param store deck persistence.
func NewHandler(store Store) *Handler { return &Handler{store: store} }

// Register adds the deck routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/decks", h.list)
	mux.HandleFunc("POST /api/decks", h.create)
	mux.HandleFunc("GET /api/decks/{id}", h.get)
	mux.HandleFunc("PUT /api/decks/{id}", h.update)
	mux.HandleFunc("DELETE /api/decks/{id}", h.delete)
}

// MapError converts deck store errors into API errors. Exported for reuse by
// other modules that look decks up.
//
// @param err an error from Store.
// @returns an *httpx.Error for known cases, err otherwise.
func MapError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return httpx.NotFound("deck_not_found", "deck not found")
	case errors.Is(err, ErrNameTaken):
		return httpx.Conflict("deck_name_taken", "a deck with this name already exists")
	default:
		return err
	}
}

// list returns every deck.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ds, err := h.store.List(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, ds)
}

// get returns one deck.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	d, err := h.store.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, MapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, d)
}

// create adds a deck.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := in.Normalize(); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_deck", err.Error()))
		return
	}
	d, err := h.store.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, MapError(err))
		return
	}
	slog.InfoContext(r.Context(), "deck created", "deck_id", d.ID, "name", d.Name)
	httpx.WriteJSON(w, r, http.StatusCreated, d)
}

// update replaces a deck's name, description and options.
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := in.Normalize(); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_deck", err.Error()))
		return
	}
	d, err := h.store.Update(r.Context(), id, in)
	if err != nil {
		httpx.WriteError(w, r, MapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, d)
}

// delete removes a deck and everything in it.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.store.Delete(r.Context(), id); err != nil {
		httpx.WriteError(w, r, MapError(err))
		return
	}
	slog.InfoContext(r.Context(), "deck deleted", "deck_id", id)
	w.WriteHeader(http.StatusNoContent)
}
