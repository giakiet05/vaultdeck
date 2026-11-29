// Package token manages the bearer tokens that clients (the Obsidian plugin) use
// to call the ingest API. Only SHA-256 hashes are stored; the plaintext is shown once.
package token

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
)

// prefix makes tokens recognizable in config files and secret scanners.
const prefix = "ofs_"

// ErrNotFound is returned when a token does not exist.
var ErrNotFound = errors.New("token not found")

// ErrInvalid is returned when a presented token is unknown or revoked.
var ErrInvalid = errors.New("invalid or revoked token")

// Token is the stored metadata of a client token (never the plaintext).
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// Store persists tokens.
type Store interface {
	// Create stores a new token hash and returns its metadata.
	Create(ctx context.Context, name string, hash []byte) (Token, error)
	// List returns every token, newest first.
	List(ctx context.Context) ([]Token, error)
	// Revoke marks a token revoked; ErrNotFound if it does not exist.
	Revoke(ctx context.Context, id string) error
	// Verify finds an active token by hash, records its use and returns its ID; ErrInvalid otherwise.
	Verify(ctx context.Context, hash []byte) (string, error)
	// Owner returns the account of an already-verified token.
	Owner(ctx context.Context, id string) (string, error)
}

// Hash returns the SHA-256 of a plaintext token.
//
// @param plaintext the token as presented by a client.
func Hash(plaintext string) []byte {
	sum := sha256.Sum256([]byte(plaintext))
	return sum[:]
}

// Generate returns a new random plaintext token ("ofs_" + 26 base32 chars, 130 bits).
func Generate() string { return prefix + rand.Text() }

// LooksValid performs a cheap format check before hitting the database.
//
// @param plaintext the presented token.
func LooksValid(plaintext string) bool {
	return strings.HasPrefix(plaintext, prefix) && len(plaintext) == len(prefix)+26
}

// PGStore is the PostgreSQL implementation of Store.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore builds a PGStore.
//
// @param pool database pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

// Create implements Store.
func (s *PGStore) Create(ctx context.Context, name string, hash []byte) (Token, error) {
	var t Token
	err := s.pool.QueryRow(ctx,
		`INSERT INTO tokens (name, token_hash,user_id) VALUES ($1, $2,$3)
		 RETURNING id, name, created_at, last_used_at, revoked_at`, name, hash, account.ID(ctx)).
		Scan(&t.ID, &t.Name, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt)
	if err != nil {
		return Token{}, fmt.Errorf("failed to create token: %w", err)
	}
	return t, nil
}

// List implements Store.
func (s *PGStore) List(ctx context.Context) ([]Token, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, created_at, last_used_at, revoked_at FROM tokens WHERE `+account.Predicate(ctx, "user_id")+` ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("failed to list tokens: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Token, error) {
		var t Token
		err := row.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan tokens: %w", err)
	}
	return out, nil
}

// Revoke implements Store.
func (s *PGStore) Revoke(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1 AND `+account.Predicate(ctx, "user_id"), id)
	if err != nil {
		return fmt.Errorf("failed to revoke token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Verify implements Store.
func (s *PGStore) Verify(ctx context.Context, hash []byte) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`UPDATE tokens SET last_used_at = now()
		 WHERE token_hash = $1 AND revoked_at IS NULL
		 RETURNING id`, hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalid
	}
	if err != nil {
		return "", fmt.Errorf("failed to verify token: %w", err)
	}
	return id, nil
}

// Owner resolves a credential to its account after Verify has validated its hash.
func (s *PGStore) Owner(ctx context.Context, id string) (string, error) {
	var owner string
	if err := s.pool.QueryRow(ctx, `SELECT user_id FROM tokens WHERE id=$1 AND revoked_at IS NULL`, id).Scan(&owner); err != nil {
		return "", fmt.Errorf("load token owner: %w", err)
	}
	return owner, nil
}
