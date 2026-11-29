// Package account carries authenticated ownership through application operations.
package account

import (
	"context"
	"fmt"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
	"github.com/jackc/pgx/v5"
)

// LegacyID owns pre-authentication content until an operator transfers it.
const LegacyID = "00000000-0000-0000-0000-000000000001"

// contextKey keeps account identity separate from caller-supplied request data.
type contextKey struct{}

// WithID returns a context carrying a validated internal account UUID.
// Invalid identities panic to prevent accidentally constructing SQL from untrusted data.
func WithID(ctx context.Context, id string) context.Context {
	if !httpx.IsUUID(id) {
		panic("invalid internal account UUID")
	}
	return context.WithValue(ctx, contextKey{}, id)
}

// ID returns the authenticated account or the inaccessible legacy owner for internal legacy operations.
// HTTP entry points must authenticate before calling application services.
func ID(ctx context.Context) string {
	if id, ok := ctx.Value(contextKey{}).(string); ok {
		return id
	}
	return LegacyID
}

// Predicate builds an ownership condition from an internal UUID and a fixed code-owned column.
// Both inputs are internal; request fields must never be used as column names.
func Predicate(ctx context.Context, column string) string {
	return column + " = '" + ID(ctx) + "'::uuid"
}

// DeckPredicate limits a fixed deck-ID column to decks owned by the current account.
func DeckPredicate(ctx context.Context, column string) string {
	return column + " IN (SELECT id FROM decks WHERE " + Predicate(ctx, "user_id") + ")"
}

// Querier is the database operation required for ownership checks.
type Querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Require checks access to an existing resource using a fixed resource kind and UUID.
// Missing and inaccessible resources produce the same 404 response.
func Require(ctx context.Context, db Querier, kind, id string) error {
	var query string
	switch kind {
	case "deck":
		query = "SELECT EXISTS(SELECT 1 FROM decks WHERE id=$1 AND user_id=$2)"
	case "vault":
		query = "SELECT EXISTS(SELECT 1 FROM vaults WHERE id=$1 AND user_id=$2)"
	case "card":
		query = "SELECT EXISTS(SELECT 1 FROM cards c JOIN decks d ON d.id=c.deck_id WHERE c.id=$1 AND d.user_id=$2)"
	case "note":
		query = "SELECT EXISTS(SELECT 1 FROM notes n JOIN vaults v ON v.id=n.vault_id WHERE n.id=$1 AND v.user_id=$2)"
	case "source":
		query = "SELECT EXISTS(SELECT 1 FROM deck_sources s JOIN decks d ON d.id=s.deck_id WHERE s.id=$1 AND d.user_id=$2)"
	case "job":
		query = "SELECT EXISTS(SELECT 1 FROM generation_jobs j JOIN decks d ON d.id=j.deck_id WHERE j.id=$1 AND d.user_id=$2)"
	default:
		return fmt.Errorf("unknown ownership resource %q", kind)
	}
	var exists bool
	if err := db.QueryRow(ctx, query, id, ID(ctx)).Scan(&exists); err != nil {
		return fmt.Errorf("check %s ownership: %w", kind, err)
	}
	if !exists {
		return httpx.NotFound(kind+"_not_found", kind+" not found")
	}
	return nil
}
