// Package logger builds the structured slog logger used across the server.
package logger

import (
	"io"
	"log/slog"
)

// New returns a structured logger writing to w.
//
// @param w destination of log records (os.Stdout in production).
// @param level minimum level to emit.
// @param format "text" for human-readable output; anything else yields JSON.
// @returns a logger tagged with service=vaultdeck.
func New(w io.Writer, level slog.Level, format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level, AddSource: level <= slog.LevelDebug}
	var h slog.Handler
	if format == "text" {
		h = slog.NewTextHandler(w, opts)
	} else {
		h = slog.NewJSONHandler(w, opts)
	}
	return slog.New(h).With("service", "vaultdeck")
}
