package httpapi

import (
	"errors"
	"net/http"

	"github.com/jsxcultivator/ferry/internal/access"
	"github.com/jsxcultivator/ferry/internal/apierr"
)

// Access settings decide how the whole server is reached, so only admins
// may read or change them.
func (a *App) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	u := userFromCtx(r.Context())
	if u == nil || !u.IsAdmin {
		writeError(w, apierr.New(apierr.Forbidden, "only admins can change how Ferry is reached"))
		return false
	}
	return true
}

func (a *App) handleGetAccess(w http.ResponseWriter, r *http.Request) {
	if !a.requireAdmin(w, r) {
		return
	}
	if a.Access == nil {
		writeError(w, apierr.New(apierr.Disabled, "access settings are not available"))
		return
	}
	writeJSON(w, http.StatusOK, a.Access.Status())
}

func (a *App) handleSetDomain(w http.ResponseWriter, r *http.Request) {
	if !a.requireAdmin(w, r) {
		return
	}
	if a.Access == nil {
		writeError(w, apierr.New(apierr.Disabled, "access settings are not available"))
		return
	}
	var req struct {
		Domain string `json:"domain"`
		Force  bool   `json:"force"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := a.Access.SetDomain(r.Context(), req.Domain, req.Force); err != nil {
		var de *access.DomainError
		if errors.As(err, &de) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": map[string]any{
					"code": "domain_" + de.Code, "message": de.Message, "overridable": de.Overridable,
				},
			})
			return
		}
		writeError(w, apierr.New(apierr.Internal, "could not save the domain"))
		return
	}
	writeJSON(w, http.StatusOK, a.Access.Status())
}

func (a *App) handleClearDomain(w http.ResponseWriter, r *http.Request) {
	if !a.requireAdmin(w, r) {
		return
	}
	if a.Access == nil {
		writeError(w, apierr.New(apierr.Disabled, "access settings are not available"))
		return
	}
	if err := a.Access.ClearDomain(); err != nil {
		writeError(w, apierr.New(apierr.Internal, "could not remove the domain"))
		return
	}
	writeJSON(w, http.StatusOK, a.Access.Status())
}
