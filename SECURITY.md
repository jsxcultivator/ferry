# Security

## Supported versions

Only the latest tagged release gets security fixes. Ferry is pre-1.0; there
is no long-term support branch yet.

## Reporting a vulnerability

Please use [GitHub private security advisories](https://github.com/jsxcultivator/ferry/security/advisories/new)
for this repository rather than a public issue. If that's not available,
open an issue asking a maintainer to enable it, without details. We aim to
acknowledge within a few days.

## Threat model

Ferry's assets, attacker profiles and the headline mitigations are
summarized in `docs/ARCHITECTURE.md`. This expands on it.

### Assets
- Session tokens and the Argon2id password hashes in the SQLite DB.
- The contents of every user's filesystem root (`FERRY_ROOT` or a per-user
  override) — potentially the entire server's filesystem if configured that
  way (see `docs/DEPLOYMENT.md`'s access-modes section).
- Shell access as the `ferry` OS user, if the terminal feature is enabled
  for a given account.
- The `ferry` process's own integrity (a compromise there is a compromise of
  everything above, for every user).

### Trust boundaries
1. **Internet → Ferry.** Nothing is trusted before a valid session cookie.
   Unauthenticated routes: `/api/auth/login`, `/api/auth/totp`, `/healthz`,
   static assets.
2. **Authenticated user → filesystem.** Enforced by `internal/fsx` via Go's
   `os.Root`, a kernel-level beneath-root resolution — not string-prefix
   checks. See `ARCHITECTURE.md` for why that distinction matters
   (symlink/TOCTOU safety).
3. **Authenticated user → shell.** The terminal is a deliberate hole in (2):
   it is NOT confined by `FERRY_ROOT`. A user with `can_terminal=true` has
   the full run of whatever the OS `ferry` account can reach — other users'
   files outside their configured root if the `ferry` account can read
   them, outbound network access, the ability to read environment variables
   of spawned processes, etc. Treat "give this account terminal access" as
   equivalent to "give this person a shell login as `ferry`."
4. **Ferry → OS.** Runs as a dedicated non-root system user. No sudo, no
   setuid. Privilege it needs beyond its own files (e.g. `chown` to another
   user) must be granted explicitly and narrowly (ACLs, group membership, or
   `CAP_CHOWN`/`CAP_FOWNER` — see `docs/DEPLOYMENT.md`), never by running as
   root.

### Attacker profiles
| Profile | Capability | Primary mitigations |
|---|---|---|
| Unauthenticated internet attacker | Can reach `/api/auth/*`, `/healthz`, static assets only | Argon2id, login rate limiting + lockout, generic error messages, TLS (your responsibility — see `docs/REVERSE_PROXY.md`) |
| Authenticated low-privilege user | Session cookie for an account with `read_only` and/or a narrow `root`, no terminal | `os.Root` sandbox, `read_only` enforced on every mutating endpoint, archive-extraction guards, per-request size caps |
| Authenticated user with terminal access | Same as above, plus `can_terminal=true` | None beyond the OS's own permissions for the `ferry` account — by design. Don't grant terminal access to anyone you wouldn't give a shell account to |
| Network attacker (MITM) | Sits on the path between client and Ferry | TLS termination at the reverse proxy (not optional — see `docs/REVERSE_PROXY.md`), HttpOnly+Secure+SameSite=Strict cookies, strict Origin checks |
| Malicious archive / upload content | Supplies a crafted zip/tar or oversized file | Entry resolution via `os.Root`, max entries/bytes/ratio, no symlink/hardlink/device entries, upload size caps, preview responses forced to safe content-types |
| Compromised Ferry process (e.g. a dependency vuln) | Code execution as the `ferry` user | Minimized via no-CGO pure-Go dependencies where practical, systemd hardening in `deploy/ferry.service` (`NoNewPrivileges`, capability bounding set, namespace/kernel restrictions), least-privilege filesystem access per the access-mode you chose |

