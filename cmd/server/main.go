// Command server runs the ofs (Obsidian Flashcard Server) HTTP API and web UI.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	// Embed the IANA zone database: the distroless runtime image has no tzdata.
	_ "time/tzdata"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/config"
	"github.com/giakiet05/obsidian-flashcard-server/internal/deck"
	"github.com/giakiet05/obsidian-flashcard-server/internal/devtools"
	"github.com/giakiet05/obsidian-flashcard-server/internal/export"
	"github.com/giakiet05/obsidian-flashcard-server/internal/generation"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/database"
	"github.com/giakiet05/obsidian-flashcard-server/internal/platform/logger"
	"github.com/giakiet05/obsidian-flashcard-server/internal/review"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
	"github.com/giakiet05/obsidian-flashcard-server/internal/source"
	"github.com/giakiet05/obsidian-flashcard-server/internal/token"
	"github.com/giakiet05/obsidian-flashcard-server/migrations"
	"github.com/giakiet05/obsidian-flashcard-server/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.LookupEnv, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "ofs: %v\n", err)
		os.Exit(1)
	}
}

// run loads config, migrates the database and serves HTTP until ctx is cancelled.
//
// @param ctx cancelled on SIGINT/SIGTERM to trigger graceful shutdown.
// @param lookup environment accessor.
// @param stdout log destination.
// @returns nil after a clean shutdown, or the error that stopped startup or serving.
func run(ctx context.Context, lookup config.LookupFunc, stdout io.Writer) error {
	cfg, err := config.Load(lookup)
	if err != nil {
		return err
	}
	log := logger.New(stdout, cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(log)

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	ms, err := database.LoadMigrations(migrations.FS)
	if err != nil {
		return err
	}
	applied, err := database.Migrate(ctx, pool, ms, log)
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "database ready", "migrations_applied", applied, "migrations_total", len(ms))

	webFS, err := web.DistFS()
	if err != nil {
		return err
	}

	settingsStore := settings.NewPGStore(pool)
	llmClient := newLLMClient(cfg, settingsStore, log)
	genService := generation.NewService(pool, settingsStore, llmClient, log, generation.Config{Workers: cfg.GenerationWorkers})
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	defer func() {
		stopWorkers()
		genService.Wait()
	}()
	if err := genService.Start(workerCtx); err != nil {
		return err
	}
	tokenStore := token.NewPGStore(pool)
	deckStore := deck.NewPGStore(pool)
	sourceHandler := source.NewHandler(source.NewPGStore(pool), settingsStore, deckStore)
	modules := []module{
		settings.NewHandler(settingsStore),
		token.NewHandler(tokenStore),
		deck.NewHandler(deckStore),
		card.NewHandler(card.NewPGStore(pool)),
		generation.NewHandler(genService),
		review.NewHandler(review.NewService(pool, settingsStore, llmClient, time.Now)),
		export.NewHandler(pool),
		moduleFunc(func(mux *http.ServeMux) { sourceHandler.Register(mux, token.RequireToken(tokenStore)) }),
	}
	if cfg.DevTools {
		log.Warn("dev tools enabled: /api/dev/mock can create and delete mock data")
		modules = append(modules, devtools.NewHandler(devtools.NewService(pool, settingsStore, log, time.Now)))
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler:           newRouter(log, pool, webFS, modules...),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// Generous because some admin calls (e.g. reconcile) carry many notes.
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
		ErrorLog:     slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() {
		log.InfoContext(ctx, "http server listening", "addr", srv.Addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("http server stopped unexpectedly: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down", "timeout", cfg.ShutdownTimeout.String())
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server error during shutdown: %w", err)
	}
	log.Info("shutdown complete")
	return nil
}

// newLLMClient picks the LLM provider (card generation and answer grading) from the configuration.
//
// @param cfg server configuration.
// @param st settings store; its llm_model overrides OPENAI_MODEL per call.
// @param log logger for the startup decision.
// @returns a ready client (Unconfigured when OpenAI has no key, so the rest of the app works).
func newLLMClient(cfg config.Config, st settings.Store, log *slog.Logger) llm.Provider {
	if cfg.LLMProvider == "fake" {
		log.Warn("using the fake LLM provider: generated cards are placeholders")
		return llm.Fake{}
	}
	if cfg.OpenAIAPIKey == "" {
		log.Warn("OPENAI_API_KEY is not set: card generation and challenge grading are disabled")
		return llm.Unconfigured{}
	}
	model := func() string {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		s, err := st.Get(ctx)
		if err != nil {
			log.Warn("failed to read llm_model setting, using default", "error", err)
			return cfg.OpenAIModel
		}
		if s.LLMModel != "" {
			return s.LLMModel
		}
		return cfg.OpenAIModel
	}
	log.Info("llm provider ready", "provider", "openai", "base_url", cfg.OpenAIBaseURL, "default_model", cfg.OpenAIModel)
	return llm.NewOpenAI(cfg.OpenAIBaseURL, cfg.OpenAIAPIKey, model, nil)
}
