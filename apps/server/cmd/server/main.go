// Command server runs the VaultDeck HTTP API server.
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

	"github.com/giakiet05/vaultdeck/internal/auth"
	"github.com/giakiet05/vaultdeck/internal/card"
	"github.com/giakiet05/vaultdeck/internal/config"
	"github.com/giakiet05/vaultdeck/internal/deck"
	"github.com/giakiet05/vaultdeck/internal/devtools"
	"github.com/giakiet05/vaultdeck/internal/export"
	"github.com/giakiet05/vaultdeck/internal/generation"
	"github.com/giakiet05/vaultdeck/internal/llm"
	"github.com/giakiet05/vaultdeck/internal/platform/database"
	"github.com/giakiet05/vaultdeck/internal/platform/logger"
	"github.com/giakiet05/vaultdeck/internal/review"
	"github.com/giakiet05/vaultdeck/internal/settings"
	"github.com/giakiet05/vaultdeck/internal/source"
	"github.com/giakiet05/vaultdeck/internal/token"
	"github.com/giakiet05/vaultdeck/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.LookupEnv, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "vaultdeck: %v\n", err)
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

	settingsStore := settings.NewPGStore(pool)
	llmClient := newLLMClient(cfg, log)
	genService := generation.NewService(pool, settingsStore, llmClient, log, generation.Config{Workers: cfg.GenerationWorkers})
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	defer func() {
		stopWorkers()
		genService.Wait()
	}()
	if err := genService.Start(workerCtx); err != nil {
		return err
	}
	var identityProvider auth.Provider
	if cfg.GoogleClientID != "" {
		identityProvider = auth.NewGoogle(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.AppURL)
	}
	authHandler := auth.NewHandler(pool, identityProvider, auth.Config{
		Origin:          cfg.AppURL,
		WebOrigin:       cfg.WebOrigin,
		AllowedEmails:   cfg.AllowedEmails,
		AllowDevRoutes:  cfg.IsDev(),
		DevAuthDisabled: cfg.AuthDisabled(),
	})
	if cfg.AuthDisabled() {
		log.Warn("authentication disabled in dev mode", "app_mode", cfg.AppMode)
	} else if identityProvider == nil {
		log.Warn("Google sign-in is not configured; private APIs remain locked")
	}
	tokenStore := token.NewPGStore(pool)
	deckStore := deck.NewPGStore(pool)
	sourceHandler := source.NewHandler(source.NewPGStore(pool), settingsStore, deckStore)
	modules := []module{
		authHandler,
		settings.NewHandler(settingsStore),
		token.NewHandler(tokenStore),
		deck.NewHandler(deckStore),
		card.NewHandler(card.NewPGStore(pool)),
		generation.NewHandler(genService),
		review.NewHandler(review.NewService(pool, settingsStore, llmClient, time.Now)),
		export.NewHandler(pool),
		moduleFunc(func(mux *http.ServeMux) {
			sourceHandler.Register(mux, token.RequireToken(tokenStore))
			sourceHandler.RegisterVaults(mux)
		}),
	}
	if cfg.IsDev() {
		modules = append(modules, devtools.NewHandler(devtools.NewService(pool, settingsStore, log, time.Now)))
		log.Warn("dev tools enabled", "app_mode", cfg.AppMode)
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler:           newRouter(log, pool, cfg.AppVersion, authHandler.CORS, authHandler.Gate, modules...),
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
// @param log logger for the startup decision.
// @returns a ready client (Unconfigured when OpenAI has no key, so the rest of the app works).
func newLLMClient(cfg config.Config, log *slog.Logger) llm.Provider {
	if cfg.LLMProvider == "fake" {
		log.Warn("using the fake LLM provider: generated cards are placeholders")
		return llm.Fake{}
	}
	if cfg.OpenAIAPIKey == "" {
		log.Warn("OPENAI_API_KEY is not set: card generation and challenge grading are disabled")
		return llm.Unconfigured{}
	}
	model := func() string { return cfg.OpenAIModel }
	log.Info("llm provider ready", "provider", "openai", "base_url", cfg.OpenAIBaseURL, "default_model", cfg.OpenAIModel)
	return llm.NewOpenAI(cfg.OpenAIBaseURL, cfg.OpenAIAPIKey, model, nil)
}
