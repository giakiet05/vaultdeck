package settings

import (
	"net/http"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Handler exposes GET/PUT /api/settings.
type Handler struct {
	store Store
}

// NewHandler builds the settings HTTP handler.
//
// @param store settings persistence.
func NewHandler(store Store) *Handler { return &Handler{store: store} }

// Register adds the settings routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", h.get)
	mux.HandleFunc("PUT /api/settings", h.put)
	mux.HandleFunc("GET /api/settings/defaults", h.defaults)
}

// get returns the current settings.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	s, err := h.store.Get(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, s)
}

// put validates and replaces the settings.
func (h *Handler) put(w http.ResponseWriter, r *http.Request) {
	s := Defaults()
	if err := httpx.DecodeJSON(w, r, &s, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := s.Validate(); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_settings", err.Error()))
		return
	}
	if err := h.store.Put(r.Context(), s); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, s)
}

// defaults returns the built-in defaults, used by the UI's "reset" button.
func (h *Handler) defaults(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, r, http.StatusOK, Defaults())
}
