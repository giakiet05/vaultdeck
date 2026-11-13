package settings

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store persists the global settings document.
type Store interface {
	// Get returns the stored settings merged onto Defaults (new keys get defaults).
	Get(ctx context.Context) (Settings, error)
	// Put replaces the stored settings.
	Put(ctx context.Context, s Settings) error
}

// PGStore is the PostgreSQL implementation of Store.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore builds a PGStore.
//
// @param pool database pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

// Get implements Store.
func (s *PGStore) Get(ctx context.Context) (Settings, error) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT data FROM settings WHERE id = 1`).Scan(&raw); err != nil {
		return Settings{}, fmt.Errorf("failed to load settings: %w", err)
	}
	out := Defaults()
	if err := json.Unmarshal(raw, &out); err != nil {
		return Settings{}, fmt.Errorf("failed to decode settings: %w", err)
	}
	return out, nil
}

// Put implements Store.
func (s *PGStore) Put(ctx context.Context, st Settings) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("failed to encode settings: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE settings SET data = $1, updated_at = now() WHERE id = 1`, raw); err != nil {
		return fmt.Errorf("failed to save settings: %w", err)
	}
	return nil
}
