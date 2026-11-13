// Package web embeds the built React app (web/dist) into the server binary.
package web

import (
	"embed"
	"fmt"
	"io/fs"
)

// dist holds the Vite build output. The directory always contains .gitkeep so the
// embed compiles even before the web app has been built.
//
//go:embed all:dist
var dist embed.FS

// DistFS returns the build output rooted at the folder that holds index.html.
//
// @returns the file system, or an error if the embedded tree is malformed.
func DistFS() (fs.FS, error) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, fmt.Errorf("failed to open embedded web build: %w", err)
	}
	return sub, nil
}
