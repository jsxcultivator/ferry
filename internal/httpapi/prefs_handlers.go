package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jsxcultivator/ferry/internal/apierr"
)

const maxPrefsBytes = 64 * 1024

func (a *App) handleGetPrefs(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	data, err := a.DB.GetPrefs(u.ID)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	var raw json.RawMessage = json.RawMessage(data)
	writeJSON(w, http.StatusOK, map[string]any{"prefs": raw})
}

func (a *App) handleSetPrefs(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	var req struct {
		Prefs json.RawMessage `json:"prefs"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if len(req.Prefs) > maxPrefsBytes {
		writeError(w, apierr.New(apierr.TooLarge, "prefs exceed the 64 KiB limit"))
		return
	}
	if !json.Valid(req.Prefs) {
		writeError(w, apierr.New(apierr.BadRequest, "prefs must be valid JSON"))
		return
	}
	if err := a.DB.SetPrefs(u.ID, string(req.Prefs)); err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleListBookmarks(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	bms, err := a.DB.ListBookmarks(u.ID)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	out := make([]map[string]any, 0, len(bms))
	for _, b := range bms {
		out = append(out, map[string]any{"id": b.ID, "path": b.Path, "label": b.Label, "created_at": b.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"bookmarks": out})
}

func (a *App) handleCreateBookmark(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	var req struct {
		Path  string `json:"path"`
		Label string `json:"label"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	b, err := a.DB.CreateBookmark(u.ID, req.Path, req.Label)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": b.ID, "path": b.Path, "label": b.Label, "created_at": b.CreatedAt})
}

func (a *App) handleDeleteBookmark(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := a.DB.DeleteBookmark(u.ID, id); err != nil {
		writeError(w, apierr.New(apierr.NotFound, "no such bookmark"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handlePatchBookmark(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var req struct {
		Label string `json:"label"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := a.DB.UpdateBookmarkLabel(u.ID, id, req.Label); err != nil {
		writeError(w, apierr.New(apierr.NotFound, "no such bookmark"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleListRecent(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	limit := queryInt(r, "limit", 30)
	recs, err := a.DB.ListRecent(u.ID, limit)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	out := make([]map[string]any, 0, len(recs))
	for _, rec := range recs {
		out = append(out, map[string]any{"path": rec.Path, "kind": rec.Kind, "opened_at": rec.OpenedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"recent": out})
}

func (a *App) handleAddRecent(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	var req struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := a.DB.UpsertRecent(u.ID, req.Path, req.Kind); err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleClearRecent(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	if err := a.DB.ClearRecent(u.ID); err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
