// Package migrations embeds the forward-only SQL schema migrations.
// Files are named NNNN_lower_snake.sql and applied in version order at startup.
package migrations

import "embed"

// FS holds every *.sql migration file in this directory.
//
//go:embed *.sql
var FS embed.FS
