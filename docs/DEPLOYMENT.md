# Deploying Ferry

Ferry ships one static binary (plus SQLite as a library, no separate DB
server). Two supported paths: the installer script, or Docker.

## Quick path: the installer

```
curl -fsSL https://raw.githubusercontent.com/jsxcultivator/ferry/main/deploy/install.sh -o install.sh
less install.sh   # read it before running anything as root
sudo bash install.sh
```

Supports Ubuntu 22.04+ and Debian 12+ out of the box; other systemd distros
get a warning and best-effort support. See `deploy/install.sh --help` for
every flag (`--version`, `--binary`, `--port`, `--addr`, `--root`, `--admin`,
`--no-terminal`, `--yes`, `--uninstall`, `--purge`).

Port choice on a first install: with no `--port`/`--addr`, Ferry gets 8080
if it's free, otherwise a random free port between 20000 and 32767 (below the
kernel's ephemeral range). The chosen port is written to `FERRY_ADDR` and
printed in the summary. If you pass `--port`/`--addr` and it's taken, the
installer stops and names the program holding it. On upgrades the port in
`/etc/ferry/ferry.env` is kept, unless another program has taken it since;
then Ferry moves to a free port. Only the `FERRY_ADDR` line changes, and the
old file is saved as `ferry.env.bak`. `--port` on an upgrade moves Ferry to
that port.

Re-running the installer on an existing install upgrades it in place: it
backs up the database, saves the previous binary to `/usr/local/bin/ferry.prev`,
and restarts the service. See `docs/UPGRADING.md` for the full procedure and
rollback.

## Verified on

The installer, upgrade/rollback/backup/restore, uninstall, Docker image, and
the terminal feature under systemd hardening have each been exercised
end-to-end (real binary, real systemd unit, `curl`+WebSocket client driving
the actual HTTP/WS API) on:

| Distro | Date | Arch | Notes |
|---|---|---|---|
| Ubuntu 24.04 LTS | 2026-12-09 | amd64 | Full cycle: install, upgrade, rollback, backup/restore, uninstall/--purge, terminal PTY (`uid=997(ferry)`) |
| Ubuntu 22.04 LTS | 2026-12-09 | amd64 | Install + healthz/login + terminal PTY (`uid=999(ferry)`) |
| Debian 12 (bookworm) | 2026-12-09 | amd64 | Install + healthz/login + terminal PTY (`uid=997(ferry)`) |
| Docker (`debian:bookworm-slim` runtime image) | 2026-12-09 | amd64 | Build, healthcheck, login, terminal PTY (`uid=10001(ferry)`), host-volume file ownership |

arm64 is cross-compiled and produces a valid static ELF binary
(`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./cmd/ferry`), and
`release.yml` builds/publishes `linux/arm64` via QEMU, but it has **not**
been run under emulation or on real arm64 hardware — the test host had no
`binfmt_misc` aarch64 registration and we do not install QEMU on shared
infrastructure. Treat arm64 as CI-built-but-not-boot-tested until someone
runs it on a real arm64 box or a host with QEMU already set up.

## Manual install (no script)