### Residual risks (accepted, by design)
- The terminal feature is unconfined shell access. This is documented, not
  fixed — it's the point of the feature. Disable it (`FERRY_TERMINAL=false`,
  or per-user `can_terminal=false`) if you don't need it.
- `FERRY_ROOT=/` or broad ACL/capability grants widen the blast radius of
  any Ferry-level vulnerability to match. That's an operator choice covered
  in `docs/DEPLOYMENT.md`, not a bug.
- Ferry does not provide its own TLS-terminating, DDoS-resistant edge. Put a
  real reverse proxy or CDN in front for internet-facing deployments.
- No built-in audit log shipping (only `journalctl`/stdout logs). Ship them
  elsewhere yourself if you need retention or alerting.

## Whole-server mode

`install.sh --whole-server` lets Ferry read and change every file on the
machine (via `CAP_DAC_OVERRIDE`, `CAP_FOWNER`, `CAP_CHOWN`), the way a hosting
panel's file manager does. An admin account is then equivalent to root over
the filesystem: it can edit `/etc/shadow`, sudoers or systemd units. Mitigations:
only admins see `/` (non-admins need their own folder); terminal shells get
no capabilities; device files and pipes are never read; the root can't be
deleted. Use two-factor authentication and a strong password, or stay in
one-folder mode.

## Network exposure

New installs listen on all addresses and always use TLS: a self-signed
certificate by default, or a Let's Encrypt certificate once an admin adds a
domain. Plain HTTP is only ever served on loopback addresses (or when
`FERRY_TLS=off` is set explicitly for a TLS-terminating reverse proxy). The
self-signed certificate's SHA-256 fingerprint is printed by the installer,
logged at startup, and shown in Settings → Access, so a first connection
can be checked against it. Changing the domain is admin-only, needs a valid
session and CSRF token, and only accepts names that resolve to this server
(an admin can override the address check for NAT setups).

A public login page will be found by scanners. The login rate limiter,
Argon2id hashing and optional TOTP are the defences; turn on two-factor
authentication, or restrict the port to known addresses with your firewall
(docs/DEPLOYMENT.md).

## Hardening checklist

- [ ] Run behind a TLS-terminating reverse proxy (`docs/REVERSE_PROXY.md`);
      never expose plain HTTP beyond `localhost` or a fully trusted network.
- [ ] Set `FERRY_TRUSTED_PROXIES` to the proxy's address only — never a
      wildcard or a public range.
- [ ] Keep `FERRY_ROOT` as narrow as the use case allows (see
      `docs/DEPLOYMENT.md`'s access modes).
- [ ] Leave `FERRY_TERMINAL=false`, or set `can_terminal=false` per user,
      unless you specifically need remote shell access.
- [ ] Enable TOTP 2FA for every account, especially admins and anyone with
      terminal access: `ferry user reset-totp` to force re-enrollment,
      `POST /api/auth/totp/setup` + `/enable` from the UI.
- [ ] Use the systemd unit as shipped (`deploy/ferry.service`) rather than a
      hand-run binary — it already drops privileges it doesn't need.
- [ ] Back up the database regularly (`ferry backup`, see
      `docs/UPGRADING.md`) and store backups off-box.
- [ ] Keep Ferry updated; watch the repo's releases/security advisories.
- [ ] Don't grant `CAP_DAC_OVERRIDE` or run as root to "make permissions
      work" — fix ownership/ACLs/group membership instead (see
      `docs/DEPLOYMENT.md`).

## Disabling the terminal

Globally: `FERRY_TERMINAL=false` in `/etc/ferry/ferry.env`, then
`systemctl restart ferry`. Per user: `ferry user add <name> --no-terminal`
at creation time (there is currently no separate CLI flag to flip it after
creation other than recreating the account or editing the DB directly —
track this in the API docs if that changes).

## Two-factor authentication

Strongly recommended for every account. `POST /api/auth/totp/setup` returns
a secret and `otpauth://` URL to scan into any standard TOTP app; `/enable`
with the resulting 6-digit code turns it on. `ferry user reset-totp <name>`
lets an admin clear it for account recovery.
