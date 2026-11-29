package account

import (
	"context"
	"strings"
	"testing"
)

// TestIdentity validates context ownership and rejects injection before SQL construction.
func TestIdentity(t *testing.T) {
	if ID(context.Background()) != LegacyID {
		t.Fatal("unexpected unowned context")
	}
	id := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	ctx := WithID(context.Background(), id)
	if !strings.Contains(DeckPredicate(ctx, "c.deck_id"), id) {
		t.Fatal("missing account scope")
	}
	defer func() {
		if recover() == nil {
			t.Error("unvalidated identity accepted")
		}
	}()
	WithID(ctx, "x' OR true --")
}
