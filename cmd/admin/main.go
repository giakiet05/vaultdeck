// Command admin performs explicit, local ownership migration of legacy content.
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/giakiet05/obsidian-flashcard-server/internal/account"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/database"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/httpx"
	"github.com/jackc/pgx/v5"
	"os"
	"time"
)

// main transfers reserved legacy content only to an explicitly selected Google-linked account.
func main() {
	user := flag.String("claim-legacy-for", "", "Google-linked account UUID receiving pre-authentication content")
	flag.Parse()
	if !httpx.IsUUID(*user) || *user == account.LegacyID {
		fmt.Fprintln(os.Stderr, "usage: admin -claim-legacy-for=<account UUID>")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := claim(ctx, os.Getenv("DATABASE_URL"), *user); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Legacy content transferred; create new plugin tokens in account settings.")
}

// claim moves existing data in one transaction; IDs and schedules remain unchanged.
// The caller must supply a database URL and a verified account UUID, never an email guess.
func claim(ctx context.Context, url, user string) error {
	pool, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE decks,vaults,user_settings IN EXCLUSIVE MODE`); err != nil {
			return fmt.Errorf("lock ownership migration: %w", err)
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND google_sub IS NOT NULL)`, user).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("target must be an existing Google-linked account")
		}
		if _, err := tx.Exec(ctx, `UPDATE vaults SET user_id=$1 WHERE user_id=$2`, user, account.LegacyID); err != nil {
			return fmt.Errorf("transfer vaults: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE decks SET user_id=$1 WHERE user_id=$2`, user, account.LegacyID); err != nil {
			return fmt.Errorf("transfer decks (resolve duplicate names before retrying): %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_settings(user_id,data) SELECT $1,data FROM user_settings WHERE user_id=$2 ON CONFLICT(user_id) DO NOTHING`, user, account.LegacyID); err != nil {
			return fmt.Errorf("transfer settings: %w", err)
		}
		return nil
	})
}
