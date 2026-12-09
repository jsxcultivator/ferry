package httpapi

import (
	"net/http"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/sysinfo"
)

func (a *App) handleSystem(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	fs, ferr := a.fsFor(r)
	if ferr != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	defer fs.Close()
	info := sysinfo.Collect()
	total, free, used, _ := fs.DiskUsage()
	writeJSON(w, http.StatusOK, map[string]any{
		"hostname": info.Hostname, "os": info.OS, "kernel": info.Kernel, "arch": info.Arch,
		"version": info.Version, "go_version": info.GoVersion, "started_at": info.StartedAt,
		"process": map[string]any{
			"uid": info.Process.UID, "gid": info.Process.GID, "user": info.Process.User, "groups": info.Process.Groups,
		},
		"root_label": a.RootLabel(u),
		"disk":       map[string]any{"total": total, "free": free, "used": used},
	})
}
