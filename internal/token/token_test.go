package token

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
)

// fakeStore verifies a single known hash.
type fakeStore struct {
	Store
	valid []byte
}

// Verify implements Store.
func (f fakeStore) Verify(_ context.Context, hash []byte) (string, error) {
	if string(hash) == string(f.valid) {
		return "tok-1", nil
	}
	return "", ErrInvalid
}

func TestGenerateAndLooksValid(t *testing.T) {
	a, b := Generate(), Generate()
	if a == b || !LooksValid(a) || LooksValid("ofs_short") || LooksValid("abc") {
		t.Fatalf("unexpected token format: %q %q", a, b)
	}
}

func TestRequireToken(t *testing.T) {
	good := Generate()
	mw := RequireToken(fakeStore{valid: Hash(good)})
	var seen string
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = TokenID(r.Context()) }))

	tests := []struct {
		name, header string
		wantCode     int
	}{
		{"missing", "", 401},
		{"malformed", "Bearer nope", 401},
		{"unknown", "Bearer " + Generate(), 401},
		{"valid", "Bearer " + good, 200},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/ingest/sources", nil)
			if tc.header != "" {
				r.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
		})
	}
	if seen != "tok-1" {
		t.Fatalf("token id not in context: %q", seen)
	}
}

func TestPGStore_Lifecycle(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	s := NewPGStore(pool)

	plain := Generate()
	tok, err := s.Create(ctx, "laptop", Hash(plain))
	if err != nil {
		t.Fatal(err)
	}
	if id, err := s.Verify(ctx, Hash(plain)); err != nil || id != tok.ID {
		t.Fatalf("verify: id=%q err=%v", id, err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("list after use: %+v err=%v", list, err)
	}
	if err := s.Revoke(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(ctx, Hash(plain)); err != ErrInvalid {
		t.Fatalf("revoked token verified: %v", err)
	}
	if err := s.Revoke(ctx, "00000000-0000-0000-0000-000000000000"); err != ErrNotFound {
		t.Fatalf("revoke missing: %v", err)
	}
}

// Owner returns the fixed test account for a verified fake token.
func (f fakeStore) Owner(context.Context, string) (string, error) {
	return "00000000-0000-0000-0000-000000000001", nil
}
