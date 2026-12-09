package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/archive"
	"github.com/jsxcultivator/ferry/internal/fsx"
)

func entryJSON(e fsx.Entry) map[string]any {
	m := map[string]any{
		"name": e.Name, "path": e.Path, "type": e.Type, "size": e.Size,
		"mtime": e.Mtime, "mode": e.Mode, "mode_str": e.ModeStr,
		"uid": e.UID, "gid": e.GID, "owner": e.Owner, "group": e.Group,
		"hidden": e.Hidden, "link_target": e.LinkTarget, "link_type": e.LinkType,
		"readable": e.Readable, "writable": e.Writable,
	}
	if e.ChildCount != nil {
		m["child_count"] = *e.ChildCount
	}
	return m
}

func (a *App) fsFor(r *http.Request) (*fsx.FS, error) {
	u := userFromCtx(r.Context())
	return a.UserFS(u)
}

func queryBool(r *http.Request, key string) bool {
	v := r.URL.Query().Get(key)
	return v == "1" || strings.EqualFold(v, "true")
}

func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func (a *App) handleFSList(w http.ResponseWriter, r *http.Request) {
	fs, err := a.fsFor(r)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	path := r.URL.Query().Get("path")
	sortKey := r.URL.Query().Get("sort")
	order := r.URL.Query().Get("order")
	res, lerr := fs.List(path, queryBool(r, "hidden"), sortKey, order, queryInt(r, "offset", 0), queryInt(r, "limit", 500))
	if lerr != nil {
		writeError(w, lerr)
		return
	}
	entries := make([]map[string]any, 0, len(res.Entries))
	for _, e := range res.Entries {
		entries = append(entries, entryJSON(e))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": res.Path, "entries": entries, "total": res.Total,
		"offset": res.Offset, "limit": res.Limit, "parent": res.Parent, "truncated": res.Truncated,
	})
}

func (a *App) handleFSStat(w http.ResponseWriter, r *http.Request) {
	fs, err := a.fsFor(r)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	e, serr := fs.Stat(r.URL.Query().Get("path"))
	if serr != nil {
		writeError(w, serr)
		return
	}
	writeJSON(w, http.StatusOK, entryJSON(e))
}

func (a *App) handleFSSearch(w http.ResponseWriter, r *http.Request) {
	fs, err := a.fsFor(r)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	q := r.URL.Query().Get("q")
	limit := queryInt(r, "limit", 200)
	outcome, serr := fs.Search(r.Context(), r.URL.Query().Get("path"), q, queryBool(r, "hidden"), queryBool(r, "content"), limit, a.Cfg.SearchMaxFiles)
	if serr != nil {
		writeError(w, serr)
		return
	}
	results := make([]map[string]any, 0, len(outcome.Results))
	for _, res := range outcome.Results {
		m := entryJSON(res.Entry)
		if res.Match != nil {
			m["match"] = map[string]any{"line": res.Match.Line, "text": res.Match.Text}
		}
		results = append(results, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"results": results, "truncated": outcome.Truncated, "scanned": outcome.Scanned,
		"elapsed_ms": outcome.Elapsed.Milliseconds(),
	})
}

func (a *App) handleFSMkdir(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := fs.Mkdir(req.Path)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, entryJSON(e))
}

func (a *App) handleFSTouch(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := fs.Touch(req.Path)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, entryJSON(e))
}

func (a *App) handleFSRename(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := fs.Rename(req.Path, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entryJSON(e))
}

func opResultsJSON(results []fsx.OpResult) []map[string]any {
	out := make([]map[string]any, 0, len(results))
	for _, r := range results {
		m := map[string]any{"source": r.Source, "status": r.Status}
		if r.Dest != nil {
			m["dest"] = *r.Dest
		} else {
			m["dest"] = nil
		}
		if r.Err != nil {
			m["error"] = map[string]any{"code": string(r.Err.Code), "message": r.Err.Message}
		} else {
			m["error"] = nil
		}
		out = append(out, m)
	}
	return out
}

func (a *App) handleFSCopy(w http.ResponseWriter, r *http.Request) { a.handleCopyMove(w, r, false) }
func (a *App) handleFSMove(w http.ResponseWriter, r *http.Request) { a.handleCopyMove(w, r, true) }

func (a *App) handleCopyMove(w http.ResponseWriter, r *http.Request, move bool) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Sources  []string `json:"sources"`
		Dest     string   `json:"dest"`
		Conflict string   `json:"conflict"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	var results []fsx.OpResult
	var err *apierr.Error
	if move {
		results, err = fs.Move(req.Sources, req.Dest, req.Conflict)
	} else {
		results, err = fs.Copy(req.Sources, req.Dest, req.Conflict)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": opResultsJSON(results)})
}

func (a *App) handleFSDelete(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	results := fs.Delete(req.Paths)
	writeJSON(w, http.StatusOK, map[string]any{"results": opResultsJSON(results)})
}

func (a *App) handleFSChmod(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Path      string `json:"path"`
		Mode      string `json:"mode"`
		Recursive bool   `json:"recursive"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := fs.Chmod(req.Path, req.Mode, req.Recursive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entryJSON(e))
}

