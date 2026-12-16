// Package config loads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime setting of the VaultDeck API server.
type Config struct {
	// AppMode controls development features: "prod" (default) or "dev".
	AppMode string
	// AppVersion is the release tag this deployment runs (APP_VERSION, set from TAG); defaults to "dev".
	AppVersion string
	// AppURL is the canonical public origin of the API server (used for Google OAuth callbacks).
	AppURL string
	// WebOrigin is the browser origin of the standalone web UI (used for CORS, CSRF, and post-login redirects).
	// Defaults to AppURL when unset.
	WebOrigin string
	// GoogleClientID and GoogleClientSecret configure server-side Google sign-in.
	GoogleClientID     string
	GoogleClientSecret string
	// AllowedEmails restricts this private deployment to explicitly admitted accounts.
	AllowedEmails []string
	// Port is the TCP port the HTTP server listens on.
	Port int
	// DatabaseURL is the PostgreSQL connection string (pgx format).
	DatabaseURL string
	// LogLevel is the minimum level emitted by the logger.
	LogLevel slog.Level
	// LogFormat is either "json" (default, for production) or "text" (for local dev).
	LogFormat string
	// ShutdownTimeout bounds how long graceful shutdown may take.
	ShutdownTimeout time.Duration
	// LLMProvider is "openai" (default) or "fake" (offline, for development/demos).
	LLMProvider string
	// OpenAIAPIKey authenticates to the OpenAI API; empty disables generation.
	OpenAIAPIKey string
	// OpenAIBaseURL is the API root (any OpenAI-compatible server works).
	OpenAIBaseURL string
	// OpenAIModel is the default model; the settings page may override it.
	OpenAIModel string
	// GenerationWorkers is the number of decks generated concurrently.
	GenerationWorkers int
	// DevTools is retained for configuration compatibility; authenticated deployments block mock-data HTTP routes.
	DevTools bool
	// DevAuthDisabled bypasses browser login when AppMode is "dev". Rejected in "prod".
	DevAuthDisabled bool
}

// LookupFunc matches os.LookupEnv so tests can inject a fake environment.
type LookupFunc func(key string) (string, bool)

// IsDev reports whether the server is running in development mode (APP_MODE=dev).
//
// @returns true when AppMode is "dev".
func (c Config) IsDev() bool {
	return c.AppMode == "dev"
}

// AuthDisabled reports whether browser authentication is bypassed in dev mode.
//
// @returns true only when AppMode is "dev" and DevAuthDisabled is enabled.
func (c Config) AuthDisabled() bool {
	return c.IsDev() && c.DevAuthDisabled
}

// isValidOrigin validates that raw is an HTTPS origin (or HTTP on loopback for local dev).
func isValidOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

