#!/usr/bin/env bash
# Ferry installer: installs/upgrades Ferry as a systemd service on a Debian-
# or Ubuntu-family host. Safe to read top-to-bottom before running; every
# privileged step prints what it's about to do first.
#
#   curl -fsSL https://raw.githubusercontent.com/jsxcultivator/ferry/main/deploy/install.sh -o install.sh
#   less install.sh
#   sudo bash install.sh
#
# Flags:
#   --version vX.Y.Z     Install this release (default: latest GitHub release)
#   --binary PATH         Use a local binary instead of downloading one
#                         (skips the GitHub download+checksum step entirely;
#                         for offline installs and testing)
#   --port PORT           FERRY_ADDR port. Default: 8080 if it is free,
#                         otherwise a random free port (printed at the end).
#                         On an upgrade, moves an existing install to PORT.
#   --addr ADDR           Full FERRY_ADDR, overrides --port/--public/--local
#   --public              Reachable from the internet at https://<server-ip>:<port>
#                         (the default for new installs). Opens the port in
#                         ufw/firewalld if one is active.
#   --local               Listen on 127.0.0.1 only (reach it by SSH tunnel or
#                         through your own reverse proxy)
#   --whole-server        Show the whole server (/) like aaPanel: admins can
#                         read and change any file, including system files.
#                         The terminal still runs as the limited ferry user.
#   --one-folder          Show only one folder (--root, default /srv/ferry).
#                         This is the default for new installs.
#   --root DIR            FERRY_ROOT, the files Ferry manages (default /srv/ferry)
#   --admin NAME          Admin username to create (default: prompt)
#   --no-terminal         Set FERRY_TERMINAL=false
#   --yes                 Non-interactive. Admin password is generated and
#                         printed once at the end, unless FERRY_ADMIN_PASSWORD
#                         is set in the environment.
#   --uninstall           Remove the service and binary. Data (FERRY_DATA_DIR,
#                         FERRY_ROOT) is kept unless --purge is also given.
#   --purge               With --uninstall, also remove data and config.
#   -h, --help            Show this help and exit
#
# Hidden/dev env var (not shown by --help, not for production use):
#   FERRY_RELEASE_BASE_URL   Overrides the GitHub releases download base URL
#                            (https://github.com/<repo>/releases/download/<tag>)
#                            with this value, e.g. a local `python3 -m
#                            http.server` serving a fake release directory.
#                            Requires --version (there's no release index to
#                            query at an arbitrary URL). Lets the download +
#                            SHA256SUMS checksum-verify path be exercised
#                            end-to-end before any real GitHub release exists.
set -euo pipefail

# ---------------------------------------------------------------------------
# Defaults / flag parsing
# ---------------------------------------------------------------------------

REPO="jsxcultivator/ferry"
VERSION=""
LOCAL_BINARY=""
PORT=""
ADDR=""
FERRY_ROOT_DIR="/srv/ferry"
ADMIN_NAME=""
NO_TERMINAL="false"
EXPOSURE=""   # public | local | "" (= default / keep existing)
SCOPE=""      # whole | folder | "" (= ask once / keep existing)
ASSUME_YES="false"
UNINSTALL="false"
PURGE="false"
GENERATED_PASSWORD=""

BIN_PATH="/usr/local/bin/ferry"
ETC_DIR="/etc/ferry"
ENV_FILE="$ETC_DIR/ferry.env"
DATA_DIR="/var/lib/ferry"
SERVICE_FILE="/etc/systemd/system/ferry.service"
SVC_USER="ferry"
SVC_GROUP="ferry"

usage() { sed -n '2,38p' "$0" | sed 's/^# \{0,1\}//'; }

while [ $# -gt 0 ]; do
  case "$1" in
    --version) VERSION="$2"; shift 2 ;;
    --binary) LOCAL_BINARY="$2"; shift 2 ;;
    --port) PORT="$2"; shift 2 ;;
    --addr) ADDR="$2"; ADDR_FROM_FLAG="true"; shift 2 ;;
    --public) EXPOSURE="public"; shift ;;
    --local) EXPOSURE="local"; shift ;;
    --whole-server) SCOPE="whole"; shift ;;
    --one-folder) SCOPE="folder"; shift ;;
    --root) FERRY_ROOT_DIR="$2"; shift 2 ;;
    --admin) ADMIN_NAME="$2"; shift 2 ;;
    --no-terminal) NO_TERMINAL="true"; shift ;;
    --yes) ASSUME_YES="true"; shift ;;
    --uninstall) UNINSTALL="true"; shift ;;
    --purge) PURGE="true"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage; exit 1 ;;
  esac
done


log()  { printf '==> %s\n' "$*"; }
step() { printf '\n--> [privileged] %s\n' "$*"; }
die()  { printf 'error: %s\n' "$*" >&2; exit 1; }

