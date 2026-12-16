package devtools

import (
	"errors"
	"net/http"

	"github.com/giakiet05/vaultdeck/internal/platform/httpx"
)

// Handler exposes the mock data endpoints.
type Handler struct {
	svc *Service
}

// NewHandler builds the handler.
//
// @param svc dev tools service.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register adds the dev tools routes to mux. Callers only register it when APP_MODE=dev.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/dev/mock", h.status)
	mux.HandleFunc("POST /api/dev/mock", h.create)
	mux.HandleFunc("POST /api/dev/mock/reset", h.reset)
	mux.HandleFunc("DELETE /api/dev/mock", h.delete)
}

// status reports how much mock data exists.
func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	sum, err := h.svc.Status(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, sum)
}

// create inserts mock data with a simulated review history.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	sum, err := h.svc.Create(r.Context())
	switch {
	case errors.Is(err, ErrMockExists):
		httpx.WriteError(w, r, httpx.Conflict("mock_exists", "mock data already exists; delete it first"))
	case errors.Is(err, ErrNameTaken):
		httpx.WriteError(w, r, httpx.Conflict("deck_name_taken", err.Error()+"; rename that deck first"))
	case err != nil:
		httpx.WriteError(w, r, err)
	default:
		httpx.WriteJSON(w, r, http.StatusCreated, sum)
	}
}

// reset deletes existing mock data and recreates a fresh set.
func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	sum, err := h.svc.Reset(r.Context())
	switch {
	case errors.Is(err, ErrNameTaken):
		httpx.WriteError(w, r, httpx.Conflict("deck_name_taken", err.Error()+"; rename that deck first"))
	case err != nil:
		httpx.WriteError(w, r, err)
	default:
		httpx.WriteJSON(w, r, http.StatusOK, sum)
	}
}

// delete removes all mock decks and everything in them.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	sum, err := h.svc.Delete(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, sum)
}
