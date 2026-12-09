// Package httpapi implements the ferry REST+WebSocket API exactly per
// docs/API.md: the chi router, every middleware in the chain, and every
// handler. It is the only package that knows about HTTP.
package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jsxcultivator/ferry/internal/access"
	"github.com/jsxcultivator/ferry/internal/auth"
	"github.com/jsxcultivator/ferry/internal/config"
	"github.com/jsxcultivator/ferry/internal/fsx"
	"github.com/jsxcultivator/ferry/internal/store"
	"github.com/jsxcultivator/ferry/internal/sysinfo"
	"github.com/jsxcultivator/ferry/internal/terminal"
	"github.com/jsxcultivator/ferry/internal/upload"
	"github.com/jsxcultivator/ferry/internal/version"
)

// App holds every dependency handlers need. One instance per process.
type App struct {
	Cfg        *config.Config
	DB         *store.DB
	Sessions   *auth.SessionManager
	Limiter    *auth.LoginLimiter
	Challenges *auth.ChallengeStore
	Terminals  terminal.Manager
	Uploads    *upload.Manager
	Access     *access.Manager // nil in tests that don't need it
	Started    time.Time
	Log        *slog.Logger
}

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxSession
	ctxReqID
)

// UserFS opens a fresh sandboxed FS for u. Callers must Close it.
func (a *App) UserFS(u *store.User) (*fsx.FS, error) {
	root := u.Root
	if root == "" {
		root = a.Cfg.Root
	}
	return fsx.New(root)
}

// RootLabel is the display name for a user's root per API.md.
func (a *App) RootLabel(u *store.User) string {
	if u.Root != "" {
		return u.Root
	}
	if u.IsAdmin {
		return a.Cfg.Root
	}
	return "home"
}

func userFromCtx(ctx context.Context) *store.User {
	u, _ := ctx.Value(ctxUser).(*store.User)
	return u
}

func sessionFromCtx(ctx context.Context) *store.Session {
	s, _ := ctx.Value(ctxSession).(*store.Session)
	return s
}

// NewRouter builds the full chi router.
func NewRouter(a *App) http.Handler {
	r := chi.NewRouter()

	r.Use(a.mwRequestID)
	r.Use(a.mwAccessLog)
	r.Use(a.mwRecoverer)
	r.Use(a.mwSecurityHeaders)
	r.Use(a.mwOriginCheck)
	r.Use(a.mwBodyLimit)

	r.Get("/healthz", a.handleHealthz)

	r.Route("/api", func(r chi.Router) {
		r.Post("/auth/login", a.handleLogin)
		r.Post("/auth/totp", a.handleTOTPLogin)

		r.Group(func(r chi.Router) {
			r.Use(a.mwAuth)
			r.Use(a.mwCSRF)
			r.Use(a.mwNeedsFolder)

			r.Post("/auth/logout", a.handleLogout)
			r.Get("/auth/me", a.handleMe)
			r.Get("/auth/sessions", a.handleListSessions)
			r.Delete("/auth/sessions/{id}", a.handleRevokeSession)
			r.Post("/auth/password", a.handleChangePassword)
			r.Post("/auth/totp/setup", a.handleTOTPSetup)
			r.Post("/auth/totp/enable", a.handleTOTPEnable)
			r.Post("/auth/totp/disable", a.handleTOTPDisable)

			r.Get("/fs/list", a.handleFSList)
			r.Get("/fs/stat", a.handleFSStat)
			r.Get("/fs/search", a.handleFSSearch)
			r.Get("/fs/download", a.handleFSDownload)
			r.Get("/fs/raw", a.handleFSRaw)
			r.Get("/fs/disk", a.handleFSDisk)

			r.Group(func(r chi.Router) {
				r.Use(a.mwReadOnly)
				r.Post("/fs/mkdir", a.handleFSMkdir)
				r.Post("/fs/touch", a.handleFSTouch)
				r.Post("/fs/rename", a.handleFSRename)
				r.Post("/fs/copy", a.handleFSCopy)
				r.Post("/fs/move", a.handleFSMove)
				r.Post("/fs/delete", a.handleFSDelete)
				r.Post("/fs/chmod", a.handleFSChmod)
				r.Post("/fs/chown", a.handleFSChown)
				r.Post("/fs/extract", a.handleFSExtract)
				r.Post("/fs/compress", a.handleFSCompress)

				r.Get("/editor/open", a.handleEditorOpen)
				r.Put("/editor/save", a.handleEditorSave)

				r.Post("/uploads", a.handleUploadCreate)
				r.Put("/uploads/{id}", a.handleUploadChunk)
				r.Get("/uploads/{id}", a.handleUploadGet)
				r.Post("/uploads/{id}/complete", a.handleUploadComplete)
				r.Delete("/uploads/{id}", a.handleUploadCancel)
			})
			// GET editor/open and GET upload status are read-only safe;
			// read-only users may still open files to view them.
			r.Get("/editor/open", a.handleEditorOpen)
			r.Get("/uploads/{id}", a.handleUploadGet)

			r.Get("/terminals/shells", a.handleTerminalShells)
			r.Get("/terminals", a.handleTerminalList)
			r.Post("/terminals", a.handleTerminalCreate)
			r.Delete("/terminals/{id}", a.handleTerminalKill)
			r.Get("/terminals/{id}/ws", a.handleTerminalWS)

			r.Get("/prefs", a.handleGetPrefs)
			r.Put("/prefs", a.handleSetPrefs)
			r.Get("/bookmarks", a.handleListBookmarks)
			r.Post("/bookmarks", a.handleCreateBookmark)
			r.Delete("/bookmarks/{id}", a.handleDeleteBookmark)
			r.Patch("/bookmarks/{id}", a.handlePatchBookmark)
			r.Get("/recent", a.handleListRecent)
			r.Post("/recent", a.handleAddRecent)
			r.Delete("/recent", a.handleClearRecent)

			r.Get("/system", a.handleSystem)
			r.Get("/access", a.handleGetAccess)
			r.Put("/access/domain", a.handleSetDomain)
			r.Delete("/access/domain", a.handleClearDomain)
		})
	})

	r.NotFound(a.handleSPA)
	return r
}

func (a *App) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": version.Version})
}

func clientIP(r *http.Request, cfg *config.Config) string {
	if len(cfg.TrustedProxies) > 0 {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			candidate := net.ParseIP(strings.TrimSpace(parts[0]))
			if ra, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				if ip := net.ParseIP(ra); ip != nil && cfg.IsTrustedProxy(ip) && candidate != nil {
					return candidate.String()
				}
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isHTTPS(r *http.Request, cfg *config.Config) bool {
	if r.TLS != nil {
		return true
	}
	if len(cfg.TrustedProxies) > 0 && r.Header.Get("X-Forwarded-Proto") == "https" {
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			if ip := net.ParseIP(host); ip != nil && cfg.IsTrustedProxy(ip) {
				return true
			}
		}
	}
	return false
}

var _ = sysinfo.Collect