if [ "$(id -u)" -ne 0 ]; then
  die "this installer needs root (it creates a system user, writes to /etc and /usr/local, and manages systemd). Re-run with sudo."
fi

# ---------------------------------------------------------------------------
# Uninstall path
# ---------------------------------------------------------------------------

# Firewall: only ufw and firewalld are touched, only when active, and only
# for Ferry's own port.
firewall_open() { # firewall_open PORT
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q '^Status: active'; then
    step "allowing port $1/tcp in ufw"
    ufw allow "$1/tcp" comment 'Ferry' >/dev/null
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    step "allowing port $1/tcp in firewalld"
    firewall-cmd --quiet --permanent --add-port="$1/tcp" && firewall-cmd --quiet --reload
  fi
}
firewall_close() { # firewall_close PORT
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q '^Status: active'; then
    ufw delete allow "$1/tcp" >/dev/null 2>&1 || true
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --quiet --permanent --remove-port="$1/tcp" 2>/dev/null && firewall-cmd --quiet --reload || true
  fi
}
is_loopback_addr() { case "${1%:*}" in 127.*|localhost|'[::1]') return 0 ;; esac; return 1; }

if [ "$UNINSTALL" = "true" ]; then
  log "Uninstalling Ferry"
  if [ -f "$ENV_FILE" ]; then
    OLD_ADDR="$(sed -n 's/^[[:space:]]*FERRY_ADDR=//p' "$ENV_FILE" | tail -n1 | tr -d "\"' ")"
    if [ -n "$OLD_ADDR" ] && ! is_loopback_addr "$OLD_ADDR"; then
      step "removing the firewall rule for port ${OLD_ADDR##*:}"
      firewall_close "${OLD_ADDR##*:}"
    fi
  fi
  if systemctl list-unit-files ferry.service >/dev/null 2>&1; then
    step "stopping and disabling ferry.service"
    systemctl disable --now ferry.service || true
  fi
  step "removing $SERVICE_FILE"
  rm -f "$SERVICE_FILE"
  rm -f /etc/systemd/system/ferry.service.d/whole-server.conf
  rmdir /etc/systemd/system/ferry.service.d 2>/dev/null || true
  systemctl daemon-reload || true
  step "removing $BIN_PATH and $BIN_PATH.prev"
  rm -f "$BIN_PATH" "${BIN_PATH}.prev"
  if [ "$PURGE" = "true" ]; then
    step "purging $ETC_DIR and $DATA_DIR (config + data)"
    rm -rf "$ETC_DIR" "$DATA_DIR"
    log "Note: FERRY_ROOT (your managed files) is never touched by --purge. Remove it yourself if desired."
  else
    log "Kept $ETC_DIR and $DATA_DIR. Re-run with --purge to remove them too."
  fi
  log "Ferry uninstalled."
  exit 0
fi

# ---------------------------------------------------------------------------
# 1. Detect OS and architecture
# ---------------------------------------------------------------------------

log "Detecting OS"
[ -r /etc/os-release ] || die "/etc/os-release not found; this installer supports systemd-based Linux distros only."
# Deliberately NOT `. /etc/os-release` into the current shell: os-release
# defines its own VERSION= (e.g. "24.04.5 LTS (Noble Numbat)") and PRETTY_NAME,
# which would silently clobber this script's --version flag value (also
# named VERSION) the moment it's sourced. Read each field in its own
# subshell instead so nothing leaks into our namespace.
# shellcheck source=/dev/null
OS_ID="$(. /etc/os-release && echo "${ID:-unknown}")"
OS_VERSION="$(. /etc/os-release && echo "${VERSION_ID:-0}")"
OS_PRETTY="$(. /etc/os-release && echo "${PRETTY_NAME:-$OS_ID $OS_VERSION}")"
log "Detected: $OS_PRETTY"

case "$OS_ID" in
  ubuntu)
    awk_major="${OS_VERSION%%.*}"
    if [ "${awk_major:-0}" -lt 22 ] 2>/dev/null; then
      log "WARNING: Ferry targets Ubuntu 22.04+; $OS_PRETTY is older and untested. Continuing anyway."
    fi
    ;;
  debian)
    if [ "${OS_VERSION%%.*}" -lt 12 ] 2>/dev/null; then
      log "WARNING: Ferry targets Debian 12+; $OS_PRETTY is older and untested. Continuing anyway."
    fi
    ;;
  *)
    log "WARNING: untested distro ($OS_ID). Continuing because systemd is present; expect rough edges."
    ;;
esac

command -v systemctl >/dev/null 2>&1 || die "systemd (systemctl) not found. Ferry's installer only supports systemd hosts."

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64) ARCH="amd64" ;;
  aarch64) ARCH="arm64" ;;
  *) die "unsupported architecture: $ARCH_RAW (Ferry ships amd64 and arm64 builds)" ;;