1. Download `ferry_<version>_linux_<arch>.tar.gz` and `SHA256SUMS` from the
   [releases page](https://github.com/jsxcultivator/ferry/releases), verify:
   ```
   sha256sum -c <(grep ferry_<version>_linux_<arch>.tar.gz SHA256SUMS)
   tar -xzf ferry_<version>_linux_<arch>.tar.gz
   ```
2. Create a system user and directories:
   ```
   sudo useradd --system --home-dir /var/lib/ferry --shell /usr/sbin/nologin --create-home ferry
   sudo install -m 0755 ferry /usr/local/bin/ferry
   sudo mkdir -p /etc/ferry /var/lib/ferry /srv/ferry
   sudo chown root:ferry /etc/ferry && sudo chmod 0750 /etc/ferry
   sudo chown ferry:ferry /var/lib/ferry /srv/ferry
   ```
3. Copy `deploy/ferry.env.example` to `/etc/ferry/ferry.env`, edit it, then:
   ```
   sudo chown root:ferry /etc/ferry/ferry.env && sudo chmod 0640 /etc/ferry/ferry.env
   ```
4. Create the first admin user:
   ```
   printf '%s' 'a-strong-password' | sudo -u ferry /usr/local/bin/ferry user add admin --admin --password-stdin --config /etc/ferry/ferry.env
   ```
5. Install `deploy/ferry.service` to `/etc/systemd/system/ferry.service`, then:
   ```
   sudo systemctl daemon-reload
   sudo systemctl enable --now ferry
   ```
6. Check it: `curl -s http://127.0.0.1:8080/healthz` or
   `ferry healthcheck --addr 127.0.0.1:8080`.

## Configuration

Full reference: `docs/CONFIGURATION.md`. In short: `/etc/ferry/ferry.env` is a
`KEY=VALUE` file read by `ferry serve --config`, and real environment
variables (e.g. from the systemd unit) always win over it.

## Logs

```
journalctl -u ferry -f            # follow
journalctl -u ferry -n 200        # last 200 lines
journalctl -u ferry --since today
```
Set `FERRY_LOG_FORMAT=json` if you ship logs to something that parses JSON.

## Ports and firewall

Ferry binds `127.0.0.1:8080` by default — nothing to open on the firewall
for a localhost + reverse-proxy setup (see `docs/REVERSE_PROXY.md`). If you
set `FERRY_ADDR=0.0.0.0:8080` to expose it directly (not recommended without
TLS in front), open only that port, and preferably restrict it with your
firewall to known source IPs:
```
sudo ufw allow from <trusted-cidr> to any port 8080 proto tcp
```

## Access modes

Ferry has no concept of "all users of this machine." It has application
users, each with a `root` (defaults to `FERRY_ROOT`) and permission flags.
What those users can actually reach is governed by ordinary Unix
permissions of the `ferry` process, so pick one of these models up front:

**(a) Restricted to one directory (default, recommended).** `FERRY_ROOT`
points at a dedicated tree such as `/srv/ferry`, owned by `ferry:ferry`. Ferry
can only do what any normal process owned by `ferry` could do there. This is
the installer's default and fits "a file manager for a project directory or
a shared drop folder."

**(b) Everything the `ferry` user can access (`FERRY_ROOT=/`).** Ferry
becomes a general-purpose server file manager: whatever the `ferry` Unix
account can read/write, its users can reach (subject to each user's own
`root` and `read_only` flag). This is appropriate for a personal VPS where
you *are* the `ferry` user in effect. Combined with the terminal feature,
this is equivalent to shell access as `ferry` — see `SECURITY.md`.

**(c) Broader access than the `ferry` account naturally has.** Needed when
Ferry must manage files owned by other system users or system directories.
Prefer the narrowest option that works:
- **Group membership**: add `ferry` to the owning group of the target
  directories (`usermod -aG projectgroup ferry`) and set that directory's
  group permissions (`chmod g+rwX`, and `chmod g+s` on subdirectories you
  want to inherit the group).
- **POSIX ACLs** (finer-grained, no group sprawl):
  ```
  sudo setfacl -R -m u:ferry:rwX /path/to/dir
  sudo setfacl -R -d -m u:ferry:rwX /path/to/dir   # default ACL for new entries
  ```
- **Ambient capabilities** (`CAP_CHOWN`/`CAP_FOWNER` for the `/api/fs/chown`
  endpoint to work outside trivial cases, `CAP_DAC_OVERRIDE` to bypass
  permission checks entirely): uncomment the relevant lines in
  `deploy/ferry.service`'s `CapabilityBoundingSet=`/`AmbientCapabilities=`.
  `CAP_DAC_OVERRIDE` is a meaningfully larger blast radius — it lets Ferry
  (and therefore anyone who compromises an account on it, including via the
  terminal) read and write files it would otherwise be denied, machine-wide.
  Only grant it if you understand that trade-off.

**Never run Ferry as root** and never use `sudo` inside its process to widen
access — that defeats every other mitigation in `SECURITY.md`.
