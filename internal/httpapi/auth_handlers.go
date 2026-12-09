package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/auth"
	"github.com/jsxcultivator/ferry/internal/store"
	"github.com/jsxcultivator/ferry/internal/sysinfo"
)

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return apierr.New(apierr.BadRequest, "invalid JSON body")
	}
	return nil
}

func userView(u *store.User, rootLabel string) map[string]any {
	return map[string]any{
		"id": u.ID, "username": u.Username, "is_admin": u.IsAdmin,
		"can_terminal": u.CanTerminal, "read_only": u.ReadOnly,
		"totp_enabled": u.TOTPEnabled, "root_label": rootLabel,
	}
}

func (a *App) loginLimiterKeys(r *http.Request, username string) (ipKey, userKey string) {
	ip := clientIP(r, a.Cfg)
	return "ip:" + ip, "user:" + username
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	ipKey, userKey := a.loginLimiterKeys(r, req.Username)
	if ok, retry := a.Limiter.Allow(ipKey); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())))
		writeError(w, apierr.New(apierr.RateLimited, "too many login attempts, try again later"))
		return
	}
	if ok, retry := a.Limiter.Allow(userKey); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())))
		writeError(w, apierr.New(apierr.RateLimited, "too many login attempts, try again later"))
		return
	}

	u, err := a.DB.GetUserByUsername(req.Username)
	validPW := false
	if err == nil {
		validPW = auth.VerifyPassword(u.PasswordHash, req.Password)
	} else {
		// Run the same expensive hash comparison against a dummy hash so
		// unknown-username timing matches known-username timing.
		auth.VerifyPassword(auth.DummyHash, req.Password)
	}
	if err != nil || !validPW {
		a.Limiter.RecordFailure(ipKey)
		a.Limiter.RecordFailure(userKey)
		writeError(w, apierr.New(apierr.Unauthorized, "Incorrect username or password."))
		return
	}
	a.Limiter.RecordSuccess(ipKey)
	a.Limiter.RecordSuccess(userKey)

	if u.TOTPEnabled {
		tok, err := a.Challenges.Create(u.ID)
		if err != nil {
			writeError(w, apierr.New(apierr.Internal, "internal error"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"totp_required": true, "challenge": tok})
		return
	}
	a.finishLogin(w, r, u)
}

func (a *App) handleTOTPLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	userID, ok := a.Challenges.Attempt(req.Challenge)
	if !ok {
		writeError(w, apierr.New(apierr.Unauthorized, "This sign-in attempt expired. Enter your password again."))
		return
	}
	// Second-factor brute force protection. A correct password resets the
	// password limiter, so TOTP failures get their own per-user and per-IP
	// keys that a fresh password login does not clear.
	totpUserKey := "totp-user:" + strconv.FormatInt(userID, 10)
	totpIPKey := "totp-ip:" + clientIP(r, a.Cfg)
	for _, k := range []string{totpUserKey, totpIPKey} {
		if ok, retry := a.Limiter.Allow(k); !ok {
			a.Challenges.Delete(req.Challenge)
			w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())))
			writeError(w, apierr.New(apierr.RateLimited, "too many incorrect codes, try again later"))
			return
		}
	}
	u, err := a.DB.GetUserByID(userID)
	if err != nil {
		writeError(w, apierr.New(apierr.Unauthorized, "authentication required"))
		return
	}
	step, ok := auth.VerifyTOTP(u.TOTPSecret, req.Code, auth.CurrentStep(time.Now()), u.TOTPLastStep)
	if !ok {
		a.Limiter.RecordFailure(totpUserKey)
		a.Limiter.RecordFailure(totpIPKey)
		writeError(w, apierr.New(apierr.Unauthorized, "That code didn't work. Check your authenticator app and try again."))
		return
	}
	a.Challenges.Delete(req.Challenge)
	a.Limiter.RecordSuccess(totpUserKey)
	a.Limiter.RecordSuccess(totpIPKey)
	_ = a.DB.SetTOTPLastStep(u.ID, step)
	a.finishLogin(w, r, u)
}

