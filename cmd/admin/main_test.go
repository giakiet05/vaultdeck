package main

import (
	"context"
	"log/slog"
	"net/url"
	"testing"

	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/database"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
	"github.com/giakiet05/obsidian-flashcard-server/migrations"
)

// TestLegacyMigration verifies upgrade preservation and explicit, idempotent ownership transfer.
func TestLegacyMigration(t *testing.T) {
	pool := dbtest.NewPool(t)
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	ms, err := database.LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Migrate(ctx, pool, ms[:4], log); err != nil {
		t.Fatal(err)
	}
	var deckID, cardID string
	if err := pool.QueryRow(ctx, `INSERT INTO decks(name)VALUES('Legacy deck')RETURNING id`).Scan(&deckID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO cards(deck_id,type,front,back,status,reps,stability)VALUES($1,'basic','question','answer','active',9,4.5)RETURNING id`, deckID).Scan(&cardID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO review_logs(card_id,rating,state_before,state_after)VALUES($1,3,'{}','{}')`, cardID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tokens(name,token_hash)VALUES('old token','\x01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE settings SET data='{"generation":{"language":"vi"}}'`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Migrate(ctx, pool, ms, log); err != nil {
		t.Fatal(err)
	}
	var owner string
	var revoked bool
	if err := pool.QueryRow(ctx, `SELECT user_id FROM decks WHERE id=$1`, deckID).Scan(&owner); err != nil || owner != account.LegacyID {
		t.Fatalf("legacy ownership: %s %v", owner, err)
	}
	if err := pool.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM tokens`).Scan(&revoked); err != nil || !revoked {
		t.Fatal("old credentials remain active")
	}
	user := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	targetURL, err := url.Parse(pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	params := targetURL.Query()
	params.Set("search_path", pool.Config().ConnConfig.RuntimeParams["search_path"])
	targetURL.RawQuery = params.Encode()
	if err := claim(ctx, targetURL.String(), user); err == nil {
		t.Fatal("claimed content for nonexistent account")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,google_sub,email)VALUES($1,'verified-google-sub','owner@example.com')`, user); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := claim(ctx, targetURL.String(), user); err != nil {
			t.Fatal(err)
		}
	}
	var reps, reviews int
	var stability float64
	if err := pool.QueryRow(ctx, `SELECT d.user_id,c.reps,c.stability,(SELECT count(*)FROM review_logs WHERE card_id=c.id)FROM cards c JOIN decks d ON d.id=c.deck_id WHERE c.id=$1`, cardID).Scan(&owner, &reps, &stability, &reviews); err != nil {
		t.Fatal(err)
	}
	if owner != user || reps != 9 || stability != 4.5 || reviews != 1 {
		t.Fatalf("content changed during migration: %s %d %v %d", owner, reps, stability, reviews)
	}
	var language string
	if err := pool.QueryRow(ctx, `SELECT data->'generation'->>'language' FROM user_settings WHERE user_id=$1`, user).Scan(&language); err != nil || language != "vi" {
		t.Fatalf("lost preferences: %s %v", language, err)
	}
}

// TestClaimRollsBackConflicts ensures a duplicate deck cannot leave vaults partially transferred.
func TestClaimRollsBackConflicts(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx := context.Background()
	user := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,google_sub,email)VALUES($1,'google-owner','owner@example.com')`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO decks(name,user_id)VALUES('Conflict',$1),('Conflict',$2)`, account.LegacyID, user); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO vaults(id,name)VALUES('11111111-1111-1111-1111-111111111111','Legacy vault')`); err != nil {
		t.Fatal(err)
	}
	targetURL, err := url.Parse(pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	params := targetURL.Query()
	params.Set("search_path", pool.Config().ConnConfig.RuntimeParams["search_path"])
	targetURL.RawQuery = params.Encode()
	if err := claim(ctx, targetURL.String(), user); err == nil {
		t.Fatal("conflicting transfer succeeded")
	}
	var owner string
	if err := pool.QueryRow(ctx, `SELECT user_id FROM vaults WHERE id='11111111-1111-1111-1111-111111111111'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != account.LegacyID {
		t.Fatal("failed transfer changed vault ownership")
	}
}
