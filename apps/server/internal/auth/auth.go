// Package auth implements Google sign-in and revocable browser sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/giakiet05/vaultdeck/internal/account"
	"github.com/giakiet05/vaultdeck/internal/platform/httpx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
)

const sessionCookie = "vaultdeck_session"
const loginCookie = "vaultdeck_login"

// User is the public account profile; Google subject remains server-side.
type User struct {
	ID      string `json:"id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture,omitempty"`
}

// Identity is a verified provider identity, including the login nonce.
type Identity struct {
	Subject, Email, Name, Nonce, Picture string
	EmailVerified                        bool
}

// Provider performs the browser authorization flow and verifies identity tokens.
type Provider interface {
	URL(state, nonce, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (Identity, error)
}

// Google implements OpenID Connect with Google's fixed discovery endpoints.
type Google struct {
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client
}

// NewGoogle constructs the provider without making startup depend on Google's availability.
// Keys are fetched and cached by the verifier when a login requires verification.
func NewGoogle(clientID, secret, origin string) *Google {
	client := &http.Client{Timeout: 15 * time.Second}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	return &Google{config: oauth2.Config{ClientID: clientID, ClientSecret: secret,
		RedirectURL: origin + "/api/auth/google/callback", Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
		Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams}},
		verifier: oidc.NewVerifier("https://accounts.google.com", oidc.NewRemoteKeySet(ctx, "https://www.googleapis.com/oauth2/v3/certs"), &oidc.Config{ClientID: clientID}), client: client}
}

// URL returns a Google authorization URL with replay and code-interception protection.
func (g *Google) URL(state, nonce, verifier string) string {
	return g.config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
}

// Exchange redeems a single-use code and verifies the returned Google ID token.
func (g *Google) Exchange(ctx context.Context, code, verifier string) (Identity, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, g.client)
	tok, err := g.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange Google code: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("Google response has no ID token")
	}
	id, err := g.verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("verify Google identity: %w", err)
	}
	var claims struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Picture  string `json:"picture"`
		Verified bool   `json:"email_verified"`
		Nonce    string `json:"nonce"`
	}
	if err := id.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("decode Google identity: %w", err)
	}
	return Identity{Subject: id.Subject, Email: claims.Email, Name: claims.Name, EmailVerified: claims.Verified, Nonce: claims.Nonce, Picture: claims.Picture}, nil
}

// Config describes the canonical API origin, optional separate web UI origin,
// dev-route policy, dev auth bypass, and explicitly admitted accounts.
type Config struct {
	Origin          string
	WebOrigin       string
	AllowDevRoutes  bool
	DevAuthDisabled bool
	AllowedEmails   []string
}

// webOrigin returns the configured browser UI origin, falling back to API Origin.
func (h *Handler) webOrigin() string {
	if h.cfg.WebOrigin != "" {
		return h.cfg.WebOrigin
	}
	return h.cfg.Origin
}

// isCrossOrigin reports whether the web UI is served from a different origin than the API.
func (h *Handler) isCrossOrigin() bool {
	return h.webOrigin() != "" && h.cfg.Origin != "" && h.webOrigin() != h.cfg.Origin
}

// Handler owns authentication routes and the API session boundary.
type Handler struct {
	pool     *pgxpool.Pool
	provider Provider
	cfg      Config
	now      func() time.Time
}

// session is request-local authentication data, never returned as a credential.
type session struct {
	User User
	CSRF string
}

// sessionKey prevents collisions with application context values.
type sessionKey struct{}

// NewHandler constructs authentication using a provider, or nil for configuration-only mode.
func NewHandler(pool *pgxpool.Pool, provider Provider, cfg Config) *Handler {
	return &Handler{pool: pool, provider: provider, cfg: cfg, now: time.Now}
}

