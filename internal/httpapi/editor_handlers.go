package httpapi

import (
	"net/http"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/editor"
)

func (a *App) handleEditorOpen(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	res, err := editor.Open(fs, r.URL.Query().Get("path"), a.Cfg.EditorMaxBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": res.Path, "content": res.Content, "encoding": res.Encoding,
		"line_ending": res.LineEnding, "etag": res.Etag, "size": res.Size,
		"mtime": res.Mtime, "writable": res.Writable,
	})
}

func (a *App) handleEditorSave(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Path     string  `json:"path"`
		Content  string  `json:"content"`
		Etag     *string `json:"etag"`
		Encoding string  `json:"encoding"`
		Create   bool    `json:"create"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	etag := ""
	if req.Etag != nil {
		etag = *req.Etag
	}
	res, err := editor.Save(fs, req.Path, req.Content, etag, req.Encoding, req.Create)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"etag": res.Etag, "mtime": res.Mtime, "size": res.Size})
}