// Load reads the configuration through lookup and validates it.
//
// @param lookup environment accessor, normally os.LookupEnv.
// @returns the parsed Config, or an error listing every invalid or missing variable.
func Load(lookup LookupFunc) (Config, error) {
	cfg := Config{
		AppMode:           "prod",
		AppVersion:        "dev",
		Port:              8080,
		AppURL:            "http://localhost:8080",
		LogLevel:          slog.LevelInfo,
		LogFormat:         "json",
		ShutdownTimeout:   15 * time.Second,
		LLMProvider:       "openai",
		OpenAIBaseURL:     "https://api.openai.com/v1",
		OpenAIModel:       "gpt-5-mini",
		GenerationWorkers: 2,
	}
	var errs []error
	if v, ok := lookup("APP_MODE"); ok && v != "" {
		switch m := strings.ToLower(strings.TrimSpace(v)); m {
		case "prod", "dev":
			cfg.AppMode = m
		default:
			errs = append(errs, fmt.Errorf("APP_MODE must be prod or dev, got %q", v))
		}
	}
	if v, ok := lookup("APP_VERSION"); ok {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			cfg.AppVersion = trimmed
		}
	}
	if v, ok := lookup("APP_URL"); ok && v != "" {
		cfg.AppURL = strings.TrimRight(v, "/")
	}
	cfg.WebOrigin = cfg.AppURL
	if v, ok := lookup("WEB_ORIGIN"); ok && v != "" {
		cfg.WebOrigin = strings.TrimRight(v, "/")
	}
	cfg.GoogleClientID, _ = lookup("GOOGLE_CLIENT_ID")
	cfg.GoogleClientSecret, _ = lookup("GOOGLE_CLIENT_SECRET")
	if v, ok := lookup("AUTH_ALLOWED_EMAILS"); ok {
		for _, email := range strings.Split(v, ",") {
			if email = strings.TrimSpace(email); email != "" {
				cfg.AllowedEmails = append(cfg.AllowedEmails, email)
			}
		}
	}
	if !isValidOrigin(cfg.AppURL) {
		errs = append(errs, errors.New("APP_URL must be an HTTPS origin (HTTP is allowed for localhost development)"))
	}
	if !isValidOrigin(cfg.WebOrigin) {
		errs = append(errs, errors.New("WEB_ORIGIN must be an HTTPS origin (HTTP is allowed for localhost development)"))
	}
	if cfg.GoogleClientID != "" || cfg.GoogleClientSecret != "" {
		if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" || len(cfg.AllowedEmails) == 0 {
			errs = append(errs, errors.New("Google sign-in requires GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET and AUTH_ALLOWED_EMAILS"))
		}
	}

	if v, ok := lookup("PORT"); ok && v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			errs = append(errs, fmt.Errorf("PORT must be an integer in 1-65535, got %q", v))
		} else {
			cfg.Port = port
		}
	}

	if v, ok := lookup("DATABASE_URL"); ok && v != "" {
		cfg.DatabaseURL = v
	} else {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	if v, ok := lookup("LOG_LEVEL"); ok && v != "" {
		var lvl slog.Level
		if err := lvl.UnmarshalText([]byte(v)); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error, got %q", v))
		} else {
			cfg.LogLevel = lvl
		}
	}

	if v, ok := lookup("LOG_FORMAT"); ok && v != "" {
		switch f := strings.ToLower(v); f {
		case "json", "text":
			cfg.LogFormat = f
		default:
			errs = append(errs, fmt.Errorf("LOG_FORMAT must be json or text, got %q", v))
		}
	}

	if v, ok := lookup("SHUTDOWN_TIMEOUT"); ok && v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("SHUTDOWN_TIMEOUT must be a positive duration like 15s, got %q", v))
		} else {
			cfg.ShutdownTimeout = d
		}
	}

	if v, ok := lookup("LLM_PROVIDER"); ok && v != "" {
		switch p := strings.ToLower(v); p {
		case "openai", "fake":
			cfg.LLMProvider = p
		default:
			errs = append(errs, fmt.Errorf("LLM_PROVIDER must be openai or fake, got %q", v))
		}
	}
	if v, ok := lookup("OPENAI_API_KEY"); ok {
		cfg.OpenAIAPIKey = strings.TrimSpace(v)
	}
	if v, ok := lookup("OPENAI_BASE_URL"); ok && v != "" {
		if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			errs = append(errs, fmt.Errorf("OPENAI_BASE_URL must start with http:// or https://, got %q", v))
		} else {
			cfg.OpenAIBaseURL = strings.TrimRight(v, "/")
		}
	}
	if v, ok := lookup("OPENAI_MODEL"); ok && v != "" {
		cfg.OpenAIModel = v
	}
	if v, ok := lookup("GENERATION_WORKERS"); ok && v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 16 {
			errs = append(errs, fmt.Errorf("GENERATION_WORKERS must be an integer in 1-16, got %q", v))
		} else {
			cfg.GenerationWorkers = n
		}
	}

	if v, ok := lookup("VAULTDECK_DEV_TOOLS"); ok && v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("VAULTDECK_DEV_TOOLS must be true or false, got %q", v))
		} else {
			cfg.DevTools = b
		}
	}

	if v, ok := lookup("DEV_AUTH_DISABLED"); ok && v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("DEV_AUTH_DISABLED must be true or false, got %q", v))
		} else {
			cfg.DevAuthDisabled = b
		}
	}
	if cfg.DevAuthDisabled && !cfg.IsDev() {
		errs = append(errs, errors.New("DEV_AUTH_DISABLED is only allowed when APP_MODE=dev"))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}
