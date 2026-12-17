package server

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
)

// distFS is the committed Vite build output, so building colony never needs
// Node.
//
//go:embed all:dist
var distFS embed.FS

// staticHandler serves the embedded UI: index.html for "/" and the built
// assets by path.
func staticHandler() (http.Handler, error) {
	dist, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, fmt.Errorf("open embedded ui: %w", err)
	}
	return http.FileServerFS(dist), nil
}