func (a *App) finishLogin(w http.ResponseWriter, r *http.Request, u *store.User) {
	issued, err := a.Sessions.Create(u.ID, clientIP(r, a.Cfg), r.UserAgent())
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	setSessionCookie(w, r, a.Cfg, issued.Token, a.Cfg.SessionTTL)
	writeJSON(w, http.StatusOK, map[string]any{"user": userView(u, a.RootLabel(u)), "csrf": issued.CSRF})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r.Context())
	if sess != nil {
		_ = a.Sessions.Revoke(sess.ID)
	}
	clearSessionCookie(w, r, a.Cfg)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	sess := sessionFromCtx(r.Context())
	info := sysinfo.Collect()
	writeJSON(w, http.StatusOK, map[string]any{
		"user": userView(u, a.RootLabel(u)),
		"csrf": sess.CSRF,
		"capabilities": map[string]any{
			"terminal": a.Cfg.Terminal && u.CanTerminal && !u.ReadOnly,
			"chown":    true,
		},
		"server": map[string]any{"version": info.Version, "hostname": info.Hostname},
	})
}

func (a *App) handleListSessions(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	cur := sessionFromCtx(r.Context())
	sessions, err := a.Sessions.List(u.ID)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	out := make([]map[string]any, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, map[string]any{
			"id": s.ID, "created_at": s.CreatedAt, "last_seen_at": s.LastSeenAt,
			"expires_at": s.ExpiresAt, "ip": s.IP, "user_agent": s.UserAgent,
			"current": s.ID == cur.ID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (a *App) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	sessions, _ := a.Sessions.List(u.ID)
	owned := false
	for _, s := range sessions {
		if s.ID == id {
			owned = true
			break
		}
	}
	if !owned {
		writeError(w, apierr.New(apierr.NotFound, "no such session"))
		return
	}
	_ = a.Sessions.Revoke(id)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	sess := sessionFromCtx(r.Context())
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if !auth.VerifyPassword(u.PasswordHash, req.Current) {
		writeError(w, apierr.New(apierr.Unauthorized, "current password is incorrect"))
		return
	}
	if len(req.New) < 10 {
		writeError(w, apierr.New(apierr.BadRequest, "new password must be at least 10 characters"))
		return
	}
	hash, err := auth.HashPassword(req.New)
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	if err := a.DB.SetPasswordHash(u.ID, hash); err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	_ = a.Sessions.RevokeOthers(u.ID, sess.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	if err := a.DB.SetTOTPPending(u.ID, secret); err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret": secret, "otpauth_url": auth.OTPAuthURL("Ferry", u.Username, secret),
	})
}

func (a *App) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	fresh, err := a.DB.GetUserByID(u.ID)
	if err != nil || fresh.TOTPPending == "" {
		writeError(w, apierr.New(apierr.BadRequest, "no pending TOTP setup"))
		return
	}
	if _, ok := auth.VerifyTOTP(fresh.TOTPPending, req.Code, auth.CurrentStep(time.Now()), 0); !ok {
		writeError(w, apierr.New(apierr.BadRequest, "invalid code"))
		return
	}
	if err := a.DB.EnableTOTP(u.ID); err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r.Context())
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if !auth.VerifyPassword(u.PasswordHash, req.Password) {
		writeError(w, apierr.New(apierr.Unauthorized, "password is incorrect"))
		return
	}
	fresh, _ := a.DB.GetUserByID(u.ID)
	if fresh == nil || !fresh.TOTPEnabled {
		writeError(w, apierr.New(apierr.BadRequest, "TOTP is not enabled"))
		return
	}
	if _, ok := auth.VerifyTOTP(fresh.TOTPSecret, req.Code, auth.CurrentStep(time.Now()), fresh.TOTPLastStep); !ok {
		writeError(w, apierr.New(apierr.BadRequest, "invalid code"))
		return
	}
	if err := a.DB.DisableTOTP(u.ID); err != nil {
		writeError(w, apierr.New(apierr.Internal, "internal error"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
