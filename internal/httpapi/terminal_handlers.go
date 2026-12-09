package httpapi

import (
	"context"
	"net/http"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/fsx"
	"github.com/jsxcultivator/ferry/internal/store"
	"github.com/jsxcultivator/ferry/internal/terminal"
)

func (a *App) terminalGate(w http.ResponseWriter, r *http.Request) (allowed bool) {
	u := userFromCtx(r.Context())
	// A shell can write anywhere the OS user can, so a read-only account
	// never gets one, regardless of can_terminal.
	if !a.Cfg.Terminal || !u.CanTerminal || u.ReadOnly {
		writeError(w, apierr.New(apierr.Disabled, "the terminal feature is disabled"))
		return false
	}
	return true
}

func (a *App) handleTerminalShells(w http.ResponseWriter, r *http.Request) {
	if !a.terminalGate(w, r) {
		return
	}
	shells, def := a.Terminals.Shells()
	writeJSON(w, http.StatusOK, map[string]any{"shells": shells, "default": def})
}

func (a *App) handleTerminalList(w http.ResponseWriter, r *http.Request) {
	if !a.terminalGate(w, r) {
		return
	}
	u := userFromCtx(r.Context())
	sessions := a.Terminals.List(u.ID)
	out := make([]map[string]any, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, map[string]any{
			"id": s.ID, "shell": s.Shell, "title": s.Title, "cwd_label": s.CWDLabel,
			"created_at": s.CreatedAt, "attached": s.Attached, "exited": s.Exited,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (a *App) handleTerminalCreate(w http.ResponseWriter, r *http.Request) {
	if !a.terminalGate(w, r) {
		return
	}
	u := userFromCtx(r.Context())
	var req struct {
		Shell string `json:"shell"`
		CWD   string `json:"cwd"`
		Cols  int    `json:"cols"`
		Rows  int    `json:"rows"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Cols <= 0 {
		req.Cols = 80
	}
	if req.Rows <= 0 {
		req.Rows = 24
	}
	cwd := a.resolveTerminalCWD(u, req.CWD)
	s, err := a.Terminals.Create(u.ID, req.Shell, cwd, req.Cols, req.Rows)
	if err != nil {
		writeError(w, apierr.New(apierr.BadRequest, err.Error()))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": s.ID, "shell": s.Shell, "title": s.Title, "cwd_label": s.CWDLabel, "created_at": s.CreatedAt,
	})
}

// resolveTerminalCWD maps a virtual cwd to a real starting directory inside
// the user's root, falling back to the root itself. This is only ever a
// *starting point*: the shell is not confined afterwards (see
// ARCHITECTURE.md's trust boundary #3).
func (a *App) resolveTerminalCWD(u *store.User, virt string) string {
	fs, err := a.UserFS(u)
	if err != nil {
		return a.Cfg.Root
	}
	defer fs.Close()
	root := fs.RootDir()
	if virt == "" {
		return root
	}
	rel, _, cerr := fsx.CleanVirtual(virt)
	if cerr != nil {
		return root
	}
	fi, serr := fs.Root().Lstat(rel)
	if serr != nil || !fi.IsDir() {
		return root
	}
	if rel == "." {
		return root
	}
	return root + "/" + rel
}

func (a *App) handleTerminalKill(w http.ResponseWriter, r *http.Request) {
	if !a.terminalGate(w, r) {
		return
	}
	u := userFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if err := a.Terminals.Kill(u.ID, id); err != nil {
		writeError(w, apierr.New(apierr.NotFound, "no such session"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	if !a.terminalGate(w, r) {
		return
	}
	u := userFromCtx(r.Context())
	id := chi.URLParam(r, "id")

	origin := r.Header.Get("Origin")
	if origin == "" || !originAllowed(origin, a.allowedOrigins(r)) {
		writeError(w, apierr.New(apierr.CSRF, "request origin is not allowed"))
		return
	}

	// The Origin was verified above against the same allow-list the CSRF
	// middleware uses (request Host + FERRY_ORIGINS). The library's own
	// check only knows r.Host, which wrongly rejects configured origins
	// behind a reverse proxy, so it is skipped here: our check is stricter
	// (it also rejects a missing Origin, which the library would allow).
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	c.SetReadLimit(1 << 20) // 1 MiB per message; stdin/control frames are tiny
	conn := &wsConn{c: c, ctx: r.Context()}
	defer c.CloseNow()

	if err := a.Terminals.Attach(u.ID, id, conn); err != nil {
		_ = c.Close(websocket.StatusPolicyViolation, "no such session")
	}
}

// wsConn adapts github.com/coder/websocket to terminal.Conn.
type wsConn struct {
	c   *websocket.Conn
	ctx context.Context
}

func (w *wsConn) ReadMessage() (bool, []byte, error) {
	typ, data, err := w.c.Read(w.ctx)
	if err != nil {
		return false, nil, err
	}
	return typ == websocket.MessageBinary, data, nil
}

func (w *wsConn) WriteBinary(data []byte) error {
	return w.c.Write(w.ctx, websocket.MessageBinary, data)
}

func (w *wsConn) WriteText(data []byte) error {
	return w.c.Write(w.ctx, websocket.MessageText, data)
}

func (w *wsConn) CloseWithReason(code int, reason string) error {
	return w.c.Close(websocket.StatusCode(code), reason)
}

var _ terminal.Conn = (*wsConn)(nil)
var _ = fsx.VirtualDir