func (a *App) handleFSChown(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Path      string `json:"path"`
		Owner     string `json:"owner"`
		Group     string `json:"group"`
		Recursive bool   `json:"recursive"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := fs.Chown(req.Path, req.Owner, req.Group, req.Recursive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entryJSON(e))
}

func (a *App) handleFSDownload(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	paths := r.URL.Query()["path"]
	if len(paths) == 0 {
		writeError(w, apierr.New(apierr.BadRequest, "path is required"))
		return
	}
	if len(paths) == 1 {
		rel, _, cerr := fsx.CleanVirtual(paths[0])
		if cerr != nil {
			writeError(w, cerr)
			return
		}
		fi, serr := fs.Root().Lstat(rel)
		if serr != nil {
			writeError(w, fs.WrapErr(serr))
			return
		}
		if !fi.IsDir() {
			if st, err := fs.Root().Stat(rel); err == nil && fsx.IsSpecial(st) {
				writeError(w, apierr.New(apierr.Unsupported, "this is a device, pipe or socket, not a regular file, so it can't be downloaded"))
				return
			}
			f, oerr := fs.Root().Open(rel)
			if oerr != nil {
				writeError(w, fs.WrapErr(oerr))
				return
			}
			defer f.Close()
			name := fsx.VirtualBase(paths[0])
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, url.PathEscape(name)))
			http.ServeContent(w, r, name, fi.ModTime(), f)
			return
		}
	}
	name := "ferry-download.zip"
	if len(paths) == 1 {
		name = fsx.VirtualBase(paths[0]) + ".zip"
	} else {
		name = fmt.Sprintf("ferry-%d-items.zip", len(paths))
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, url.PathEscape(name)))
	w.Header().Set("Content-Type", "application/zip")
	if err := archive.WriteZip(fs, paths, w); err != nil {
		// Headers are already sent; nothing more we can do but log.
		a.logger().Error("download zip failed", "err", err)
	}
}

func previewContentType(name string) string {
	ext := strings.ToLower(pathExt(name))
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".pdf":
		return "application/pdf"
	default:
		return "text/plain; charset=utf-8"
	}
}

func pathExt(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return ""
	}
	return name[i:]
}

func (a *App) handleFSRaw(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	p := r.URL.Query().Get("path")
	rel, _, cerr := fsx.CleanVirtual(p)
	if cerr != nil {
		writeError(w, cerr)
		return
	}
	fi, serr := fs.Root().Lstat(rel)
	if serr != nil {
		writeError(w, fs.WrapErr(serr))
		return
	}
	if fi.IsDir() {
		writeError(w, apierr.New(apierr.IsADirectory, "is a directory"))
		return
	}
	if st, err := fs.Root().Stat(rel); err == nil && fsx.IsSpecial(st) {
		writeError(w, apierr.New(apierr.Unsupported, "this is a device, pipe or socket, not a regular file"))
		return
	}
	if fi.Size() > a.Cfg.PreviewMaxBytes {
		writeError(w, apierr.New(apierr.TooLarge, "file exceeds the preview size limit"))
		return
	}
	f, oerr := fs.Root().Open(rel)
	if oerr != nil {
		writeError(w, fs.WrapErr(oerr))
		return
	}
	defer f.Close()
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", previewContentType(p))
	http.ServeContent(w, r, fsx.VirtualBase(p), fi.ModTime(), f)
}

func (a *App) handleFSExtract(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Path     string  `json:"path"`
		Dest     *string `json:"dest"`
		Conflict string  `json:"conflict"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	dest := ""
	if req.Dest != nil {
		dest = *req.Dest
	}
	conflict := req.Conflict
	if conflict == "" {
		conflict = "fail"
	}
	res, err := archive.Extract(fs, req.Path, dest, conflict, archive.Guards{
		MaxBytes: a.Cfg.ExtractMaxBytes, MaxFiles: a.Cfg.ExtractMaxFiles,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dest": res.Dest, "files": res.Files, "bytes": res.Bytes})
}

func (a *App) handleFSCompress(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	var req struct {
		Paths  []string `json:"paths"`
		Dest   string   `json:"dest"`
		Format string   `json:"format"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := archive.Compress(fs, req.Paths, req.Dest, req.Format); err != nil {
		writeError(w, err)
		return
	}
	e, err := fs.BuildEntry(req.Dest)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, entryJSON(e))
}

func (a *App) handleFSDisk(w http.ResponseWriter, r *http.Request) {
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	total, free, used, err := fs.DiskUsage()
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total": total, "free": free, "used": used, "fs_path_label": r.URL.Query().Get("path"),
	})
}

var _ = context.Background
