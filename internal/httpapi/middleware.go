package httpapi

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/config"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError renders the standard {"error":{code,message,...extra}} body.
func writeError(w http.ResponseWriter, err error) {
	ae, ok := apierr.As(err)
	if !ok {
		ae = apierr.Wrap(apierr.Internal, "internal error", err)
	}
	body := map[string]any{"code": string(ae.Code), "message": ae.Message}
	for k, v := range ae.Extra {
		body[k] = v
	}
	w.Header().Set("Content-Type", "application/json")
	if ae.Code == apierr.RateLimited {
		// handlers set Retry-After themselves before calling writeError
	}
	w.WriteHeader(ae.Code.HTTPStatus())
	_ = json.NewEncoder(w).Encode(map[string]any{"error": body})
}

func (a *App) mwRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := randomHex(8)
		w.Header().Set("X-Request-Id", id)
		ctx := context.WithValue(r.Context(), ctxReqID, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Flush keeps streaming responses (zip downloads, search) flushing through the recorder.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack is required for WebSocket upgrades (terminal); without it the
// upgrade fails with 501 Not Implemented.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("response writer does not support hijacking")
	}
	s.status = http.StatusSwitchingProtocols
	return h.Hijack()
}

func (a *App) mwAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		reqID, _ := r.Context().Value(ctxReqID).(string)
		a.logger().Info("request",
			"method", r.Method, "path", r.URL.Path, "status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(), "request_id", reqID,
			"remote", clientIP(r, a.Cfg))
	})
}

func (a *App) logger() *slog.Logger {
	if a.Log != nil {
		return a.Log
	}
	return slog.Default()
}

func (a *App) mwRecoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				a.logger().Error("panic", "err", rec, "stack", string(debug.Stack()))
				writeError(w, apierr.New(apierr.Internal, "internal error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// mwSecurityHeaders sets the exact CSP and other headers from API/ARCHITECTURE.
func (a *App) mwSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; frame-src 'self' blob:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
		if isHTTPS(r, a.Cfg) {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) mwBodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/uploads/") && r.Method != http.MethodGet {
			r.Body = http.MaxBytesReader(w, r.Body, a.Cfg.MaxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// allowedOrigins returns every origin ferry accepts for this request's Host.
func (a *App) allowedOrigins(r *http.Request) []string {
	scheme := "http"
	if isHTTPS(r, a.Cfg) {
		scheme = "https"
	}
	out := []string{scheme + "://" + r.Host}
	out = append(out, a.Cfg.Origins...)
	return out
}

func originAllowed(origin string, allowed []string) bool {
	for _, o := range allowed {
		if strings.EqualFold(o, origin) {
			return true
		}
	}
	return false
}

// mwOriginCheck enforces the Origin/Referer check on every non-GET/HEAD
// request, including login (which has no session yet).
func (a *App) mwOriginCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || isWebSocketUpgrade(r) {
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			if ref := r.Header.Get("Referer"); ref != "" {
				if idx := strings.Index(ref, "://"); idx >= 0 {
					if slash := strings.Index(ref[idx+3:], "/"); slash >= 0 {
						origin = ref[:idx+3+slash]
					} else {
						origin = ref
					}
				}
			}
		}
		if origin == "" || !originAllowed(origin, a.allowedOrigins(r)) {
			writeError(w, apierr.New(apierr.CSRF, "request origin is not allowed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

// mwAuth loads the session cookie, validates it, and attaches the user and
// session to the request context. Missing/invalid -> 401.
func (a *App) mwAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("ferry_session")
		if err != nil || cookie.Value == "" {
			writeError(w, apierr.New(apierr.Unauthorized, "authentication required"))
			return
		}
		sess, err := a.Sessions.Validate(cookie.Value)
		if err != nil {
			writeError(w, apierr.New(apierr.Unauthorized, "session expired or invalid"))
			return
		}
		u, err := a.DB.GetUserByID(sess.UserID)
		if err != nil {
			writeError(w, apierr.New(apierr.Unauthorized, "authentication required"))
			return
		}
		ctx := context.WithValue(r.Context(), ctxUser, u)
		ctx = context.WithValue(ctx, ctxSession, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// mwCSRF requires X-Ferry-CSRF on every non-GET/HEAD request, bound to the
// current session.
func (a *App) mwCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || isWebSocketUpgrade(r) {
			next.ServeHTTP(w, r)
			return
		}
		sess := sessionFromCtx(r.Context())
		got := r.Header.Get("X-Ferry-CSRF")
		if sess == nil || got == "" || got != sess.CSRF {
			writeError(w, apierr.New(apierr.CSRF, "missing or invalid CSRF token"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mwReadOnly blocks mutating requests for read-only users.
func (a *App) mwReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r.Context())
		if u != nil && u.ReadOnly {
			writeError(w, apierr.New(apierr.Forbidden, "this account is read-only"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func secureCookie(cfg *config.Config, r *http.Request) bool {
	switch cfg.SecureCookies {
	case "true":
		return true
	case "false":
		return false
	default:
		return isHTTPS(r, cfg)
	}
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, cfg *config.Config, token string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     "ferry_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   secureCookie(cfg, r),
		MaxAge:   int(maxAge.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	http.SetCookie(w, &http.Cookie{
		Name: "ferry_session", Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: secureCookie(cfg, r), MaxAge: -1,
	})
}

// mwNeedsFolder stops non-admin accounts without their own folder from
// touching files when FERRY_ROOT is the whole server: "/" is for admins.
func (a *App) mwNeedsFolder(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r.Context())
		if u != nil && !u.IsAdmin && u.Root == "" && filepath.Clean(a.Cfg.Root) == "/" {
			p := r.URL.Path
			if strings.HasPrefix(p, "/api/fs/") || strings.HasPrefix(p, "/api/editor/") || strings.HasPrefix(p, "/api/uploads") || p == "/api/system" {
				writeError(w, apierr.New(apierr.Forbidden, "this account has no folder yet. Ferry shows the whole server only to admins; ask an admin to give this account a folder (ferry user add NAME --root /some/folder)"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
