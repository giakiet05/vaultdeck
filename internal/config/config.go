// Package config loads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime setting of the ofs server.
type Config struct {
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
}

// LookupFunc matches os.LookupEnv so tests can inject a fake environment.
type LookupFunc func(key string) (string, bool)

// Load reads the configuration through lookup and validates it.
//
// @param lookup environment accessor, normally os.LookupEnv.
// @returns the parsed Config, or an error listing every invalid or missing variable.
func Load(lookup LookupFunc) (Config, error) {
	cfg := Config{
		Port:            8080,
		LogLevel:        slog.LevelInfo,
		LogFormat:       "json",
		ShutdownTimeout: 15 * time.Second,
	}
	var errs []error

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

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}
