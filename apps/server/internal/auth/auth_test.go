package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/giakiet05/vaultdeck/internal/account"
	"github.com/giakiet05/vaultdeck/internal/platform/dbtest"
)

// fakeProvider records the nonce and returns a controlled verified identity.
type fakeProvider struct {
	nonce    string
	identity Identity
	err      error
}

// URL records the transaction nonce just as an external identity provider receives it.
func (p *fakeProvider) URL(state, nonce, verifier string) string {
	p.nonce = nonce
	return "https://login.example/authorize?state=" + url.QueryEscape(state)
}

// Exchange returns deterministic identity claims without contacting Google.
func (p *fakeProvider) Exchange(context.Context, string, string) (Identity, error) {
	v := p.identity
	if v.Nonce == "" {
		v.Nonce = p.nonce
	}
	return v, p.err
}

// authRequest sends an HTTP request through the real router and authentication boundary.
func authRequest(h http.Handler, method, path string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	r.Header.Set("Origin", "http://localhost:8090")
	r.Header.Set("X-CSRF-Token", csrf)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestLoginLifecycle(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	p := &fakeProvider{identity: Identity{Subject: "google-user", Email: "owner@example.com", Name: "Owner", Picture: "https://example.com/avatar.jpg", EmailVerified: true}}
	a := NewHandler(pool, p, Config{Origin: "http://localhost:8090", AllowedEmails: []string{"owner@example.com"}})
	mux := http.NewServeMux()
	a.Register(mux)
	mux.HandleFunc("POST /api/private", func(w http.ResponseWriter, r *http.Request) {
		if account.ID(r.Context()) == account.LegacyID {
			t.Error("legacy identity reached private handler")
		}
		w.WriteHeader(204)
	})
	h := a.Gate(mux)
	if w := authRequest(h, "GET", "/api/auth/me", nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	start := authRequest(h, "GET", "/api/auth/google/start", nil, "")
	if start.Code != 302 {
		t.Fatal(start.Body.String())
	}
	u, err := url.Parse(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/auth/google/callback?state=" + u.Query().Get("state") + "&code=valid"
	cookies := start.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatal("missing browser binding")
	}
	if w := authRequest(h, "GET", path, nil, ""); w.Code != 401 {
		t.Fatal("unbound callback accepted")
	}
	callback := authRequest(h, "GET", path, cookies[0], "")
	if callback.Code != 303 {
		t.Fatal(callback.Body.String())
	}
	var sessionCookieValue *http.Cookie
	for _, c := range callback.Result().Cookies() {
		if c.Name == sessionCookie {
			sessionCookieValue = c
		}
	}
	if sessionCookieValue == nil {
		t.Fatal("no session cookie")
	}
	if w := authRequest(h, "GET", path, cookies[0], ""); w.Code != 401 {
		t.Fatal("replayed state accepted")
	}
	me := authRequest(h, "GET", "/api/auth/me", sessionCookieValue, "")
	if me.Code != 200 || !strings.Contains(me.Body.String(), "owner@example.com") || !strings.Contains(me.Body.String(), "https://example.com/avatar.jpg") {
		t.Fatal(me.Body.String())
	}
	var csrf string
	if err := pool.QueryRow(context.Background(), `SELECT csrf_token FROM sessions WHERE token_hash=$1`, hash(sessionCookieValue.Value)).Scan(&csrf); err != nil {
		t.Fatal(err)
	}
	if w := authRequest(h, "POST", "/api/private", sessionCookieValue, ""); w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	badOrigin := httptest.NewRequest("POST", "/api/private", nil)
	badOrigin.AddCookie(sessionCookieValue)
	badOrigin.Header.Set("Origin", "https://evil.example")
	badOrigin.Header.Set("X-CSRF-Token", csrf)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, badOrigin)
	if w.Code != 403 {
		t.Fatal("cross-origin mutation accepted")
	}
	if w := authRequest(h, "POST", "/api/private", sessionCookieValue, csrf); w.Code != 204 {
		t.Fatal(w.Body.String())
	}
	// A new handler simulates process restart while using the persisted session.
	restarted := NewHandler(pool, p, a.cfg).Gate(mux)
	if w := authRequest(restarted, "GET", "/api/auth/me", sessionCookieValue, ""); w.Code != 200 {
		t.Fatal("restart lost session")
	}
	if w := authRequest(h, "POST", "/api/auth/logout", sessionCookieValue, csrf); w.Code != 204 {
		t.Fatal(w.Body.String())
	}
	if w := authRequest(h, "GET", "/api/auth/me", sessionCookieValue, ""); w.Code != 401 {
		t.Fatal("logged-out session accepted")
	}
}

func TestLoginRejectsInvalidIdentity(t *testing.T) {
	for _, tc := range []struct {
		name     string
		identity Identity
		err      error
		expire   bool
		want     int
	}{
		{"unverified email", Identity{Subject: "s", Email: "owner@example.com"}, nil, false, 401},
		{"wrong nonce", Identity{Subject: "s", Email: "owner@example.com", EmailVerified: true, Nonce: "wrong"}, nil, false, 401},
		{"unlisted email", Identity{Subject: "s", Email: "other@example.com", EmailVerified: true}, nil, false, 403},
		{"missing subject", Identity{Email: "owner@example.com", EmailVerified: true}, nil, false, 401},
		{"exchange error", Identity{}, errors.New("provider failure"), false, 401},
		{"expired state", Identity{Subject: "s", Email: "owner@example.com", EmailVerified: true}, nil, true, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := dbtest.NewMigratedPool(t)
			p := &fakeProvider{identity: tc.identity, err: tc.err}
			a := NewHandler(pool, p, Config{Origin: "https://flashcards.example", AllowedEmails: []string{"owner@example.com"}})
			mux := http.NewServeMux()
			a.Register(mux)
			h := a.Gate(mux)
			start := authRequest(h, "GET", "/api/auth/google/start", nil, "")
			u, err := url.Parse(start.Header().Get("Location"))
			if err != nil {
				t.Fatal(err)
			}
			if !start.Result().Cookies()[0].Secure {
				t.Fatal("HTTPS login cookie is not secure")
			}
			if tc.expire {
				a.now = func() time.Time { return time.Now().Add(time.Hour) }
			}
			w := authRequest(h, "GET", "/api/auth/google/callback?state="+u.Query().Get("state")+"&code=x", start.Result().Cookies()[0], "")
			if w.Code != tc.want {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			var count int
			if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("failed login created session: %d %v", count, err)
			}
		})
	}
}

