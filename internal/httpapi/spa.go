package httpapi

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/web"
)

const notBuiltPage = `<!doctype html><html><head><meta charset="utf-8"><title>Ferry</title></head>
<body style="font-family:sans-serif;max-width:40em;margin:4em auto;line-height:1.5">
<h1>Frontend not built</h1>
<p>This ferry binary was built without the compiled web UI (web/dist is empty).
Build the frontend (<code>cd web && npm install && npm run build</code>) and
rebuild ferry, or download a release binary that already embeds it.</p>
<p>The API itself is live; try <code>GET /healthz</code>.</p>
</body></html>`

// handleSPA serves the embedded frontend, falling back to index.html for
// any non-/api, non-asset path (client-side routing), and to a plain
// "frontend not built" page when web/dist only has .gitkeep.
func (a *App) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, errNotFoundAPI())
		return
	}
	sub, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		serveNotBuilt(w)
		return
	}

	reqPath := strings.TrimPrefix(r.URL.Path, "/")
	if reqPath == "" {
		reqPath = "index.html"
	}
	if data, modTime, ok := readEmbedded(sub, reqPath); ok {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeContent(w, r, path.Base(reqPath), modTime, bytes.NewReader(data))
		return
	}

	// SPA fallback: serve index.html for client-side routes.
	if data, modTime, ok := readEmbedded(sub, "index.html"); ok {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", modTime, bytes.NewReader(data))
		return
	}
	serveNotBuilt(w)
}

func readEmbedded(sub fs.FS, name string) (data []byte, modTime time.Time, ok bool) {
	f, err := sub.Open(name)
	if err != nil {
		return nil, time.Time{}, false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		return nil, time.Time{}, false
	}
	data, err = io.ReadAll(f)
	if err != nil {
		return nil, time.Time{}, false
	}
	return data, fi.ModTime(), true
}

func serveNotBuilt(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(notBuiltPage))
}

func errNotFoundAPI() error {
	return apierr.New(apierr.NotFound, "no such API route")
}
