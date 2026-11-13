// Package dbtest gives integration tests an isolated PostgreSQL schema.
package dbtest

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/database"
	"github.com/giakiet05/obsidian-flashcard-server/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EnvVar names the variable holding the test database URL.
const EnvVar = "TEST_DATABASE_URL"

// NewPool returns a pool whose search_path points at a fresh, empty schema that is
// dropped when the test ends. The test is skipped when TEST_DATABASE_URL is unset,
// so `go test ./...` still works without a database (unit tests only).
//
// @param t the calling test.
// @returns a pool scoped to the new schema.
func NewPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(EnvVar)
	if url == "" {
		t.Skipf("%s not set; skipping integration test (run via `make test`)", EnvVar)
	}
	ctx := context.Background()
	schema := "test_" + strings.ToLower(rand.Text())

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("failed to connect to test database: %v", err)
	}
	defer func() {
		if err := admin.Close(ctx); err != nil {
			t.Logf("failed to close admin connection: %v", err)
		}
	}()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatalf("failed to create schema %s: %v", schema, err)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("invalid %s: %v", EnvVar, err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to open pool: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		conn, err := pgx.Connect(context.Background(), url)
		if err != nil {
			t.Errorf("cleanup: failed to connect: %v", err)
			return
		}
		defer func() {
			if err := conn.Close(context.Background()); err != nil {
				t.Logf("cleanup: failed to close connection: %v", err)
			}
		}()
		if _, err := conn.Exec(context.Background(), fmt.Sprintf("DROP SCHEMA %s CASCADE", pgx.Identifier{schema}.Sanitize())); err != nil {
			t.Errorf("cleanup: failed to drop schema %s: %v", schema, err)
		}
	})
	return pool
}

// NewMigratedPool is NewPool with every embedded migration applied.
//
// @param t the calling test.
// @returns a pool on a fresh schema containing the full ofs schema.
func NewMigratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := NewPool(t)
	ms, err := database.LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatalf("failed to load migrations: %v", err)
	}
	if _, err := database.Migrate(context.Background(), pool, ms, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("failed to migrate test schema: %v", err)
	}
	return pool
}