func TestGoogleAuthorizationURL(t *testing.T) {
	g := NewGoogle("client", "secret", "https://flashcards.example")
	u, err := url.Parse(g.URL("state", "nonce", "verifier"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	for k, want := range map[string]string{"client_id": "client", "response_type": "code", "state": "state", "nonce": "nonce", "redirect_uri": "https://flashcards.example/api/auth/google/callback", "code_challenge_method": "S256"} {
		if q.Get(k) != want {
			t.Errorf("%s=%q", k, q.Get(k))
		}
	}
	if q.Get("code_challenge") == "" || strings.Contains(u.String(), "secret") {
		t.Fatal("invalid public authorization URL")
	}
}

func TestOriginValidation(t *testing.T) {
	for _, tc := range []struct {
		origin, referer string
		want            bool
	}{
		{"https://app.example", "", true}, {"https://app.example.evil", "", false}, {"null", "", false}, {"", "https://app.example/decks", true}, {"", "", false},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Referer", tc.referer)
		if got := validOrigin(r, "https://app.example"); got != tc.want {
			t.Errorf("origin=%q referer=%q got=%v", tc.origin, tc.referer, got)
		}
	}
}

func TestCORSAndCrossOriginSession(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	p := &fakeProvider{identity: Identity{Subject: "google-cross", Email: "owner@example.com", Name: "Owner", EmailVerified: true}}
	a := NewHandler(pool, p, Config{
		Origin:         "https://api.example.com",
		WebOrigin:      "https://app.example.com",
		AllowedEmails:  []string{"owner@example.com"},
		AllowDevRoutes: true,
	})
	mux := http.NewServeMux()
	a.Register(mux)
	mux.HandleFunc("GET /api/dev/mock", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := a.CORS(a.Gate(mux))

	// Allowed preflight returns 204 with CORS headers without requiring a session.
	pre := httptest.NewRequest("OPTIONS", "/api/decks", nil)
	pre.Header.Set("Origin", "https://app.example.com")
	preRec := httptest.NewRecorder()
	h.ServeHTTP(preRec, pre)
	if preRec.Code != http.StatusNoContent {
		t.Fatalf("preflight status=%d", preRec.Code)
	}
	if preRec.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" ||
		preRec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("missing CORS headers: %+v", preRec.Header())
	}

	// Disallowed origin gets no Access-Control-Allow-Origin header.
	evil := httptest.NewRequest("OPTIONS", "/api/decks", nil)
	evil.Header.Set("Origin", "https://evil.example.com")
	evilRec := httptest.NewRecorder()
	h.ServeHTTP(evilRec, evil)
	if evilRec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unexpected CORS header for evil origin: %q", evilRec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Cross-origin HTTPS callback sets SameSite=None; Secure and redirects to WebOrigin.
	start := httptest.NewRequest("GET", "/api/auth/google/start", nil)
	startRec := httptest.NewRecorder()
	h.ServeHTTP(startRec, start)
	u, err := url.Parse(startRec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	cb := httptest.NewRequest("GET", "/api/auth/google/callback?state="+u.Query().Get("state")+"&code=ok", nil)
	cb.AddCookie(startRec.Result().Cookies()[0])
	cbRec := httptest.NewRecorder()
	h.ServeHTTP(cbRec, cb)
	if cbRec.Code != http.StatusSeeOther || cbRec.Header().Get("Location") != "https://app.example.com/" {
		t.Fatalf("callback redirect=%d loc=%q", cbRec.Code, cbRec.Header().Get("Location"))
	}
	var sess *http.Cookie
	for _, c := range cbRec.Result().Cookies() {
		if c.Name == sessionCookie {
			sess = c
		}
	}
	if sess == nil || !sess.Secure || sess.SameSite != http.SameSiteNoneMode {
		t.Fatalf("expected SameSite=None; Secure cookie, got %+v", sess)
	}
}

func TestDevAuthDisabledBypassesGate(t *testing.T) {
	a := NewHandler(nil, nil, Config{
		Origin:          "http://localhost:8090",
		WebOrigin:       "http://localhost:3000",
		AllowDevRoutes:  true,
		DevAuthDisabled: true,
	})
	mux := http.NewServeMux()
	a.Register(mux)
	mux.HandleFunc("POST /api/private", func(w http.ResponseWriter, r *http.Request) {
		if account.ID(r.Context()) != account.LegacyID {
			t.Fatalf("unexpected account id: %s", account.ID(r.Context()))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	h := a.CORS(a.Gate(mux))

	meRec := httptest.NewRecorder()
	h.ServeHTTP(meRec, httptest.NewRequest("GET", "/api/auth/me", nil))
	if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), "dev@localhost") {
		t.Fatalf("me in dev auth bypass: %d %s", meRec.Code, meRec.Body.String())
	}

	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, httptest.NewRequest("POST", "/api/private", nil))
	if postRec.Code != http.StatusNoContent {
		t.Fatalf("private POST in dev auth bypass: %d %s", postRec.Code, postRec.Body.String())
	}
}