// Register installs the browser authentication endpoints.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/google/start", h.start)
	mux.HandleFunc("GET /api/auth/google/callback", h.callback)
	mux.HandleFunc("GET /api/auth/status", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, r, 200, map[string]bool{"configured": h.provider != nil && len(h.cfg.AllowedEmails) > 0})
	})
	mux.HandleFunc("GET /api/auth/me", h.me)
	mux.HandleFunc("POST /api/auth/logout", h.logout)
}

// hash returns an irreversible digest suitable for persisted bearer credentials.
func hash(s string) []byte { v := sha256.Sum256([]byte(s)); return v[:] }

// cookie sets a host-only cookie, using SameSite=None; Secure when serving a separate HTTPS web origin.
func (h *Handler) cookie(w http.ResponseWriter, name, value string, age int) {
	secure := strings.HasPrefix(h.cfg.Origin, "https://") || strings.HasPrefix(h.webOrigin(), "https://")
	sameSite := http.SameSiteLaxMode
	if h.isCrossOrigin() && secure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   age,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
}

// CORS adds cross-origin headers for the configured WebOrigin and short-circuits preflight requests.
//
// @param next downstream handler.
// @returns middleware enforcing exact WebOrigin CORS matching.
func (h *Handler) CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := h.webOrigin()
		if origin != "" && allowed != "" && origin == allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// allowed checks the private deployment's explicit verified-email allowlist.
func (h *Handler) allowed(email string) bool {
	for _, v := range h.cfg.AllowedEmails {
		if strings.EqualFold(strings.TrimSpace(v), email) {
			return true
		}
	}
	return false
}

// start persists a short-lived, browser-bound authorization transaction.
func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	if h.provider == nil || len(h.cfg.AllowedEmails) == 0 {
		httpx.WriteError(w, r, &httpx.Error{Status: 503, Code: "auth_not_configured", Message: "Google sign-in requires server configuration"})
		return
	}
	state, browser, nonce, verifier := rand.Text(), rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	err := pgx.BeginFunc(r.Context(), h.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `DELETE FROM login_transactions WHERE expires_at <= $1`, h.now()); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `INSERT INTO login_transactions(state_hash,browser_hash,nonce,verifier,expires_at) VALUES($1,$2,$3,$4,$5)`, hash(state), hash(browser), nonce, verifier, h.now().Add(10*time.Minute))
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("create login transaction: %w", err))
		return
	}
	h.cookie(w, loginCookie, browser, 600)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, h.provider.URL(state, nonce, verifier), http.StatusFound)
}

