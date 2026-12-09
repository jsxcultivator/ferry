# Configuration

Ferry reads environment variables. `ferry serve --config /etc/ferry/ferry.env` loads a `KEY=VALUE` file (with `#` comments) first, and real environment variables override it. Durations use Go syntax (`30m`, `12h`). Sizes accept a plain integer or the suffixes `K`, `M`, `G` (binary, so `5M` = 5 MiB).

| Variable | Default | Meaning |
|---|---|---|
| `FERRY_ADDR` | `127.0.0.1:8080` | Listen address. Ferry binds to localhost by default; put it behind a TLS reverse proxy or set TLS vars below |
| `FERRY_DATA_DIR` | `/var/lib/ferry` | SQLite DB, upload temp dir |
| `FERRY_ROOT` | `/srv/ferry` | Default filesystem root for users (virtual `/`). Users may have their own `root` |
| `FERRY_TLS` | `auto` | `auto`: HTTPS with your own certificate if `FERRY_TLS_CERT` is set; plain HTTP when `FERRY_ADDR` is a loopback address (SSH tunnel or reverse proxy); otherwise HTTPS with a self-signed certificate Ferry creates in `FERRY_DATA_DIR/tls/`. `self-signed` forces that certificate; `off` forces plain HTTP (only behind a TLS reverse proxy). Plain `http://` requests to an HTTPS port are redirected to `https://`. |
| `FERRY_TLS_CERT` / `FERRY_TLS_KEY` | empty | Serve HTTPS with this certificate and key |
| `FERRY_ACME_EMAIL` | empty | Optional contact address sent to Let's Encrypt for the custom domain (expiry notices) |
| `FERRY_ACME_DIRECTORY` | Let's Encrypt | ACME directory URL. Point it at Let's Encrypt staging (`https://acme-staging-v02.api.letsencrypt.org/directory`) to test without rate limits |
| `FERRY_DOMAIN_HTTPS_PORT` / `FERRY_DOMAIN_HTTP_PORT` | `443` / `80` | Ports Ferry opens when a custom domain is set in Settings → Access. Port 80 answers Let's Encrypt's challenge and redirects to HTTPS |
| `FERRY_SECURE_COOKIES` | `auto` | `auto` = Secure when request is TLS or `X-Forwarded-Proto: https` from a trusted proxy; `true`/`false` force |
| `FERRY_TRUSTED_PROXIES` | empty | Comma list of CIDRs whose `X-Forwarded-For`/`-Proto` are honoured (e.g. `127.0.0.1/32,::1/128`) |
| `FERRY_ORIGINS` | empty | Extra allowed origins for CSRF/WebSocket checks (e.g. `https://files.example.com`). Request Host is always allowed |
| `FERRY_SESSION_TTL` | `12h` | Absolute session lifetime |
| `FERRY_SESSION_IDLE` | `2h` | Idle timeout (sliding) |
| `FERRY_LOGIN_MAX_FAILS` | `5` | Failures per IP/username window before lockout |
| `FERRY_LOGIN_WINDOW` | `15m` | Failure window / lockout duration |
| `FERRY_TERMINAL` | `true` | Enable terminal feature globally |
| `FERRY_TERMINAL_SHELL` | `/bin/bash` | Default shell (falls back to `/bin/sh`) |
| `FERRY_TERMINAL_MAX_PER_USER` | `8` | |
| `FERRY_TERMINAL_MAX_TOTAL` | `32` | |
| `FERRY_TERMINAL_IDLE_TIMEOUT` | `30m` | Kill detached sessions after this |
| `FERRY_UPLOAD_MAX_BYTES` | `10G` | Per-file upload cap (0 = unlimited) |
| `FERRY_UPLOAD_CHUNK_BYTES` | `8M` | Chunk size handed to clients |
| `FERRY_UPLOAD_TTL` | `24h` | Abandoned upload expiry |
| `FERRY_EDITOR_MAX_BYTES` | `5M` | Largest file the editor opens |
| `FERRY_PREVIEW_MAX_BYTES` | `50M` | Largest file `/api/fs/raw` serves |
| `FERRY_EXTRACT_MAX_BYTES` | `10G` | Total uncompressed bytes per extraction |
| `FERRY_EXTRACT_MAX_FILES` | `100000` | |
| `FERRY_SEARCH_MAX_FILES` | `50000` | Entries scanned per search |
| `FERRY_MAX_BODY_BYTES` | `1M` | JSON request body cap (upload chunks use chunk size) |
| `FERRY_LOG_LEVEL` | `info` | `debug`/`info`/`warn`/`error` |
| `FERRY_LOG_FORMAT` | `text` | `text` or `json` |

## CLI

```
ferry serve [--config FILE]                start the server
ferry user add <name> [--admin] [--root DIR] [--no-terminal] [--read-only] [--password-stdin]
ferry user passwd <name> [--password-stdin]
ferry user list
ferry user del <name>
ferry user reset-totp <name>
ferry backup <dest.db> [--config FILE]     online consistent copy (VACUUM INTO)
ferry healthcheck [--addr host:port]       exit 0 if /healthz OK (for Docker/systemd)
ferry version
```
Without `--password-stdin`, `user add` and `user passwd` prompt twice with echo disabled. All `user` and `backup` commands accept `--config` and use `FERRY_DATA_DIR`.
