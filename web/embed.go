// Package web embeds the compiled frontend (web/dist) into the ferry binary.
// If the frontend has not been built, web/dist contains only .gitkeep and the
// SPA handler in internal/httpapi falls back to a plain "frontend not built"
// page instead of failing to serve index.html.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
