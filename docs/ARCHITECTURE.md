# Ferry: architecture

Ferry is a self-hosted, browser-based file manager for Linux servers. It has a file browser, a Monaco code editor and an xterm.js terminal. It ships as one static Go binary with the compiled frontend embedded in it.

## Goals and non-goals

Goals: reliable file management, a good editor and terminal, a secure default posture, a small footprint (about 80 MB idle RSS on linux/amd64, measured in BENCHMARKS.md), and installation in minutes.

Non-goals: hosting, DNS, mail, databases, billing and monitoring dashboards. The server panel shows six facts and nothing more.

## System diagram

```
 Browser (React SPA, embedded)                Go process "ferry" (user: ferry, non-root)
 ┌──────────────────────────┐   HTTPS/REST    ┌──────────────────────────────────────────────┐
 │ File browser / previews  │ ──────────────▶ │ httpapi (chi router, middleware chain)        │
 │ Monaco editor (lazy)     │                 │   ├─ auth      (sessions, argon2id, TOTP)     │
 │ xterm.js terminal (lazy) │ ◀─── WebSocket ─│   ├─ fsapi     ──▶ fsx (os.Root sandbox)      │
 └──────────────────────────┘                 │   ├─ uploads   ──▶ fsx + data/uploads tmp    │
                                              │   ├─ editor    ──▶ fsx (atomic writes, etag) │
                                              │   ├─ archive   ──▶ fsx (bomb/traversal guards)│
                                              │   ├─ terminal  ──▶ pty manager (creack/pty)   │
                                              │   └─ prefs/bookmarks/recent/system            │
                                              │ store (SQLite via modernc.org/sqlite, WAL)    │
                                              └──────────────────────────────────────────────┘
```

## Trust boundaries

1. **Internet to Ferry.** Everything is untrusted until a session cookie is validated. The only unauthenticated routes are `/api/auth/login`, `/api/auth/totp`, `/healthz` and the static SPA assets.
2. **Authenticated user to filesystem.** Every path from the client is a *virtual path* relative to that user's root. `internal/fsx` resolves it through Go's `os.Root` API, which enforces the boundary at the syscall level with `openat` and `RESOLVE_BENEATH`-style semantics. Symlinks that point outside the root fail, `..` escapes fail, and the check holds during TOCTOU races. Ferry never uses string-prefix checks as the security boundary.
3. **Authenticated user to shell.** The terminal is a deliberate hole in boundary 2. A shell runs with the full OS permissions of the `ferry` user, and the filesystem root does **not** confine it. For that reason the terminal is a separate capability (`FERRY_TERMINAL=false` disables it globally, and `can_terminal` disables it per user). The docs state this plainly.
4. **Ferry to OS.** Ferry runs as a dedicated system user. It never calls sudo or setuid. `chown` works only when the process already has the privilege (`CAP_CHOWN` or ownership). Ferry reports failures to the user and does not escalate.

## Threat model (summary; full version in SECURITY.md)

| Threat | Mitigation |
|---|---|
| Credential stuffing / brute force | Argon2id (m=64MiB,t=3,p=2), per-IP + per-username failure limiter with lockout, constant-time compare, generic error messages |
| Session theft | 256-bit random tokens, stored as SHA-256 hash only, HttpOnly + SameSite=Strict + Secure (when HTTPS), idle + absolute expiry, revocation list in DB, rotate on login |
| CSRF | SameSite=Strict, Origin/Referer check on all non-GET, plus `X-Ferry-CSRF` header bound to session |
| Cross-site WebSocket hijack | Cookie auth + strict Origin check against `FERRY_ORIGINS` / Host |
| Path traversal / symlink escape | `os.Root` sandbox per request, virtual path cleaning, reject NUL bytes |
| Zip-slip / archive bombs | entries resolved through `os.Root`, max entries, max total bytes, max ratio, no symlink/hardlink/device entries |
| Stored XSS via previews | `/api/fs/raw` sends `Content-Security-Policy: sandbox`, `X-Content-Type-Options: nosniff`, HTML/SVG/XML served as `text/plain`, and preview iframes are sandboxed |
| Orphaned shells / fork bombs from leaks | per-user and global terminal caps, idle-detach timeout, kill process group (SIGHUP→SIGTERM→SIGKILL) on close/shutdown |
| Resource exhaustion | request body caps, upload size cap, bounded worker pools for search/zip, HTTP timeouts, WebSocket read limits |
| Info leakage | errors return stable codes and user-safe messages. Internal absolute paths and stack traces are only written to logs |