esac
log "Architecture: $ARCH_RAW -> $ARCH"

# ---------------------------------------------------------------------------
# 2. Check dependencies
# ---------------------------------------------------------------------------

log "Checking dependencies"
MISSING=""
for cmd in tar sha256sum systemctl useradd; do
  command -v "$cmd" >/dev/null 2>&1 || MISSING="$MISSING $cmd"
done
if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
  MISSING="$MISSING curl-or-wget"
fi
[ -z "$MISSING" ] || die "missing required tools:$MISSING. Install them (e.g. 'apt-get install -y curl tar coreutils passwd') and re-run."

# Choose the listen address.
#  - --port/--addr given: use it (also on an upgrade, where ferry.env is then
#    updated), and stop if another program holds it.
#  - Upgrade without flags: keep FERRY_ADDR from ferry.env, unless another
#    program has taken that port since; then move Ferry to a free port.
#  - First install without flags: 8080 if free, otherwise a random free port.
# A busy port never ends in a failed healthcheck.
port_in_use() { # port_in_use PORT -> 0 if something listens on it
  if command -v ss >/dev/null 2>&1; then
    [ -n "$(ss -ltnH "sport = :$1" 2>/dev/null | head -n1)" ]
  else
    (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null
  fi
}
port_holder() { # best-effort name of the process listening on PORT
  command -v ss >/dev/null 2>&1 || return 0
  ss -ltnpH "sport = :$1" 2>/dev/null | head -n1 | sed -n 's/.*users:(("\([^"]*\)".*/\1/p'
}
port_taken_by_other() { # 0 if PORT is held by something that isn't Ferry
  port_in_use "$1" || return 1
  if command -v ss >/dev/null 2>&1; then
    [ "$(port_holder "$1")" != "ferry" ]
  else
    ! systemctl is-active --quiet ferry.service 2>/dev/null
  fi
}
random_free_port() {
  # 20000-32767 sits below the kernel's default ephemeral range
  # (32768-60999), so outgoing connections won't grab it later.
  local candidate
  for _ in $(seq 1 50); do
    candidate=$(( 20000 + RANDOM % 12768 ))
    if ! port_in_use "$candidate"; then echo "$candidate"; return 0; fi
  done
  return 1
}
addr_port() { printf '%s' "${1##*:}"; }
addr_host() { printf '%s' "${1%:*}"; }

ADDR_CHANGED="false"   # true -> rewrite FERRY_ADDR in an existing ferry.env
OLD_ADDR=""
[ -f "$ENV_FILE" ] && OLD_ADDR="$(sed -n 's/^[[:space:]]*FERRY_ADDR=//p' "$ENV_FILE" | tail -n1 | tr -d "\"' ")"

# An existing install that only listens on localhost: offer to open it up.
if [ -f "$ENV_FILE" ] && [ -z "$EXPOSURE" ] && [ -z "$ADDR" ] && is_loopback_addr "${OLD_ADDR:-127.0.0.1:8080}"; then
  if [ "$ASSUME_YES" != "true" ] && [ -t 0 ]; then
    printf 'Ferry currently only listens on this server (%s).\nMake it reachable from the internet over HTTPS at the server'"'"'s IP? [Y/n] ' "${OLD_ADDR:-127.0.0.1:8080}"
    read -r REPLY_PUBLIC || REPLY_PUBLIC=""
    case "$REPLY_PUBLIC" in [nN]*) EXPOSURE="local" ;; *) EXPOSURE="public" ;; esac
  fi
fi
# Whole server or one folder? Asked once; the answer is stored in ferry.env.
if [ -z "$SCOPE" ] && [ "$ASSUME_YES" != "true" ] && [ -t 0 ]; then
  if [ ! -f "$ENV_FILE" ] || ! grep -q '^[[:space:]]*FERRY_WHOLE_SERVER=' "$ENV_FILE"; then
    echo
    echo "Ferry can show one folder ($FERRY_ROOT_DIR) or your whole server (/), like aaPanel."
    echo "With the whole server, Ferry's admins can read and change ANY file, including"
    echo "system files such as /etc. The terminal still runs as the limited 'ferry' user."
    printf 'Show the whole server? [y/N] '
    read -r REPLY_SCOPE || REPLY_SCOPE=""
    case "$REPLY_SCOPE" in [yY]*) SCOPE="whole" ;; *) SCOPE="folder" ;; esac
  fi
fi

case "$EXPOSURE" in
  public) BIND_HOST="0.0.0.0" ;;
  local) BIND_HOST="127.0.0.1" ;;
  *) if [ -f "$ENV_FILE" ]; then BIND_HOST="$(addr_host "${OLD_ADDR:-127.0.0.1:8080}")"; else BIND_HOST="0.0.0.0"; fi ;;
