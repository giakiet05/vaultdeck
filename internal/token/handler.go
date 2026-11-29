package token

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
)

// Handler exposes token management for the admin UI.
type Handler struct {
	store Store
}

// NewHandler builds the token HTTP handler.
//
// @param store token persistence.
func NewHandler(store Store) *Handler { return &Handler{store: store} }

// Register adds the token routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tokens", h.list)
	mux.HandleFunc("POST /api/tokens", h.create)
	mux.HandleFunc("DELETE /api/tokens/{id}", h.revoke)
}

// createResponse carries the plaintext token exactly once.
type createResponse struct {
	Token
	Plaintext string `json:"token"`
}

// create issues a new token.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 100 {
		httpx.WriteError(w, r, httpx.BadRequest("invalid_name", "name must be 1-100 characters"))
		return
	}
	plain := Generate()
	t, err := h.store.Create(r.Context(), req.Name, Hash(plain))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	slog.InfoContext(r.Context(), "token created", "token_id", t.ID, "name", t.Name)
	httpx.WriteJSON(w, r, http.StatusCreated, createResponse{Token: t, Plaintext: plain})
}

// list returns token metadata.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ts, err := h.store.List(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, r, http.StatusOK, ts)
}

// revoke disables a token.
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.store.Revoke(r.Context(), id); errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, r, httpx.NotFound("token_not_found", "token not found"))
		return
	} else if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	slog.InfoContext(r.Context(), "token revoked", "token_id", id)
	w.WriteHeader(http.StatusNoContent)
}

type ctxKey struct{}

// TokenID returns the ID of the token that authenticated the request, or "".
//
// @param ctx a context that passed through RequireToken.
func TokenID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// RequireToken rejects requests without a valid "Authorization: Bearer ofs_..." header.
//
// @param store used to verify the token.
// @returns the middleware.
func RequireToken(store Store) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			plain, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || !LooksValid(plain) {
				httpx.WriteError(w, r, &httpx.Error{Status: http.StatusUnauthorized, Code: "unauthorized",
					Message: "missing or malformed bearer token"})
				return
			}
			id, err := store.Verify(r.Context(), Hash(plain))
			if errors.Is(err, ErrInvalid) {
				httpx.WriteError(w, r, &httpx.Error{Status: http.StatusUnauthorized, Code: "unauthorized",
					Message: "invalid or revoked token"})
				return
			}
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			owner, err := store.Owner(r.Context(), id)
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(account.WithID(r.Context(), owner), ctxKey{}, id)))
		})
	}
}
