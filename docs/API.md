# Ferry HTTP API (v1)

This document is the contract between the Go backend and the React frontend. Both sides follow it exactly.

## Conventions

- Base path `/api`. JSON in and out (`Content-Type: application/json`) unless noted.
- **Virtual paths.** Every `path` is absolute *within the user's root*: `/` is the root, and paths use forward slashes. The server cleans each path and rejects NUL bytes. The server never returns host-absolute paths.
- **Auth.** Session cookie `ferry_session` (HttpOnly, SameSite=Strict, Path=/, Secure when the request is HTTPS or `FERRY_SECURE_COOKIES=true`).
- **CSRF.** Every non-GET/HEAD request must send header `X-Ferry-CSRF: <csrf>`, where `csrf` comes from `GET /api/auth/me` or the login response. Its `Origin` header (or `Referer` when Origin is absent) must also match an allowed origin: the request Host by default, plus any in `FERRY_ORIGINS`. Login itself requires only the Origin check, because no session exists yet.
- **Errors.** Any non-2xx response has the body `{"error":{"code":"<code>","message":"<human readable>"}}`.
  Codes: `bad_request`(400), `unauthorized`(401), `totp_required`(401), `forbidden`(403), `csrf`(403), `not_found`(404), `conflict`(409), `exists`(409), `stale`(409, editor etag mismatch), `too_large`(413), `rate_limited`(429, includes header `Retry-After`), `unsupported`(415), `permission_denied`(403, OS EACCES/EPERM; message explains that the ferry process user lacks permission), `outside_root`(403), `not_a_directory`(400), `is_a_directory`(400), `not_empty`(409), `binary`(415), `disabled`(403, feature disabled), `internal`(500).
- **Timestamps.** RFC 3339 strings, UTC.
- **Sizes.** Integer bytes.

### Entry object
```json
{
  "name": "nginx.conf",
  "path": "/etc-copy/nginx.conf",
  "type": "file",              // file | dir | symlink | other
  "size": 2318,
  "mtime": "2026-12-08T18:22:01Z",
  "mode": "0644",              // octal permission bits (plus setuid/setgid/sticky as 4-digit e.g. "1777")
  "mode_str": "-rw-r--r--",
  "uid": 1001, "gid": 1001,
  "owner": "ferry", "group": "ferry",   // "" if unresolvable
  "hidden": false,             // name starts with "."
  "link_target": "",           // symlink only: raw readlink value
  "link_type": "",             // symlink only: type of target ("file"/"dir"/"broken"/"outside")
  "readable": true, "writable": true    // effective access for the ferry process (access(2) semantics, best effort)
}
```

## Health
- `GET /healthz` → `200 {"status":"ok","version":"x.y.z"}` (no auth)

## Auth
- `POST /api/auth/login` `{username, password}`
  - `200 {"user":User, "csrf":"..."}` and sets cookie
  - `200 {"totp_required":true, "challenge":"<opaque, 5 min>"}` when 2FA is enabled (no cookie yet)
  - `401 unauthorized` with generic message "Incorrect username or password."
  - `429 rate_limited`
- `POST /api/auth/totp` `{challenge, code}` → same as successful login. A wrong code returns `401` and keeps the challenge, which dies after 5 attempts or 5 minutes. Failures are also rate-limited per user and per IP (`429` with `Retry-After`), and a fresh password login does not reset that limit.
- `POST /api/auth/logout` → `204`, revokes the current session
- `GET /api/auth/me` → `{"user":User, "csrf":"...", "capabilities":{"terminal":bool, "chown":bool}, "server":{"version":"...","hostname":"..."}}`
  - `User = {id, username, is_admin, can_terminal, read_only, totp_enabled, root_label}`. `root_label` is a display name for the root, for example `"/srv"` for admins, or `"home"`.
