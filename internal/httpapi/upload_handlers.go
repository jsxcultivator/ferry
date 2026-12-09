package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jsxcultivator/ferry/internal/apierr"
)

func (a *App) handleUploadCreate(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Dir      string  `json:"dir"`
		Name     string  `json:"name"`
		Size     int64   `json:"size"`
		Conflict string  `json:"conflict"`
		Mtime    *string `json:"mtime"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	conflict := req.Conflict
	if conflict == "" {
		conflict = "fail"
	}
	var mtime *time.Time
	if req.Mtime != nil {
		if t, perr := time.Parse(time.RFC3339, *req.Mtime); perr == nil {
			mtime = &t
		}
	}
	meta, err := a.Uploads.Create(fs, u.ID, req.Dir, req.Name, req.Size, conflict, mtime)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": meta.ID, "name": meta.Name, "chunk_size": a.Cfg.UploadChunkBytes, "offset": meta.Offset,
	})
}

func (a *App) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	offset := int64(queryInt(r, "offset", -1))
	if offset < 0 {
		writeError(w, apierr.New(apierr.BadRequest, "offset is required"))
		return
	}
	newOffset, err := a.Uploads.WriteChunk(u.ID, id, offset, r.Body, a.Cfg.UploadChunkBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"offset": newOffset})
}

func (a *App) handleUploadGet(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	meta, err := a.Uploads.Get(u.ID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": meta.ID, "offset": meta.Offset, "size": meta.Size})
}

func (a *App) handleUploadComplete(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	id := chi.URLParam(r, "id")
	entry, err := a.Uploads.Complete(fs, u.ID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entryJSON(*entry))
}

func (a *App) handleUploadCancel(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if err := a.Uploads.Cancel(u.ID, id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
