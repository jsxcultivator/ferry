<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/banner-dark.png">
    <img src="docs/brand/banner-light.png" alt="Ferry: your server's files, editor and terminal in one browser tab" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/jsxcultivator/ferry/actions/workflows/ci.yml"><img src="https://github.com/jsxcultivator/ferry/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/jsxcultivator/ferry/releases/latest"><img src="https://img.shields.io/github/v/release/jsxcultivator/ferry?color=161616" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-161616" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/linux-amd64%20%7C%20arm64-161616" alt="Runs on Linux amd64 and arm64">
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#what-you-can-do">Features</a> ·
  <a href="#security">Security</a> ·
  <a href="docs/CONFIGURATION.md">Configuration</a> ·
  <a href="#documentation">Docs</a>
</p>

---

## What is Ferry?

You have a Linux server. You probably change things on it by SSHing in, finding the file, opening it in nano, and copying files back and forth with `scp`.

Ferry puts all of that in a browser tab. You get a file manager to browse, upload, download and organise files, a proper code editor (the one inside VS Code) to change them, and a real terminal for everything else.

It's a single program that you install on the server. It doesn't need a database server, Node.js, PHP or Docker, and it doesn't send anything anywhere.

![Ferry's file browser with the terminal panel open](docs/screenshots/desktop-light.png)

## What you can do

**Manage files**
- Browse folders as a list or a grid. Type a path into the path bar and press Tab to autocomplete it.
- Drag files or whole folders in to upload them. Big uploads are sent in chunks, so they pick up where they left off after a dropped connection.
- Copy, move, rename and delete. When a name is already taken, Ferry asks you what to do and never overwrites silently.
- Download single files, or whole folders as a ZIP.
- Extract and create `.zip`, `.tar.gz`, `.tar.bz2` and `.tar.xz` archives.
- Change permissions (as `0644`, as checkboxes, or as `u+x`) and file owners.
- Search by file name or by what's inside files.
- Preview images, PDFs, Markdown, JSON and CSV without downloading them.

**Edit code**
- The Monaco editor, with highlighting for about 20 languages, including nginx configs, `.env` files, Dockerfiles, YAML and TOML.
- Several files open in tabs. A dot marks unsaved changes, and `Ctrl+S` saves.
- If a file changes on disk while you have it open, Ferry tells you and lets you compare or reload, so you don't overwrite someone else's work.
- Line endings and encodings stay exactly as they were.

**Use a terminal**
- A real shell (bash, zsh, whatever the server has) in a panel under your files.
- Several tabs. If you close the browser, sessions keep running for 30 minutes, and the output is still there when you come back.
- On a phone, an extra row of keys gives you Esc, Tab, Ctrl and the arrows.

**Everything else**
- Light and dark themes, and a layout made for phones.
- Bookmarks, recent files, and a command palette on `Ctrl+K`.
- Several user accounts, each limited to its own folder, optionally read-only and with or without the terminal.
- Optional two-factor sign-in with any authenticator app.

### What Ferry is not

Ferry is not a hosting control panel. It won't set up websites, DNS, email, databases or SSL certificates. That's deliberate: it does one job. If you need cPanel or aaPanel, use one of those.

## Install

You need a Linux server with systemd. It's tested on Ubuntu 22.04 and 24.04 and Debian 12, and other distributions usually work. Both regular (amd64) and ARM (arm64) servers are supported.

**1. Download the installer and read it.** It runs as root, so it's worth a look.

```bash
curl -fsSL https://raw.githubusercontent.com/jsxcultivator/ferry/main/deploy/install.sh -o install.sh
less install.sh
```

**2. Run it.**

```bash
sudo bash install.sh
```

The installer:
- downloads the latest release and checks its checksum
- creates a `ferry` system user (Ferry never runs as root)
- sets up a systemd service
- opens Ferry's port in your firewall (ufw or firewalld, if one is on)
- asks you for an admin name and password

With `--yes`, it skips the questions, generates a password and prints it once.

Ferry uses port 8080. If something else on the server already has it, the installer picks a random free port instead and tells you which one at the end. To choose the port yourself, add `--port 8090`.

**3. Open it.** The installer ends by printing your address, for example:

```
Open Ferry:   https://203.0.113.10:8080
```

Ferry always uses HTTPS. Out of the box it makes its own certificate, so your browser shows a warning the first time; continue past it once. The installer also prints the certificate's fingerprint, so you can check it's really your server.

If the address doesn't load, your hosting provider probably has its own firewall in front of the server (AWS, Google Cloud, Oracle, Hetzner and others do). Allow the port there too.

**4. Add your own domain (optional).** Point an A record for your domain (say `files.example.com`) at the server's IP. Then, in Ferry, open **Settings → Access** and enter the domain. Ferry gets a free certificate from Let's Encrypt and serves the domain on the normal HTTPS port, with no browser warning, and renews it by itself. The IP address keeps working. Ports 80 and 443 need to be open for this (`sudo ufw allow 80,443/tcp`).

**5. Choose what Ferry shows.** The installer asks whether Ferry should show one folder (`/srv/ferry`, the safe default) or your **whole server** (`/`), like aaPanel's file manager. With the whole server, admins can open and edit any file, including system files in `/etc`, and new files take the owner of the folder they're created in (for example `www-data` in `/var/www`). The terminal still runs as the limited `ferry` user either way. To switch later, re-run the installer with `--whole-server` or `--one-folder`.

<details>
<summary><b>Keep it private instead</b></summary>

`sudo bash install.sh --local` makes Ferry listen on the server only. You then reach it through an SSH tunnel (`ssh -L 8080:127.0.0.1:8080 you@your-server`, then open http://localhost:8080), or through your own reverse proxy. [docs/REVERSE_PROXY.md](docs/REVERSE_PROXY.md) has ready-to-paste configs for Nginx, Caddy and Cloudflare Tunnel.

To switch an existing install, re-run the installer with `--public` or `--local`.
</details>

<details>
<summary><b>Run it with Docker instead</b></summary>

```bash
mkdir -p data files && sudo chown -R 10001:10001 data files
docker compose up -d
docker compose exec -it ferry ferry user add admin --admin
```

Ferry then manages whatever is in `./files`. Inside a container, the terminal only sees the container and the folders you mounted. [docker-compose.yml](docker-compose.yml) explains the volumes.
</details>

<details>
<summary><b>Install a binary you already have, or set it up by hand</b></summary>

`sudo bash install.sh --binary ./ferry` installs a local binary instead of downloading one. Keep `ferry.service` and `ferry.env.example` from the `deploy/` folder next to the installer. To set everything up without the script, follow [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md), which also lists every installer option.
</details>

### Updating

Run the installer again. Before it changes anything, it backs up your database and keeps the old binary as `ferry.prev`, so you can roll back. [docs/UPGRADING.md](docs/UPGRADING.md) walks through upgrades, rollbacks, backups and restores.

## Security

Ferry can read and change files on your server, so treat access to it like SSH access.

> [!WARNING]
> **The terminal is a real shell.** Anyone who can open a terminal in Ferry can do anything the `ferry` system user can do, including outside the folder you gave Ferry. Only give terminal access to people you'd give an SSH login. You can turn it off for everyone with `FERRY_TERMINAL=false`, or per account with `ferry user add --no-terminal`.

How Ferry protects you:

- **Folders:** the server checks every file operation. Accounts can't get out of their folder, whether by `../` tricks or by symlinks.
- **Sign-in:** passwords are hashed with Argon2id. Ferry locks out repeated wrong passwords and 2FA codes, and two-factor sign-in is available.
- **Privileges:** Ferry runs as its own unprivileged user. It never runs as root and never uses sudo.
- **Archives and previews:** Ferry rejects ZIP files that try to write outside their folder, and archive bombs too. It shows HTML files as text and never runs them in your browser.
- **Network:** Ferry listens on localhost until you decide otherwise. If you open it up, use HTTPS.

[SECURITY.md](SECURITY.md) has the full threat model, a hardening checklist, and how to report a vulnerability.

## Configuration

Ferry reads environment variables, usually from `/etc/ferry/ferry.env`. These are the ones people change most:

| Variable | Default | What it does |
|---|---|---|
| `FERRY_ADDR` | `0.0.0.0:<port>` from the installer | Address and port to listen on |
| `FERRY_TLS` | `auto` | `auto` uses HTTPS on public addresses and plain HTTP on localhost; `off` and `self-signed` force it |
| `FERRY_ROOT` | `/srv/ferry` | The folder Ferry shows as `/` |
| `FERRY_TERMINAL` | `true` | Turns the terminal on or off for everyone |
| `FERRY_UPLOAD_MAX_BYTES` | `10G` | Largest file you can upload |
| `FERRY_ORIGINS` | none | Your public URL, when Ferry runs behind a reverse proxy |

[docs/CONFIGURATION.md](docs/CONFIGURATION.md) lists every option, and the `ferry` command for adding users, resetting passwords and making backups.

## More screenshots

| | |
|---|---|
| ![The editor with an nginx config open](docs/screenshots/editor.png) | ![Dark mode](docs/screenshots/desktop-dark.png) |
| ![Grid view with image thumbnails](docs/screenshots/files-grid.png) | ![The sign-in screen](docs/screenshots/login.png) |

<p>
  <img src="docs/screenshots/mobile-files.png" width="240" alt="Files on a phone">
  &nbsp;
  <img src="docs/screenshots/mobile-terminal.png" width="240" alt="The terminal on a phone, with the extra row of keys">
</p>

## Development

You need Go 1.26+ and Node.js 20+.

```bash
git clone https://github.com/jsxcultivator/ferry.git
cd ferry
make dev    # starts the Go backend and the frontend dev server together
make test   # runs the Go and frontend tests
```

The backend is Go, in `cmd/` and `internal/`. The frontend is React and TypeScript, in `web/`. Release builds compile the frontend into the Go binary. Some backend tests, such as the terminal and file-ownership tests, need Linux. [CONTRIBUTING.md](CONTRIBUTING.md) covers the layout, coding standards and how releases work.

## Documentation

| Read this | When you want to |
|---|---|
| [DEPLOYMENT.md](docs/DEPLOYMENT.md) | Install by hand, change ports and firewalls, or choose how much of the disk Ferry can reach |
| [REVERSE_PROXY.md](docs/REVERSE_PROXY.md) | Put Ferry behind Nginx, Caddy or Cloudflare Tunnel with HTTPS |
| [UPGRADING.md](docs/UPGRADING.md) | Update, roll back, back up or restore |
| [CONFIGURATION.md](docs/CONFIGURATION.md) | Look up every setting and command |
| [SECURITY.md](SECURITY.md) | Understand the risks, harden your setup, or report a problem |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | See how Ferry is built |
| [API.md](docs/API.md) | Talk to Ferry's HTTP API |
| [BENCHMARKS.md](docs/BENCHMARKS.md) | Check speed and memory use |
| [DESIGN.md](docs/DESIGN.md) | Read about the interface's design system |

## Contributing

Bug reports, ideas and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first. If you find a security problem, report it privately as described in [SECURITY.md](SECURITY.md), not in a public issue.

## License

[MIT](LICENSE). Ferry ships the [Allo](https://allo.joshpuckett.me) and [JetBrains Mono](https://www.jetbrains.com/lp/mono/) fonts, both under the SIL Open Font License. The logo and banners are in [docs/brand](docs/brand).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/mark-white.png">
    <img src="docs/brand/mark.png" width="36" alt="">
  </picture>
</p>