esac

if [ -n "$EXPOSURE" ] && [ -z "$ADDR" ] && [ -z "$PORT" ] && [ -f "$ENV_FILE" ]; then
  # Only the host changes; keep the port.
  PORT="$(addr_port "${OLD_ADDR:-127.0.0.1:8080}")"
fi
if [ -n "$ADDR" ] || [ -n "$PORT" ]; then
  [ -n "$ADDR" ] || ADDR="${BIND_HOST}:${PORT}"

  LISTEN_PORT="$(addr_port "$ADDR")"
  case "$LISTEN_PORT" in ''|*[!0-9]*) die "invalid port in '$ADDR'" ;; esac
  if port_taken_by_other "$LISTEN_PORT"; then
    HOLDER_NAME="$(port_holder "$LISTEN_PORT")"
    die "port $LISTEN_PORT is already in use${HOLDER_NAME:+ by '$HOLDER_NAME'}. Pick another --port, or leave it out and the installer will choose a free one."
  fi
  [ -f "$ENV_FILE" ] && [ "$ADDR" != "$OLD_ADDR" ] && ADDR_CHANGED="true"
elif [ -f "$ENV_FILE" ]; then
  CONFIGURED_ADDR="$(sed -n 's/^[[:space:]]*FERRY_ADDR=//p' "$ENV_FILE" | tail -n1 | tr -d "\"' ")"
  ADDR="${CONFIGURED_ADDR:-127.0.0.1:8080}"
  LISTEN_PORT="$(addr_port "$ADDR")"
  if port_taken_by_other "$LISTEN_PORT"; then
    HOLDER_NAME="$(port_holder "$LISTEN_PORT")"
    NEW_PORT="$(random_free_port)" || die "port $LISTEN_PORT is taken${HOLDER_NAME:+ by '$HOLDER_NAME'} and no free port was found. Re-run with --port PORT."
    ADDR="$(addr_host "$ADDR"):${NEW_PORT}"
    ADDR_CHANGED="true"
    log "Port $LISTEN_PORT is in use${HOLDER_NAME:+ by '$HOLDER_NAME'}, so Ferry will move to port $NEW_PORT"
  fi
else
  if ! port_in_use 8080; then
    PORT=8080
  else
    HOLDER_NAME="$(port_holder 8080)"
    PORT="$(random_free_port)" || die "port 8080 is in use and no free port was found. Re-run with --port PORT."
    log "Port 8080 is in use${HOLDER_NAME:+ by '$HOLDER_NAME'}, so Ferry will use port $PORT instead"
  fi
  ADDR="${BIND_HOST}:${PORT}"
fi

fetch() { # fetch URL DEST
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2"
  else
    wget -q "$1" -O "$2"
  fi
}

# ---------------------------------------------------------------------------
# 3. Obtain the binary: local --binary, or download + verify a release
# ---------------------------------------------------------------------------

WORKDIR="$(mktemp -d /tmp/ferry-install.XXXXXX)"
trap 'rm -rf "$WORKDIR"' EXIT

NEW_BIN=""
NEW_VERSION=""

if [ -n "$LOCAL_BINARY" ]; then
  [ -f "$LOCAL_BINARY" ] || die "--binary $LOCAL_BINARY not found"
  log "Using local binary: $LOCAL_BINARY (skipping GitHub download)"
  cp "$LOCAL_BINARY" "$WORKDIR/ferry"
  chmod +x "$WORKDIR/ferry"
  NEW_BIN="$WORKDIR/ferry"
  NEW_VERSION="$("$NEW_BIN" version 2>/dev/null || echo "local")"