// callback consumes browser-bound state, verifies identity, and rotates the local session.
func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	fail := func(code string) {
		httpx.WriteError(w, r, &httpx.Error{Status: 401, Code: code, Message: "Sign-in failed. Please start again."})
	}
	browser, err := r.Cookie(loginCookie)
	if h.provider == nil || err != nil || r.URL.Query().Get("state") == "" {
		fail("invalid_login")
		return
	}
	var nonce, verifier string
	err = h.pool.QueryRow(r.Context(), `DELETE FROM login_transactions WHERE state_hash=$1 AND browser_hash=$2 AND expires_at>$3 RETURNING nonce,verifier`, hash(r.URL.Query().Get("state")), hash(browser.Value), h.now()).Scan(&nonce, &verifier)
	h.cookie(w, loginCookie, "", -1)
	if errors.Is(err, pgx.ErrNoRows) {
		fail("invalid_login")
		return
	}
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("consume login transaction: %w", err))
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		fail("login_denied")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	identity, err := h.provider.Exchange(ctx, code, verifier)
	if err != nil {
		// Provider responses can contain credentials; log the failure category only.
		slog.WarnContext(ctx, "Google identity verification failed", "request_id", httpx.RequestID(ctx), "error_type", fmt.Sprintf("%T", err))
		fail("invalid_identity")
		return
	}
	if identity.Subject == "" || !identity.EmailVerified || subtle.ConstantTimeCompare([]byte(nonce), []byte(identity.Nonce)) != 1 {
		fail("invalid_identity")
		return
	}
	if !h.allowed(identity.Email) {
		httpx.WriteError(w, r, &httpx.Error{Status: 403, Code: "account_not_allowed", Message: "This private server has not enabled your account"})
		return
	}
	plain, csrf := rand.Text(), rand.Text()
	err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO users(google_sub,email,name,picture) VALUES($1,$2,$3,$4) ON CONFLICT(google_sub) DO UPDATE SET email=EXCLUDED.email,name=EXCLUDED.name,picture=EXCLUDED.picture RETURNING id`, identity.Subject, identity.Email, identity.Name, identity.Picture).Scan(&id); err != nil {
			return err
		}
		if old, e := r.Cookie(sessionCookie); e == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, hash(old.Value)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE expires_at<=$1`, h.now()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,csrf_token,expires_at) VALUES($1,$2,$3,$4)`, hash(plain), id, csrf, h.now().Add(30*24*time.Hour))
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("establish session: %w", err))
		return
	}
	h.cookie(w, sessionCookie, plain, 30*24*3600)
	target := "/"
	if h.isCrossOrigin() {
		target = h.webOrigin() + "/"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// Gate authenticates browser APIs; ingest routes retain their separate bearer-token boundary.
func (h *Handler) Gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") || p == "/api/health" || p == "/api/auth/status" || p == "/api/auth/google/start" || p == "/api/auth/google/callback" || strings.HasPrefix(p, "/api/ingest/") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(p, "/api/dev/") && !h.cfg.AllowDevRoutes {
			httpx.WriteError(w, r, httpx.NotFound("route_not_found", "route not found"))
			return
		}
		if h.cfg.DevAuthDisabled {
			devSession := session{
				User: User{ID: account.LegacyID, Email: "dev@localhost", Name: "Dev User"},
				CSRF: "dev-csrf",
			}
			ctx := context.WithValue(account.WithID(r.Context(), account.LegacyID), sessionKey{}, devSession)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			unauthorized(w, r)
			return
		}
		var s session
		err = h.pool.QueryRow(r.Context(), `SELECT u.id,u.email,u.name,u.picture,s.csrf_token FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>$2 AND u.google_sub IS NOT NULL`, hash(c.Value), h.now()).Scan(&s.User.ID, &s.User.Email, &s.User.Name, &s.User.Picture, &s.CSRF)
		if errors.Is(err, pgx.ErrNoRows) {
			unauthorized(w, r)
			return
		}
		if err != nil {
			httpx.WriteError(w, r, fmt.Errorf("load session: %w", err))
			return
		}
		if !h.allowed(s.User.Email) {
			unauthorized(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			if !validOrigin(r, h.webOrigin()) || subtle.ConstantTimeCompare([]byte(s.CSRF), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				httpx.WriteError(w, r, &httpx.Error{Status: 403, Code: "csrf_failed", Message: "Refresh the page before trying again"})
				return
			}
		}
		ctx := context.WithValue(account.WithID(r.Context(), s.User.ID), sessionKey{}, s)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// validOrigin validates the exact configured origin or a same-origin Referer fallback.
func validOrigin(r *http.Request, origin string) bool {
	if v := r.Header.Get("Origin"); v != "" {
		return v == origin
	}
	u, err := url.Parse(r.Referer())
	return err == nil && u.Scheme+"://"+u.Host == origin
}

// unauthorized returns the stable response used for missing or expired sessions.
func unauthorized(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, &httpx.Error{Status: 401, Code: "unauthorized", Message: "Sign in to continue"})
}

// me returns the authenticated profile and a session-bound anti-CSRF token.
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	s, ok := r.Context().Value(sessionKey{}).(session)
	if !ok {
		unauthorized(w, r)
		return
	}
	httpx.WriteJSON(w, r, 200, map[string]any{"user": s.User, "csrf_token": s.CSRF})
}

// logout revokes the current browser session without changing plugin credentials.
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if h.cfg.DevAuthDisabled {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		unauthorized(w, r)
		return
	}
	if _, err := h.pool.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, hash(c.Value)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.cookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
