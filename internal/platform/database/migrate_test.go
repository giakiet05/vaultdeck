package database_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/database"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/dbtest"
	"github.com/giakiet05/obsidian-flashcard-server/migrations"
)

func TestLoadMigrations_SortsAndSkipsNonSQL(t *testing.T) {
	ms, err := database.LoadMigrations(fstest.MapFS{
		"0002_second.sql": {Data: []byte("SELECT 2")},
		"0001_first.sql":  {Data: []byte("SELECT 1")},
		"README.md":       {Data: []byte("docs")},
		"embed.go":        {Data: []byte("package migrations")},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ms) != 2 || ms[0].Version != 1 || ms[0].Name != "first" || ms[1].Version != 2 {
		t.Fatalf("unexpected migrations: %+v", ms)
	}
}

func TestLoadMigrations_Rejects(t *testing.T) {
	tests := map[string]fstest.MapFS{
		"bad name":          {"init.sql": {Data: []byte("x")}},
		"uppercase":         {"0001_Init.sql": {Data: []byte("x")}},
		"duplicate version": {"0001_a.sql": {Data: []byte("x")}, "01_b.sql": {Data: []byte("y")}},
	}
	for name, fsys := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := database.LoadMigrations(fsys); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestLoadMigrations_RealFilesAreValid(t *testing.T) {
	ms, err := database.LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatalf("embedded migrations invalid: %v", err)
	}
	if len(ms) == 0 || ms[0].Version != 1 {
		t.Fatalf("expected migrations starting at 1, got %+v", ms)
	}
}

func TestMigrate_AppliesOnceAndIsIdempotent(t *testing.T) {
	pool := dbtest.NewPool(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	ms, err := database.LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	n, err := database.Migrate(ctx, pool, ms, log)
	if err != nil || n != len(ms) {
		t.Fatalf("first run: applied=%d err=%v", n, err)
	}
	n, err = database.Migrate(ctx, pool, ms, log)
	if err != nil || n != 0 {
		t.Fatalf("second run should be a no-op: applied=%d err=%v", n, err)
	}

	// The settings singleton is seeded by 0001 and must exist exactly once.
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM settings`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("settings rows = %d, err = %v", count, err)
	}
}

func TestMigrate_FailedMigrationRollsBack(t *testing.T) {
	pool := dbtest.NewPool(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	ms := []database.Migration{
		{Version: 1, Name: "ok", SQL: `CREATE TABLE t1 (id int)`},
		{Version: 2, Name: "broken", SQL: `CREATE TABLE t2 (id int); SELECT * FROM no_such_table`},
	}
	n, err := database.Migrate(ctx, pool, ms, log)
	if err == nil || n != 1 || !strings.Contains(err.Error(), "0002_broken") {
		t.Fatalf("applied=%d err=%v", n, err)
	}
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('t2') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("t2 should have been rolled back: exists=%v err=%v", exists, err)
	}
}
