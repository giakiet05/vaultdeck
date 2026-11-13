package generation

import (
	"errors"
	"net/http"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Handler exposes sync jobs and card regeneration.
type Handler struct {
	svc *Service
}

// NewHandler builds the generation HTTP handler.
//
// @param svc generation service.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register adds the generation routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/decks/{id}/sync", h.sync)
	mux.HandleFunc("GET /api/decks/{id}/jobs", h.deckJobs)
	mux.HandleFunc("GET /api/jobs", h.allJobs)
	mux.HandleFunc("GET /api/jobs/{id}", h.job)
	mux.HandleFunc("POST /api/cards/{id}/regenerate", h.regenerate)
}

// mapError converts service errors into API errors.
func mapError(err error) error {
	switch {
	case errors.Is(err, ErrDeckNotFound):
		return httpx.NotFound("deck_not_found", "deck not found")
	case errors.Is(err, ErrJobNotFound):
		return httpx.NotFound("job_not_found", "job not found")
	case errors.Is(err, card.ErrNotFound):
		return httpx.NotFound("card_not_found", "card not found")
	case errors.Is(err, ErrNoNote):
		return httpx.Unprocessable("no_source_note", err.Error())
	case errors.Is(err, ErrNoCandidate):
		return httpx.Unprocessable("no_candidate", err.Error())
	case errors.Is(err, llm.ErrNotConfigured):
		return httpx.Unprocessable("llm_not_configured", err.Error())
	default:
		return err
	}
}

// sync starts (or returns the running) generation job of a deck.
func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	job, _, err := h.svc.Sync(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusAccepted, job)
}

// deckJobs lists recent jobs of a deck.
func (h *Handler) deckJobs(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.listJobs(w, r, id)
}

// allJobs lists recent jobs of every deck.
func (h *Handler) allJobs(w http.ResponseWriter, r *http.Request) {
	h.listJobs(w, r, "")
}

// listJobs writes up to ?limit (default 20) jobs.
func (h *Handler) listJobs(w http.ResponseWriter, r *http.Request, deckID string) {
	limit, err := httpx.QueryInt(r, "limit", 20, 1, 200)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	jobs, err := h.svc.ListJobs(r.Context(), deckID, limit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, jobs)
}

// job returns one job (polled by the UI for progress).
func (h *Handler) job(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	j, err := h.svc.GetJob(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, j)
}

// regenerate replaces one card's content with a fresh model suggestion.
func (h *Handler) regenerate(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.RegenerateCard(r.Context(), id); err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
