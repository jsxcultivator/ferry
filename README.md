# Ferry

Ferry is a self-hosted, browser-based file manager for a Linux server: a
file browser, a Monaco code editor, and an xterm.js terminal, served from
one static Go binary with the frontend embedded in it. SQLite for state, no
separate database to run.

## What it is, and isn't

Ferry is a file manager with an editor and a terminal attached. It is not a
server control panel: no DNS, no mail, no databases, no app installers, no
cron UI, no monitoring dashboards. If you want an aaPanel/cPanel-style
all-in-one, Ferry isn't that, by design — see `docs/ARCHITECTURE.md` for the
full goals/non-goals list.

## Features

- File browser: list, search (name or content), rename, copy/move with
  conflict handling, chmod/chown, zip/tar create and extract (with zip-slip
  and archive-bomb guards), streaming single/multi-file/dir download,
  resumable chunked uploads.
- Monaco editor, loaded on demand, with atomic saves and optimistic
  concurrency (etag) to avoid clobbering concurrent edits.
- xterm.js terminal over WebSocket, backed by a real PTY — **this is
  genuine shell access as the `ferry` process user, not a sandbox**. See
  `SECURITY.md` before you enable it for anyone but yourself.
- Session auth with Argon2id password hashing and optional TOTP 2FA.
  Login attempts and 2FA codes are rate-limited per IP and per user.
- Multiple users, each with their own filesystem root, read-only flag, and
  terminal permission.

## Screenshots

![File browser with the terminal panel open](docs/screenshots/desktop-light.png)

| | |
|---|---|
| ![Editor](docs/screenshots/editor.png) | ![Dark mode](docs/screenshots/desktop-dark.png) |
| ![Grid view with image thumbnails](docs/screenshots/files-grid.png) | ![Sign in](docs/screenshots/login.png) |

On phones, the file list and the terminal get their own layouts. The terminal adds a row of keys for Esc, Tab, Ctrl, Alt and the arrows.

<p>
  <img src="docs/screenshots/mobile-files.png" width="260" alt="Mobile file list">
  <img src="docs/screenshots/mobile-terminal.png" width="260" alt="Mobile terminal with key strip">
</p>

## Quick install

```
curl -fsSL https://raw.githubusercontent.com/jsxcultivator/ferry/main/deploy/install.sh -o install.sh
less install.sh   # read it — it's going to run as root
sudo bash install.sh
```
Installs Ferry as a systemd service on Ubuntu 22.04+/Debian 12+ (other
systemd distros work with a warning), creates a dedicated `ferry` system
user, and creates your first admin account. See `docs/DEPLOYMENT.md` for the
manual path and every installer flag, and `docs/UPGRADING.md` for upgrades
and rollback.

## Docker

```
docker compose up -d
docker compose exec -it ferry ferry user add admin --admin
```
See `docker-compose.yml` for the volume layout and UID/GID notes, and
`Dockerfile` for the image itself (debian-slim, not distroless, because the
terminal feature execs a real shell inside the container).

## First login

Open the address the installer printed (by default, Ferry binds
`127.0.0.1:8080` — tunnel in with `ssh -L 8080:127.0.0.1:8080 user@host`, or
put it behind a reverse proxy, see `docs/REVERSE_PROXY.md`). Log in with the
admin account you created, and set up TOTP 2FA from the account menu.

## Configuration

Ferry reads environment variables, optionally from a file via
`ferry serve --config /etc/ferry/ferry.env`. Full reference, every
variable and default: `docs/CONFIGURATION.md`. Common ones:

| Variable | Default | Meaning |
|---|---|---|
| `FERRY_ADDR` | `127.0.0.1:8080` | Listen address |
| `FERRY_ROOT` | `/srv/ferry` | Default filesystem root presented as `/` |
| `FERRY_DATA_DIR` | `/var/lib/ferry` | SQLite DB + upload temp dir |
| `FERRY_TERMINAL` | `true` | Enable the terminal feature globally |

## Security

Read `SECURITY.md`. The short version: the terminal feature is unconfined
shell access as the `ferry` OS user, not a sandboxed capability — only grant
it to accounts you'd trust with a real shell login. Everything else (file
browsing, editing, archives) is bounded by Go's `os.Root` sandbox and is
safe to expose to less-trusted accounts with `read_only` set.

## Development

Requirements: Go 1.25+ (the filesystem sandbox uses `os.Root` APIs,
including `Chmod`/`Chown`/`Rename`, added/extended in 1.25) and Node 20+.

```
git clone https://github.com/jsxcultivator/ferry.git
cd ferry
make dev     # runs the Go backend and the Vite dev server together
```
See `CONTRIBUTING.md` for the full dev setup, test commands, and coding
standards.

## Documentation

- `docs/ARCHITECTURE.md` — system design, trust boundaries, threat model summary
- `docs/API.md` — the HTTP API contract between backend and frontend
- `docs/CONFIGURATION.md` — every environment variable and the CLI
- `docs/DEPLOYMENT.md`, `docs/REVERSE_PROXY.md`, `docs/UPGRADING.md` — running it in production
- `docs/BENCHMARKS.md` — performance methodology and measured numbers
- `SECURITY.md` — threat model, hardening checklist, vulnerability reporting

## Contributing

See `CONTRIBUTING.md`. Bug reports and PRs welcome.

## License

MIT — see `LICENSE`.