- `GET /api/auth/sessions` → `{"sessions":[{id, created_at, last_seen_at, expires_at, ip, user_agent, current}]}`
- `DELETE /api/auth/sessions/{id}` → `204`
- `POST /api/auth/password` `{current, new}` → `204`. Minimum 10 characters. Revokes all *other* sessions.
- `POST /api/auth/totp/setup` → `{"secret":"BASE32","otpauth_url":"otpauth://totp/Ferry:alice?..."}`. The pending secret is stored server-side.
- `POST /api/auth/totp/enable` `{code}` → `204`
- `POST /api/auth/totp/disable` `{password, code}` → `204`

## Filesystem
- `GET /api/fs/list?path=/&hidden=0|1&sort=name|size|mtime|type&order=asc|desc&offset=0&limit=500`
  → `{"path":"/x", "entries":[Entry], "total": 12034, "offset":0, "limit":500, "parent":"/" | null}`
  Directories sort before files for every key. The server lstats every entry so it can sort, and stops at a hard cap of 200k entries (`truncated:true` flag). `limit` max is 2000.
- `GET /api/fs/stat?path=` → `Entry` (plus `"child_count"` for dirs, best effort, capped at 10k)
- `GET /api/fs/search?path=/&q=foo&hidden=0|1&limit=200&content=0|1`
  → `{"results":[Entry], "truncated":bool, "scanned":int, "elapsed_ms":int}`
  Searches names case-insensitively (substring, or glob when `q` contains `*` or `?`). With `content=1`, it also greps text files under 1 MiB for `q` and adds `"match":{"line":n,"text":"..."}` to each result. Bounded by `FERRY_SEARCH_MAX_FILES` (default 50k) scanned and a 10 s timeout. Aborts when the client disconnects. Does not follow symlinked dirs.
- `POST /api/fs/mkdir` `{path}` → `201 Entry` (`exists` on collision)
- `POST /api/fs/touch` `{path}` → `201 Entry` (creates an empty file, `exists` on collision)
- `POST /api/fs/rename` `{path, name}` → `Entry` (rename within the same dir. `name` has no `/`, and `exists` on collision)
- `POST /api/fs/copy` / `POST /api/fs/move` `{sources:[path], dest:"/dir", conflict:"fail"|"skip"|"rename"|"overwrite"}`
  → `{"results":[{"source":path,"dest":path|null,"status":"ok"|"skipped"|"error","error":{code,message}|null}]}`
  `fail` is the default. With `fail`, the server pre-checks **all** collisions and returns `409 exists` with `{"error":{..., "conflicts":[names]}}` before touching anything. `rename` picks `name (1).ext`. `overwrite` replaces files and does not merge dirs. Copying or moving a dir into itself fails with `bad_request`. Copy preserves mode bits and mtimes and copies symlinks as symlinks. Move uses rename(2) and falls back to copy+delete across devices.
- `POST /api/fs/delete` `{paths:[path]}` → `{"results":[...same shape...]}`. Recursive. Refuses to delete `/` (the root itself).
- `POST /api/fs/chmod` `{path, mode, recursive:false}`, where `mode` is octal `"0755"` or symbolic `"u+x,go-w"` / `"a=rX"` → `Entry`
- `POST /api/fs/chown` `{path, owner:"name or uid", group:"name or gid", recursive:false}` → `Entry`. OS errors map to `permission_denied` with an explanation of the effective identity.
- `GET /api/fs/download?path=/a&path=/b`
  - single file → streamed with `Content-Disposition: attachment; filename*=UTF-8''...`, honours `Range` (`http.ServeContent`)
  - a dir or multiple paths → streamed ZIP (`<name>.zip` or `ferry-<n>-items.zip`), no temp file