else
  # FERRY_RELEASE_BASE_URL is an undocumented-in-usage, dev-only override:
  # when set, it replaces https://github.com/${REPO}/releases/download as
  # the base for the tarball + SHA256SUMS fetch (version resolution still
  # needs --version, since there's no api.github.com equivalent to query).
  # Used for testing the download+checksum-verify path against a local
  # HTTP server before a real GitHub release exists; see docs/DEPLOYMENT.md.
  if [ -z "$VERSION" ]; then
    if [ -n "${FERRY_RELEASE_BASE_URL:-}" ]; then
      die "FERRY_RELEASE_BASE_URL requires --version (no release index to query there)"
    fi
    log "Resolving latest release from GitHub"
    API_URL="https://api.github.com/repos/${REPO}/releases/latest"
    fetch "$API_URL" "$WORKDIR/latest.json"
    VERSION="$(grep -m1 '"tag_name"' "$WORKDIR/latest.json" | sed -E 's/.*"tag_name": *"([^"]+)".*/\1/')"
    [ -n "$VERSION" ] || die "could not determine latest release tag from GitHub API"
  fi
  log "Installing version $VERSION"

  TARBALL="ferry_${VERSION#v}_linux_${ARCH}.tar.gz"
  if [ -n "${FERRY_RELEASE_BASE_URL:-}" ]; then
    BASE_URL="${FERRY_RELEASE_BASE_URL%/}"
    log "FERRY_RELEASE_BASE_URL set — downloading from $BASE_URL instead of GitHub (dev/test only)"
  else
    BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
  fi
  log "Downloading $TARBALL and SHA256SUMS"
  fetch "$BASE_URL/$TARBALL" "$WORKDIR/$TARBALL"
  fetch "$BASE_URL/SHA256SUMS" "$WORKDIR/SHA256SUMS"

  log "Verifying checksum"
  (
    cd "$WORKDIR"
    # grep exits 1 on no match; under `set -e` that would abort this
    # subshell on the spot and skip both the plain-grep fallback and the
    # die() below, so the installer would exit 1 with no message at all.
    # `|| true` keeps control flowing into the explicit checks that do
    # report a real error.
    EXPECTED="$(grep "  ${TARBALL}\$\|\\*${TARBALL}\$\|^$TARBALL\$" SHA256SUMS | awk '{print $1}' | head -n1 || true)"
    [ -n "$EXPECTED" ] || EXPECTED="$(grep "$TARBALL" SHA256SUMS | awk '{print $1}' | head -n1 || true)"
    [ -n "$EXPECTED" ] || die "no checksum entry for $TARBALL in SHA256SUMS"
    ACTUAL="$(sha256sum "$TARBALL" | awk '{print $1}')"
    [ "$EXPECTED" = "$ACTUAL" ] || die "checksum mismatch for $TARBALL: expected $EXPECTED, got $ACTUAL. Aborting — do not install."
  )
  log "Checksum OK"

  tar -xzf "$WORKDIR/$TARBALL" -C "$WORKDIR"
  NEW_BIN="$WORKDIR/ferry"
  NEW_VERSION="$VERSION"
  [ -f "$WORKDIR/deploy/ferry.service" ] && cp "$WORKDIR/deploy/ferry.service" "$WORKDIR/ferry.service.release"
  [ -f "$WORKDIR/deploy/ferry.env.example" ] && cp "$WORKDIR/deploy/ferry.env.example" "$WORKDIR/ferry.env.example.release"
fi

[ -x "$NEW_BIN" ] || die "resolved binary is not executable: $NEW_BIN"

# ---------------------------------------------------------------------------
# 4. Create the system user
# ---------------------------------------------------------------------------

if id "$SVC_USER" >/dev/null 2>&1; then
  log "System user '$SVC_USER' already exists"
else
  step "creating system user '$SVC_USER' (home=/var/lib/ferry, shell=nologin)"
  # The login shell is irrelevant to the terminal feature: Ferry's terminal
  # endpoint execs FERRY_TERMINAL_SHELL directly via the pty library, it
  # never does `su ferry` or logs in as ferry. nologin only blocks
  # *interactive logins as the ferry account* (ssh, su, login), which is
  # exactly what we want.
  useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin --create-home "$SVC_USER" \
    || useradd --system --home-dir "$DATA_DIR" --shell /sbin/nologin --create-home "$SVC_USER"
fi

# ---------------------------------------------------------------------------
# 5. Create directories
# ---------------------------------------------------------------------------

step "creating $ETC_DIR (0750 root:$SVC_GROUP)"
mkdir -p "$ETC_DIR"
chown root:"$SVC_GROUP" "$ETC_DIR"
chmod 0750 "$ETC_DIR"

step "creating $DATA_DIR (0700 $SVC_USER)"
mkdir -p "$DATA_DIR"
chown "$SVC_USER":"$SVC_GROUP" "$DATA_DIR"
chmod 0700 "$DATA_DIR"

if [ -d "$FERRY_ROOT_DIR" ]; then
  log "FERRY_ROOT $FERRY_ROOT_DIR already exists — leaving ownership as-is. If Ferry can't write to it, fix ownership/ACLs yourself (see docs/DEPLOYMENT.md)."
else
  step "creating FERRY_ROOT $FERRY_ROOT_DIR, owned by $SVC_USER (newly created, so safe to own)"
  mkdir -p "$FERRY_ROOT_DIR"
  chown "$SVC_USER":"$SVC_GROUP" "$FERRY_ROOT_DIR"
  chmod 0750 "$FERRY_ROOT_DIR"
fi

mkdir -p /opt/ferry/bin  # reserved for future use; the binary itself lives in $BIN_PATH

# Ferry serves HTTPS on public addresses from 0.2.0 on. An older binary
# would serve plain HTTP there, so keep it on localhost instead.
if ! is_loopback_addr "$ADDR"; then
  BIN_VER="$("$NEW_BIN" version 2>/dev/null | head -n1 | sed 's/^v//')"
  case "$BIN_VER" in
    0.0.*|0.1.*)
      log "WARNING: Ferry $BIN_VER can't serve HTTPS on its own (that needs 0.2.0 or newer), so it stays on localhost."
      ADDR="127.0.0.1:$(addr_port "$ADDR")"
      [ -f "$ENV_FILE" ] && [ "$ADDR" != "$OLD_ADDR" ] && ADDR_CHANGED="true"
      [ -f "$ENV_FILE" ] && [ "$ADDR" = "$OLD_ADDR" ] && ADDR_CHANGED="false"
      ;;
  esac
fi

# ---------------------------------------------------------------------------
# 6. Install the binary (upgrade-aware: back up the previous one)
# ---------------------------------------------------------------------------

UPGRADE="false"
if [ -x "$BIN_PATH" ]; then
  UPGRADE="true"
  OLD_VERSION="$("$BIN_PATH" version 2>/dev/null || echo unknown)"
  log "Existing install found (version $OLD_VERSION) — this run is an upgrade to $NEW_VERSION"

  if [ -f "$ENV_FILE" ] && systemctl is-active --quiet ferry.service 2>/dev/null; then
    step "backing up the current database before swapping the binary"
    BACKUP_PATH="$DATA_DIR/ferry.pre-upgrade-$(date +%Y%m%d%H%M%S).db"
    if sudo -u "$SVC_USER" "$BIN_PATH" backup "$BACKUP_PATH" --config "$ENV_FILE"; then
      log "Backup written to $BACKUP_PATH"
    else
      log "WARNING: pre-upgrade backup failed; continuing anyway (old binary may already be broken)"
    fi
  fi

  step "saving current binary to ${BIN_PATH}.prev for rollback"
  cp -f "$BIN_PATH" "${BIN_PATH}.prev"
fi

step "installing new binary to $BIN_PATH"
install -m 0755 -o root -g root "$NEW_BIN" "$BIN_PATH"

# ---------------------------------------------------------------------------
# 7. Write /etc/ferry/ferry.env (first install only — never clobber on upgrade)
# ---------------------------------------------------------------------------

if [ -f "$ENV_FILE" ] && [ "$ADDR_CHANGED" = "true" ]; then
  step "updating FERRY_ADDR=$ADDR in $ENV_FILE (old copy saved as ${ENV_FILE}.bak)"
  cp -p "$ENV_FILE" "${ENV_FILE}.bak"
  if grep -q '^[[:space:]]*FERRY_ADDR=' "$ENV_FILE"; then
    sed -i "s|^[[:space:]]*FERRY_ADDR=.*|FERRY_ADDR=$ADDR|" "$ENV_FILE"
  else
    echo "FERRY_ADDR=$ADDR" >> "$ENV_FILE"
  fi
  log "Everything else in $ENV_FILE is unchanged"
elif [ -f "$ENV_FILE" ]; then
  log "$ENV_FILE already exists — leaving your configuration untouched"
else
  step "writing $ENV_FILE (0640 root:$SVC_GROUP)"
  {
    echo "# Generated by install.sh on $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "# Full reference: docs/CONFIGURATION.md"
    echo "FERRY_ADDR=$ADDR"
    echo "FERRY_DATA_DIR=$DATA_DIR"
    echo "FERRY_ROOT=$FERRY_ROOT_DIR"
    if [ "$NO_TERMINAL" = "true" ]; then
      echo "FERRY_TERMINAL=false"
    fi
  } > "$ENV_FILE"
  chown root:"$SVC_GROUP" "$ENV_FILE"
  chmod 0640 "$ENV_FILE"
fi

# ---------------------------------------------------------------------------
# 8. Create the admin user (first install only)
# ---------------------------------------------------------------------------

if [ "$UPGRADE" = "false" ]; then
  if [ -z "$ADMIN_NAME" ]; then
    if [ "$ASSUME_YES" = "true" ]; then
      ADMIN_NAME="admin"
    else
      printf "Admin username [admin]: "
      read -r ADMIN_NAME
      [ -n "$ADMIN_NAME" ] || ADMIN_NAME="admin"
    fi
  fi

  GENERATED_PASSWORD=""
  if [ "$ASSUME_YES" = "true" ]; then
    if [ -n "${FERRY_ADMIN_PASSWORD:-}" ]; then
      ADMIN_PASSWORD="$FERRY_ADMIN_PASSWORD"
    else
      # set +o pipefail inside the subshell: `tr` legitimately gets SIGPIPE
      # (exit 141) once `head` has read enough bytes and closes its end;
      # that's expected, not a failure, and would otherwise abort the
      # script under `set -o pipefail`.
      ADMIN_PASSWORD="$(set +o pipefail; tr -dc 'A-HJ-NP-Za-km-z2-9' </dev/urandom | head -c 20)"
      GENERATED_PASSWORD="$ADMIN_PASSWORD"
    fi
  else
    while true; do
      printf "Password for admin user '%s': " "$ADMIN_NAME"
      read -rs ADMIN_PASSWORD; echo
      printf "Confirm password: "
      read -rs ADMIN_PASSWORD2; echo
      [ "$ADMIN_PASSWORD" = "$ADMIN_PASSWORD2" ] && [ -n "$ADMIN_PASSWORD" ] && break
      echo "Passwords did not match or were empty, try again." >&2
    done
  fi

  step "creating admin user '$ADMIN_NAME' (runs as $SVC_USER against $ENV_FILE)"
  printf '%s' "$ADMIN_PASSWORD" | sudo -u "$SVC_USER" "$BIN_PATH" user add "$ADMIN_NAME" --admin --password-stdin --config "$ENV_FILE"
  unset ADMIN_PASSWORD ADMIN_PASSWORD2
else
  log "Upgrade run: skipping admin user creation (existing users are untouched)"
fi

# ---------------------------------------------------------------------------
# 8b. What Ferry shows: one folder, or the whole server
# ---------------------------------------------------------------------------

DROPIN_DIR="/etc/systemd/system/ferry.service.d"
DROPIN="$DROPIN_DIR/whole-server.conf"
env_get() { sed -n "s/^[[:space:]]*$1=//p" "$ENV_FILE" | tail -n1 | tr -d "\"' "; }
env_set() {
  [ -f "${ENV_FILE}.bak" ] || cp -p "$ENV_FILE" "${ENV_FILE}.bak"
  if grep -q "^[[:space:]]*$1=" "$ENV_FILE"; then
    sed -i "s|^[[:space:]]*$1=.*|$1=$2|" "$ENV_FILE"
  else
    echo "$1=$2" >> "$ENV_FILE"
  fi
}

if [ "$SCOPE" = "whole" ]; then
  BIN_VER="$("$BIN_PATH" version 2>/dev/null | head -n1 | sed 's/^v//')"
  case "$BIN_VER" in
    0.0.*|0.1.*|0.2.*)
      log "WARNING: whole-server mode needs Ferry 0.3.0 or newer (this is $BIN_VER). Keeping one folder."
      SCOPE=""
      ;;
  esac
