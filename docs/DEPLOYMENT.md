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

## Ports, HTTPS and firewall

The installer makes Ferry public by default: `FERRY_ADDR=0.0.0.0:<port>`,
served over HTTPS with a self-signed certificate Ferry creates in
`/var/lib/ferry/tls/` (it covers the server's IP addresses and hostname, and
is regenerated if they change). Typing `http://` on that port redirects to
`https://`. If ufw or firewalld is active, the installer allows that one
port and removes the rule again on uninstall. Your hosting provider's
firewall (security groups and the like) is outside the server, so allow the
port there yourself.

To restrict who can connect at all, replace the installer's rule with one
for known source addresses:
```
sudo ufw delete allow <port>/tcp
sudo ufw allow from <trusted-cidr> to any port <port> proto tcp
```

`--local` installs (or `FERRY_ADDR=127.0.0.1:<port>`) speak plain HTTP on
localhost and need nothing opened; reach them through an SSH tunnel or your
own reverse proxy (`docs/REVERSE_PROXY.md`). Re-run the installer with
`--public` or `--local` to switch an existing install.

### Custom domain

An admin can add a domain in **Settings → Access**. Ferry checks that the
domain's A/AAAA record points at this server, then opens ports 443 and 80
and gets a certificate from Let's Encrypt (TLS-ALPN-01 on 443, or HTTP-01
on 80), with no restart. Certificates are cached in `/var/lib/ferry/acme/`
and renewed automatically. Port 80 also redirects `http://` to `https://`.
The IP address keeps working alongside the domain.

Requirements:
- ports 80 and 443 open (`sudo ufw allow 80,443/tcp`, plus your provider's
  firewall);
- nothing else listening on 443 for that address (nginx, Apache, Caddy). If
  something is, Ferry says so in Settings → Access; put Ferry behind that
  program instead (`docs/REVERSE_PROXY.md`);
- with Cloudflare, set the record to "DNS only" (grey cloud).

The systemd unit grants Ferry exactly one capability for this,
`CAP_NET_BIND_SERVICE` (binding ports below 1024). Ferry clears its ambient
capability set at startup, so terminal shells and other processes it starts
do not inherit it. Docker images default to `FERRY_TLS=off`; the domain
feature there needs ports 80/443 published to the container.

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

**(b) The whole server, like a hosting panel (`install.sh --whole-server`).**
The installer sets `FERRY_ROOT=/` and adds a systemd drop-in,
`/etc/systemd/system/ferry.service.d/whole-server.conf`, that:
- grants `CAP_DAC_OVERRIDE`, `CAP_DAC_READ_SEARCH`, `CAP_FOWNER` and
  `CAP_CHOWN`, so Ferry can read and write any file, change any mode, and keep
  owners intact (a saved `/etc/nginx/nginx.conf` stays `root:root`; a file
  created in `/var/www/site` takes that folder's owner);
- turns off `ProtectSystem` and `PrivateTmp`, so `/etc`, `/usr` and `/tmp` are
  the real ones.

Ferry still runs as the `ferry` user, not root. It clears its ambient
capabilities at startup, so **terminal shells get none of these powers**:
they are plain `ferry` shells. Only admin accounts see `/`; a non-admin
account needs its own folder (`ferry user add NAME --root /some/dir`), or
Ferry refuses its file requests. Device files, pipes and sockets are never
opened for reading, and search skips `/proc`, `/sys`, `/dev` and `/run`. Root
itself can't be deleted. Remove the drop-in, or run
`install.sh --one-folder`, to go back.

Treat an admin login in this mode like root access to the server's files:
turn on two-factor authentication.

**(c) Everything the `ferry` user can access (`FERRY_ROOT=/`, no drop-in).** Ferry
becomes a general-purpose server file manager: whatever the `ferry` Unix
account can read/write, its users can reach (subject to each user's own
`root` and `read_only` flag). This is appropriate for a personal VPS where
you *are* the `ferry` user in effect. Combined with the terminal feature,
this is equivalent to shell access as `ferry` — see `SECURITY.md`.

**(d) Broader access for specific directories only.** Needed when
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