- `GET /api/fs/raw?path=` → inline file bytes for previews, capped at `FERRY_PREVIEW_MAX_BYTES` (default 50 MiB). Headers: `Content-Security-Policy: sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'`, `X-Content-Type-Options: nosniff`. Images (png/jpg/gif/webp/avif/bmp/ico) and `application/pdf` keep their types. **SVG, HTML, XML and everything else are served as `text/plain; charset=utf-8`.**
- `POST /api/fs/extract` `{path, dest:"/dir"|null, conflict:"fail"|"skip"|"overwrite"}` → `{"dest":"/dir","files":n,"bytes":n}`
  Formats: .zip, .tar, .tar.gz/.tgz, .tar.bz2/.tbz2, .tar.xz/.txz. `dest` defaults to a new folder named after the archive (unique). Guards: entries resolved via os.Root, symlinks/hardlinks/devices skipped, `FERRY_EXTRACT_MAX_BYTES` (default 10 GiB), `FERRY_EXTRACT_MAX_FILES` (default 100k), compression ratio > 200:1 for an entry over 1 MiB aborts. On failure the server removes what it created.
- `POST /api/fs/compress` `{paths:[...], dest:"/dir/archive.zip", format:"zip"|"tar.gz"}` → `201 Entry`
- `GET /api/fs/disk?path=/` → `{"total":n,"free":n,"used":n,"fs_path_label":"/"}`

## Editor
- `GET /api/editor/open?path=` → `{"path","content","encoding":"utf-8"|"utf-8-bom"|"latin-1","line_ending":"lf"|"crlf"|"mixed"|"none","etag":"sha256-hex","size","mtime","writable":bool}`
  - `413 too_large` above `FERRY_EDITOR_MAX_BYTES` (default 5 MiB)
  - `415 binary` when the first 8 KiB has NUL bytes or is invalid UTF-8 with high control-char density. Latin-1 fallback applies only to otherwise-text files.
  - `content` is decoded text exactly as on disk (line endings untouched, BOM stripped and reported via `encoding`).
- `PUT /api/editor/save` `{path, content, etag:"..."|null, encoding, create:false}` → `{"etag","mtime","size"}`
  - `etag` is required when `create=false`. If the file's current sha256 ≠ `etag` → `409 stale` with `{"error":{...,"current_etag":"..."}}`.
  - `create=true` → `409 exists` if the file is present. This supports "Save As".
  - The server writes `content` bytes exactly, re-adding the BOM for `utf-8-bom` and encoding back for `latin-1`. It does not rewrite line endings; the client owns them. The write is atomic: temp file in the same dir, fsync, rename. Mode and (if possible) owner of the original are preserved.

## Uploads (resumable, chunked)
- `POST /api/uploads` `{dir, name, size, conflict:"fail"|"rename"|"overwrite", mtime?: RFC3339}` → `201 {"id","name":"final name","chunk_size":8388608,"offset":0}`
  Checks the conflict up front (`409 exists` for `fail`). Rejects `size > FERRY_UPLOAD_MAX_BYTES` with `413`. `name` may include `/` subpaths for folder uploads (for example `photos/2024/a.jpg`). Each segment is validated, and missing parent dirs are created on complete.
- `PUT /api/uploads/{id}?offset=N` raw body (`application/octet-stream`, ≤ chunk_size) → `{"offset": newOffset}`. `409 conflict` with `{"offset":actual}` if N ≠ the current offset.
- `GET /api/uploads/{id}` → `{"id","offset","size"}` (resume)
- `POST /api/uploads/{id}/complete` → `Entry`. Checks offset == size, then moves the temp file into place (rename, else copy). Re-checks the conflict for `fail` and `rename`.
- `DELETE /api/uploads/{id}` → `204` (cancel, deletes temp)
- Temp files live in `$FERRY_DATA_DIR/uploads/`. A janitor deletes uploads idle longer than `FERRY_UPLOAD_TTL` (default 24h) and cleans everything on startup that is older than the TTL. Uploads belong to the user who created them.