## Repository layout

```
cmd/ferry/              main: CLI (serve, user, backup, version, healthcheck)
internal/config/        env + file config, validation
internal/logx/          slog setup
internal/store/         SQLite open, migrations, repos (users, sessions, prefs, bookmarks, recent)
internal/auth/          argon2id, sessions, limiter, TOTP (RFC 6238, stdlib only), middleware
internal/fsx/           sandboxed filesystem service on os.Root (the security core; heavily tested)
internal/archive/       zip/tar(.gz/.bz2/.xz) extract + zip/tar.gz create with guards
internal/upload/        resumable chunked uploads, janitor
internal/terminal/      PTY session manager, scrollback ring buffer, ws bridge
internal/httpapi/       router, middleware (security headers, csrf, origin, limits), handlers
internal/sysinfo/       hostname/os/arch/disk/version
web/                    React + TS + Vite + Tailwind + shadcn/ui frontend
web/dist -> embedded by internal/webui (go:embed)
deploy/                 install.sh, ferry.service, ferry.env.example, Dockerfile, compose, nginx/caddy samples
docs/                   ARCHITECTURE, API, DESIGN, CONFIGURATION, SECURITY, DEPLOYMENT, BENCHMARKS
scripts/                build.sh (cross-compile), bench/
.github/                workflows, issue + PR templates
```

## Key technical decisions

| Area | Choice | Why |
|---|---|---|
| Router | `go-chi/chi/v5` | Tiny, stdlib-compatible, maintained. Go 1.22+ mux would work but chi gives clean groups and middleware |
| WebSocket | `github.com/coder/websocket` | Maintained successor of nhooyr, context-aware, no deps |
| PTY | `github.com/creack/pty` | De-facto standard, maintained |
| SQLite | `modernc.org/sqlite` | Pure Go, no CGO, so `GOOS=linux GOARCH=arm64` cross-compiles trivially. Slight perf cost is irrelevant at this data size |
| Passwords | `golang.org/x/crypto/argon2` (Argon2id) | Spec'd; OWASP params |
| TOTP | in-house (stdlib HMAC-SHA1, ~60 lines) | Avoid a dependency for a tiny RFC |
| xz | `github.com/ulikunitz/xz` | Only pure-Go xz reader |
| Filesystem sandbox | Go `os.Root` (1.24+, extended in 1.25) | Kernel-enforced beneath-root resolution, symlink-safe, race-safe. Replaces hand-rolled prefix checks |
| Logging | `log/slog` | stdlib, JSON or text |
| Frontend state | zustand | Small and explicit |
| Virtual lists | `@tanstack/react-virtual` | Smooth listing for directories with 10k+ entries |
| Toasts | sonner (via shadcn) | Accessible, motion matches the design-engineering guidance |
| Fonts | Allo (OFL) for UI, JetBrains Mono (OFL) for code/terminal | Both self-hosted, no CDN |

Monaco and xterm are code-split and loaded only when the user opens the editor or the terminal. Monaco is bundled locally with Vite workers (no CDN), so the strict CSP still applies.

## Data

SQLite at `$FERRY_DATA_DIR/ferry.db`, WAL mode, `busy_timeout=5000`. Tables: `users`, `sessions`, `prefs`, `bookmarks`, `recent`, `settings`, `schema_migrations`. Ferry does not index the filesystem.

## Multi-user readiness

Each user has `root` (virtual root, defaults to `FERRY_ROOT`), `is_admin`, `can_terminal`, and `read_only`. Every handler pulls the user from context and builds that user's `fsx.FS`. The UI never acts as the enforcement point.