fi
if [ "$SCOPE" = "whole" ]; then
  step "giving Ferry the whole server: FERRY_ROOT=/ and $DROPIN"
  mkdir -p "$DROPIN_DIR"
  cat > "$DROPIN" <<'EOF'
# Written by install.sh --whole-server. Ferry shows the whole filesystem
# (FERRY_ROOT=/) and may read and change any file, like a hosting panel's
# file manager. These capabilities belong to the Ferry process only: it
# clears its ambient set at startup, so terminal shells run as the plain,
# unprivileged 'ferry' user. Return to one folder with:
#   sudo bash install.sh --one-folder
[Service]
CapabilityBoundingSet=CAP_NET_BIND_SERVICE CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_CHOWN
AmbientCapabilities=CAP_NET_BIND_SERVICE CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_CHOWN
# The default unit makes /usr, /boot and /etc read-only and gives Ferry a
# private /tmp. A whole-server file manager needs the real ones.
ProtectSystem=no
PrivateTmp=no
EOF
  chmod 0644 "$DROPIN"
  CUR_ROOT="$(env_get FERRY_ROOT)"
  if [ -n "$CUR_ROOT" ] && [ "$CUR_ROOT" != "/" ]; then
    env_set FERRY_FOLDER_ROOT "$CUR_ROOT"
  fi
  env_set FERRY_ROOT /
  env_set FERRY_WHOLE_SERVER true
