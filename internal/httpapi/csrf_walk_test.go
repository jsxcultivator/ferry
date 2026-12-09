package httpapi

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

var routeParamRe = regexp.MustCompile(`\{[^}]+\}`)

// synthPath replaces chi's {param} placeholders with a harmless literal so
// the route is reachable; the handlers under test never get far enough to
// look at it since the whole point is the middleware rejecting first.
func synthPath(route string) string {
	return routeParamRe.ReplaceAllString(route, "x")
}

// TestEveryAPIRoute_AuthAndCSRF walks the *actual* chi route tree built by
// NewRouter -- the same construction cmd/ferry/serve.go uses -- and asserts
// that:
//   - every /api GET/HEAD route except the public ones returns 401 without
//     a session cookie
//   - every /api non-GET/HEAD route except the public ones returns 401
//     without a session, and 403 (missing CSRF) with a valid session but no
//     X-Ferry-CSRF header
//
// Because this discovers routes by walking the router instead of hand-
// listing them (unlike the older TestUnauthorized_EveryProtectedRoute),
// any new route added to router.go that isn't explicitly whitelisted here
// is covered automatically -- that's the point of this test per the
// security review.
func TestEveryAPIRoute_AuthAndCSRF(t *testing.T) {
	ta := newTestApp(t)
	cookie, _ := ta.login(t, "alice")

	publicGET := map[string]bool{"/healthz": true}
	publicMutating := map[string]bool{"/api/auth/login": true, "/api/auth/totp": true}

	router, ok := NewRouter(ta.App).(chi.Router)
	if !ok {
		t.Fatal("NewRouter did not return a chi.Router; update this test's walk accordingly")
	}

	checked := 0
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api") {
			return nil // /healthz and the SPA catch-all are intentionally public
		}
		path := synthPath(route)
		checked++

		switch method {
		case http.MethodGet, http.MethodHead:
			if publicGET[route] {
				return nil
			}
			resp := ta.do(t, method, path, "", "", nil)
			resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s %s without session = %d, want 401", method, route, resp.StatusCode)
			}
		default:
			if publicMutating[route] {
				return nil
			}
			noAuth := ta.do(t, method, path, "", "", nil)
			noAuth.Body.Close()
			if noAuth.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s %s without session = %d, want 401", method, route, noAuth.StatusCode)
			}
			noCSRF := ta.do(t, method, path, cookie, "", nil)
			noCSRF.Body.Close()
			if noCSRF.StatusCode != http.StatusForbidden {
				t.Errorf("%s %s with session but no CSRF header = %d, want 403", method, route, noCSRF.StatusCode)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}
	if checked < 20 {
		t.Fatalf("only checked %d routes; chi.Walk likely isn't seeing the full /api tree", checked)
	}
}
