package review

import (
	"errors"
	"net/http"
	"strings"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Handler exposes the review queue and stats.
type Handler struct {
	svc *Service
}

// NewHandler builds the review HTTP handler.
//
// @param svc review service.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register adds the review routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/review/next", h.next)
	mux.HandleFunc("POST /api/review/{id}", h.rate)
	mux.HandleFunc("POST /api/review/{id}/grade", h.grade)
	mux.HandleFunc("GET /api/stats", h.stats)
}

// mapError converts service errors into API errors.
func mapError(err error) error {
	switch {
	case errors.Is(err, card.ErrNotFound):
		return httpx.NotFound("card_not_found", "card not found")
	case errors.Is(err, ErrDeckNotFound):
		return httpx.NotFound("deck_not_found", "deck not found")
	case errors.Is(err, ErrNotReviewable):
		return httpx.Conflict("not_reviewable", "only active cards can be reviewed")
	case errors.Is(err, ErrNotChallenge):
		return httpx.Conflict("not_challenge", "only challenge cards can be graded")
	case errors.Is(err, llm.ErrNotConfigured):
		return httpx.Unprocessable("llm_not_configured", "grading needs an LLM provider: set OPENAI_API_KEY")
	case errors.Is(err, ErrGradingFailed):
		return &httpx.Error{Status: http.StatusBadGateway, Code: "grading_failed",
			Message: "the LLM could not grade this answer, try again", Err: err}
	default:
		return err
	}
}

// deckParam reads an optional ?deck_id.
func deckParam(r *http.Request) (string, error) {
	id := r.URL.Query().Get("deck_id")
	if id != "" && !httpx.IsUUID(id) {
		return "", httpx.BadRequest("invalid_query", "deck_id must be a UUID")
	}
	return id, nil
}

// next returns the next card to review.
func (h *Handler) next(w http.ResponseWriter, r *http.Request) {
	deckID, err := deckParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	mode := r.URL.Query().Get("mode")
	if !ValidMode(mode) {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_query", "mode must be all, quick or deep"))
		return
	}
	n, err := h.svc.Next(r.Context(), deckID, mode)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, n)
}

// rate records an answer.
func (h *Handler) rate(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req struct {
		Rating Rating `json:"rating"`
	}
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !req.Rating.Valid() {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_rating", "rating must be 1 (again), 2 (hard), 3 (good) or 4 (easy)"))
		return
	}
	sched, err := h.svc.Rate(r.Context(), id, req.Rating)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, sched)
}

// maxAnswerLen caps a graded answer, keeping LLM cost bounded.
const maxAnswerLen = 4000

// grade judges a written answer to a challenge card.
func (h *Handler) grade(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req struct {
		Answer string `json:"answer"`
	}
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	req.Answer = strings.TrimSpace(req.Answer)
	if req.Answer == "" || len([]rune(req.Answer)) > maxAnswerLen {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_answer", "answer must be 1-4000 characters"))
		return
	}
	g, err := h.svc.Grade(r.Context(), id, req.Answer)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, g)
}

// stats returns review statistics.
func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	deckID, err := deckParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.svc.Stats(r.Context(), deckID)
	if err != nil {
		httpx.WriteError(w, r, mapError(err))
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, st)
}