elif [ "$SCOPE" = "folder" ]; then
  if [ -f "$DROPIN" ]; then
    step "removing $DROPIN (back to one folder)"
    rm -f "$DROPIN"
    rmdir "$DROPIN_DIR" 2>/dev/null || true
  fi
  if [ "$(env_get FERRY_ROOT)" = "/" ]; then
    BACK="$(env_get FERRY_FOLDER_ROOT)"
    env_set FERRY_ROOT "${BACK:-$FERRY_ROOT_DIR}"
  fi
  env_set FERRY_WHOLE_SERVER false
fi
SHOWN_ROOT="$(env_get FERRY_ROOT)"

if ! is_loopback_addr "$ADDR"; then
  firewall_open "$(addr_port "$ADDR")"
fi
if [ -n "$OLD_ADDR" ] && ! is_loopback_addr "$OLD_ADDR" && [ "$(addr_port "$OLD_ADDR")" != "$(addr_port "$ADDR")" ]; then
  step "removing the old firewall rule for port $(addr_port "$OLD_ADDR")"
  firewall_close "$(addr_port "$OLD_ADDR")"
fi

# ---------------------------------------------------------------------------
# 9. Install the systemd unit and (re)start
# ---------------------------------------------------------------------------

step "installing $SERVICE_FILE"
SERVICE_SRC=""
for candidate in "$WORKDIR/deploy/ferry.service" "$(dirname "$0")/ferry.service" "$(dirname "$0")/deploy/ferry.service"; do
  [ -f "$candidate" ] && SERVICE_SRC="$candidate" && break
