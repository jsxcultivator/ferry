# Upgrading and rolling back

## Upgrade via the installer (recommended)

Re-run the installer with a newer `--version` (or omit it for latest):
```
sudo bash install.sh --version v0.2.0
```
On an existing install this performs, in order:
1. A consistent online backup of the database to
   `/var/lib/ferry/ferry.pre-upgrade-<timestamp>.db` via `ferry backup`.
2. A copy of the current binary to `/usr/local/bin/ferry.prev`.
3. Install of the new binary and a `systemctl restart ferry`.

Your `/etc/ferry/ferry.env` and all data are left untouched; the installer
never overwrites an existing env file.

## Manual upgrade

```
sudo /usr/local/bin/ferry backup /var/lib/ferry/ferry.pre-upgrade-$(date +%Y%m%d%H%M%S).db --config /etc/ferry/ferry.env
sudo cp /usr/local/bin/ferry /usr/local/bin/ferry.prev
# download/verify the new ferry_<version>_linux_<arch>.tar.gz as in docs/DEPLOYMENT.md
sudo install -m 0755 ferry /usr/local/bin/ferry
sudo systemctl restart ferry
ferry healthcheck --addr 127.0.0.1:8080   # or curl -s 127.0.0.1:8080/healthz
```

## Rollback

If the new version misbehaves:
```
sudo systemctl stop ferry
sudo cp /usr/local/bin/ferry.prev /usr/local/bin/ferry
sudo systemctl start ferry
```
This restores the binary only. If the new version also changed the database
schema in a way the old binary can't read, restore the pre-upgrade backup
too (see below) — check `CHANGELOG.md` for the release you're rolling back
from; a migration is called out there if one happened.

## Backup and restore

Online, consistent backup (safe to run while Ferry is serving traffic — it
uses SQLite's `VACUUM INTO`). `ferry backup` does **not** create the
destination directory for you — `VACUUM INTO` fails with "unable to open
database" if it doesn't exist yet, so create it first (once):
```
sudo -u ferry mkdir -p /var/lib/ferry/backups
sudo -u ferry ferry backup /var/lib/ferry/backups/ferry-$(date +%Y%m%d).db --config /etc/ferry/ferry.env
```
Put that on a schedule (cron/systemd timer) and copy the result off-box; it's
a single file.

Restore:
```
sudo systemctl stop ferry
sudo -u ferry cp /path/to/ferry-20261201.db /var/lib/ferry/ferry.db
sudo systemctl start ferry
ferry healthcheck --addr 127.0.0.1:8080
```
Restoring only replaces user accounts, sessions, prefs, bookmarks and recent
files — it does **not** touch `FERRY_ROOT` (the actual managed files), which
live outside the database and are unaffected by any of this.

## Docker

```
docker compose pull            # new image
docker compose up -d
docker compose exec ferry ferry backup /data/ferry-$(date +%Y%m%d).db   # before, if you want a safety net
```
The SQLite DB lives on the `/data` volume, so it survives container
recreation as long as the volume isn't removed.
