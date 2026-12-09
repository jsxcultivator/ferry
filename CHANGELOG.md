# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.3.0] - 2026-12-09

### Added
- Whole-server mode, like aaPanel's file manager. The installer asks once (or use `--whole-server` / `--one-folder`). Ferry then shows `/`, and admins can read and edit any file. Saved files keep their owner and mode, and new files take the owner of their folder. Terminal shells stay unprivileged.
- Absolute symlinks (`/etc/localtime`, `/etc/alternatives/*`, nginx `sites-enabled`) open normally when the root is `/`.

### Fixed
- Uploaded files are now `0644` (they were left `0600`, unreadable by web servers). A replaced file keeps its previous mode and owner.
- The "writable" flag reflects Ferry's real permissions (it checked the real user ID, ignoring capabilities).
- The editor, preview and download refuse device files, pipes and sockets instead of reading them forever. Files under `/proc` open with a size cap.

### Security
- With `FERRY_ROOT=/`, non-admin accounts without their own folder can't access files.

## [0.2.0] - 2026-12-09

### Added
- Ferry is reachable from the internet out of the box. New installs listen on all addresses over HTTPS, using a self-signed certificate Ferry creates itself. The installer prints the public URL and the certificate's fingerprint, and opens the port in ufw/firewalld. `--local` keeps the old localhost-only setup, and `--public` / `--local` switch an existing install. Re-running the installer on a localhost-only install asks whether to make it public.
- Custom domains from the web interface (Settings → Access, admins only). Ferry checks the DNS record, opens ports 443 and 80, gets a Let's Encrypt certificate and renews it, with no restart. The IP address keeps working.
- `http://` requests to Ferry's HTTPS port are redirected to `https://`.
- New settings: `FERRY_TLS`, `FERRY_ACME_EMAIL`, `FERRY_ACME_DIRECTORY`, `FERRY_DOMAIN_HTTPS_PORT`, `FERRY_DOMAIN_HTTP_PORT`.

### Security
- The systemd unit grants `CAP_NET_BIND_SERVICE` (for ports 80/443) and nothing else. Ferry clears its ambient capabilities at startup, so terminal shells don't inherit it.
- The installer never puts a pre-0.2.0 binary (which can't serve HTTPS by itself) on a public address.

### Fixed
- Re-running the installer when another program has taken Ferry's configured port moves Ferry to a free port. Only the `FERRY_ADDR` line in `ferry.env` is changed, and the old file is kept as `ferry.env.bak`. `--port` on an upgrade moves an existing install to that port.

## [0.1.1] - 2026-12-09

### Fixed
- The installer checks the listen port before installing. Without `--port`/`--addr` it uses 8080 when free and otherwise picks a random free port (20000–32767) and prints it. An explicit `--port` that is taken stops the install and names the program holding it. Before, a taken port only showed up as a failed healthcheck at the end.
- Re-running the installer on an existing install now reads `FERRY_ADDR` from `/etc/ferry/ferry.env`, so the healthcheck and summary use the configured port instead of assuming 8080.
- `ferry serve` binds the port before it logs "listening". If the port is in use, it exits with a message that says so and suggests setting `FERRY_ADDR`.

## [0.1.0] - 2026-12-09

First public release. See `docs/ARCHITECTURE.md` for goals and non-goals.

### Added
- File browser with list and grid views, a typeable path bar with Tab
  completion, natural sort, multi-select (click, Shift, Ctrl and marquee),
  drag-to-move, context menus, and paging for folders with 20k+ entries.
- Copy, move, rename, delete and duplicate, with explicit conflict handling.
  Nothing is overwritten silently.
- Permissions dialog with octal, rwx-grid and symbolic chmod, plus chown.
- Resumable chunked uploads (files and folders), with progress, cancel,
  retry from the server-side offset, and a Skip / Keep both / Replace prompt
  on name conflicts. Streaming downloads, and ZIP downloads for folders and
  multi-selections.
- ZIP and TAR (gz, bz2, xz) extract and create, with zip-slip, symlink and
  archive-bomb guards.
- Monaco editor, loaded on demand: language detection (including nginx,
  .env, Dockerfile, TOML and systemd units), byte-exact encoding and
  line-ending handling, etag conflict detection with reload / compare /
  overwrite, Save As, and optional autosave.
- xterm.js terminal backed by a real PTY: multiple tabs, reconnect with
  scrollback replay, accurate connection states, accessible light and dark
  palettes, and a key strip on mobile.
- Search by name or content, previews (images, PDF, Markdown, JSON, CSV,
  text), bookmarks, recent files, and a command palette.
- Light theme by default, plus dark and system. Responsive layouts for
  tablet and phone.
- Argon2id passwords, sessions with idle and absolute expiry, optional TOTP
  2FA, CSRF and Origin checks, and rate limiting for logins and 2FA codes.
  Filesystem access is sandboxed with Go's `os.Root`.
- Single static binary for linux/amd64 and linux/arm64 with the frontend
  embedded. Also: an installer, a hardened systemd unit, a Docker image, and
  reverse-proxy guides.

[Unreleased]: https://github.com/jsxcultivator/ferry/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/jsxcultivator/ferry/releases/tag/v0.1.0