done
if [ -n "$SERVICE_SRC" ]; then
  install -m 0644 -o root -g root "$SERVICE_SRC" "$SERVICE_FILE"
else
  die "could not locate ferry.service (expected next to install.sh, or inside the downloaded release tarball)"
fi

step "systemctl daemon-reload"
systemctl daemon-reload

if [ "$UPGRADE" = "true" ]; then
  step "restarting ferry.service (upgrade)"
  systemctl restart ferry.service
else
  step "enabling and starting ferry.service"
  systemctl enable --now ferry.service
fi

# ---------------------------------------------------------------------------
# 10. Verify
# ---------------------------------------------------------------------------

log "Verifying the service is healthy"
HEALTHY="false"
for _ in $(seq 1 15); do
  if "$BIN_PATH" healthcheck --addr "$ADDR" >/dev/null 2>&1; then
    HEALTHY="true"
    break
  fi
  sleep 1
done

if [ "$HEALTHY" != "true" ]; then
  echo
  echo "WARNING: healthcheck did not pass after 15s. Check logs:" >&2
  echo "  journalctl -u ferry.service -n 50 --no-pager" >&2
  exit 1
fi

# ---------------------------------------------------------------------------
# Summary
# ---------------------------------------------------------------------------

PORT_NOW="$(addr_port "$ADDR")"
PUBLIC_IP="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n1)"
[ -n "$PUBLIC_IP" ] || PUBLIC_IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
FINGERPRINT=""
if [ -f "$DATA_DIR/tls/selfsigned.crt" ] && command -v openssl >/dev/null 2>&1; then
  FINGERPRINT="$(openssl x509 -noout -fingerprint -sha256 -in "$DATA_DIR/tls/selfsigned.crt" 2>/dev/null | sed 's/.*=//')"
fi

echo
log "Ferry is running ($NEW_VERSION)"
echo
if is_loopback_addr "$ADDR"; then
  echo "  Ferry only listens on this server ($ADDR)."
  echo "  From your own computer, open an SSH tunnel:"
  echo "    ssh -L ${PORT_NOW}:127.0.0.1:${PORT_NOW} <user>@${PUBLIC_IP:-<this-server>}"
  echo "  then open http://localhost:${PORT_NOW}"
  echo "  To make it reachable from the internet instead: sudo bash install.sh --public"
else
  echo "  Open Ferry:   https://${PUBLIC_IP:-<this-server-ip>}:${PORT_NOW}"
  echo
  echo "  Your browser will warn about the certificate the first time. That's expected:"
  echo "  Ferry made its own certificate, so the connection is encrypted but no public"
  echo "  authority vouches for it. Continue past the warning once."
  if [ -n "$FINGERPRINT" ]; then
    echo "  To be sure it's your server, its SHA-256 fingerprint is:"
    echo "    $FINGERPRINT"
  fi
  echo
  echo "  Want a proper domain with no warning? Point an A record at ${PUBLIC_IP:-this server},"
  echo "  then add it in Ferry under Settings > Access. Ferry gets a free Let's Encrypt"
  echo "  certificate and serves the domain on port 443 (ports 80 and 443 must be open:"
  echo "  sudo ufw allow 80,443/tcp)."
  echo
  echo "  If the address doesn't load, check your hosting provider's firewall too: port"
  echo "  ${PORT_NOW}/tcp must be allowed there as well."
fi
echo
if [ -n "$GENERATED_PASSWORD" ]; then
  echo "  Admin login:  $ADMIN_NAME / $GENERATED_PASSWORD"
  echo "  (Shown ONCE. Change it after signing in, or run:"
  echo "   sudo -u $SVC_USER $BIN_PATH user passwd $ADMIN_NAME --config $ENV_FILE)"
  echo
fi
echo "  Config:   $ENV_FILE"
if [ "$SHOWN_ROOT" = "/" ]; then
  echo "  Files:    the whole server (/). Admins can change any file."
else
  echo "  Files:    $SHOWN_ROOT"
fi
echo "  Logs:     journalctl -u ferry -f"
echo
echo "  Docs: https://github.com/jsxcultivator/ferry#readme"