## Terminal
All endpoints return `403 disabled` if `FERRY_TERMINAL=false` or the user lacks `can_terminal`.
- `GET /api/terminals/shells` → `{"shells":["/bin/bash","/usr/bin/zsh"],"default":"/bin/bash"}` (from /etc/shells, existing + executable)
- `GET /api/terminals` → `{"sessions":[{id, shell, title, cwd_label, created_at, attached:bool, exited:bool}]}` (own sessions only)
- `POST /api/terminals` `{shell?:string, cwd?:virtual path, cols, rows}` → `201 {id, ...}`. Enforces `FERRY_TERMINAL_MAX_PER_USER` (default 8) and `FERRY_TERMINAL_MAX_TOTAL` (default 32). The shell must be in the shells list. `cwd` resolves inside the user's root (falls back to the root). The environment is minimal: `TERM=xterm-256color`, `COLORTERM=truecolor`, `HOME`, `USER`, `SHELL`, `PATH`, `LANG`. Ferry secrets are never inherited.
- `DELETE /api/terminals/{id}` → `204` (kills the process group)
- `GET /api/terminals/{id}/ws`: WebSocket. Cookie-authenticated, Origin checked, owner checked.
  - client→server **binary** frames = stdin bytes
  - client→server **text** frames = JSON control: `{"type":"resize","cols":120,"rows":32}`
  - server→client **binary** frames = pty output. On attach, the server first replays the scrollback ring buffer (256 KiB).
  - server→client **text** frames: `{"type":"exit","code":0}`, `{"type":"error","message":"..."}`
  - Only one live attachment per session. A new attach replaces the old one (old socket closed with code 4001 "replaced").
  - If no client is attached for `FERRY_TERMINAL_IDLE_TIMEOUT` (default 30m), the session is killed. When the process exits, the session is marked exited and removed 60 s after notifying.

## Preferences, bookmarks, recent
- `GET /api/prefs` → `{"prefs":{...free-form JSON object, max 64 KiB}}`. `PUT /api/prefs` `{prefs}` → `204`
  Frontend keys: `theme:"light"|"dark"|"system"`, `view:"list"|"grid"`, `showHidden`, `sort`, `order`, `editor:{fontSize,wordWrap,minimap,autosave,theme,tabSize}`, `terminal:{fontSize}`.
- `GET /api/bookmarks` → `{"bookmarks":[{id,path,label,created_at}]}`; `POST /api/bookmarks` `{path,label?}` → `201`; `DELETE /api/bookmarks/{id}` → `204`; `PATCH /api/bookmarks/{id}` `{label}`
- `GET /api/recent?limit=30` → `{"recent":[{path, kind:"file"|"dir", opened_at}]}`; `POST /api/recent` `{path, kind}` → `204` (upsert, keeps 100); `DELETE /api/recent` → `204` (clear)

## System
- `GET /api/system` → `{"hostname","os":"Ubuntu 24.04.1 LTS","kernel","arch","version","go_version","started_at","process":{"uid","gid","user","groups":[...]},"root_label","disk":{total,free,used}}`

## Access (admins only)

Non-admins get `403 forbidden` on all three.

- `GET /api/access` → `{mode, addr, urls[], public_ips[], fingerprint?, domain:{name, state, error?, warning?, not_after?, url?}}`.
  `mode` is `off` | `self-signed` | `files`. `domain.state` is `""` (none) | `issuing` | `active` | `error`.
- `PUT /api/access/domain` `{domain, force?}` → the same status, with `domain.state` = `issuing`; poll `GET /api/access` until it settles.
  The domain may be pasted as a URL; it is normalised. Problems return `422` with
  `{"error":{"code","message","overridable"}}`, where `code` is `domain_invalid`, `domain_dns_missing`,
  `domain_dns_mismatch` (overridable with `force: true`, for NAT) or `domain_port_in_use`. `message` is written for people.
- `DELETE /api/access/domain` → status with no domain. Stops serving ports 443/80; the main address is unaffected.

## Read-only users
If `user.read_only`, every mutating fs/editor/upload endpoint returns `403 forbidden`. Read-only users also never get a terminal, even when `can_terminal` is set: a shell would bypass the restriction. Terminal endpoints return `403 disabled` and `capabilities.terminal` is `false`.
