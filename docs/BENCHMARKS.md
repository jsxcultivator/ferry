# Benchmarks

Numbers below are pending a first measured run (tracked in the project
board / release checklist — someone with a representative VPS fills this
in before the first tagged release). The method is final; only the results
column is a placeholder.

## Method

Run `scripts/bench/main.go` (stdlib only, no deps) against a real, running
Ferry instance — not `go run` against localhost on a dev laptop, unless
that's genuinely your target deployment:

```
cd scripts/bench
go run . -addr <host>:8080 -user bench -pass '<password>' \
    -listdir /bench/20k-entries \
    -uploaddir /bench \
    -size 1073741824 \
    -sessions 8
```

Setup once, before running:
- A dedicated non-admin `bench` user (`ferry user add bench --password-stdin`).
- A directory with exactly 20,000 flat entries for the listing benchmark:
  `mkdir -p /srv/ferry/bench/20k-entries && cd /srv/ferry/bench/20k-entries && for i in $(seq 1 20000); do : > "file-$i.txt"; done`
- Enough free disk for a 1 GiB upload (the benchmark writes and reads it
  back; delete it afterwards).

What's measured:
1. **List** `/api/fs/list` on the 20k-entry directory (cold, no caching on
   Ferry's side — it lstats every entry to sort).
2. **Upload** a 1 GiB file through the real chunked upload API
   (`FERRY_UPLOAD_CHUNK_BYTES`, default 8 MiB per PUT).
3. **Download** that same 1 GiB file back via `/api/fs/download`.
4. **N concurrent terminal sessions**: opens N PTY sessions
   (`-sessions`, default 8) and prints the `ps` command to sample the
   `ferry` process RSS immediately after — run that manually and record it,
   since RSS isn't something the client can observe over HTTP.

Record: client machine, server machine (CPU/RAM/disk, cloud instance type
if applicable), network path (localhost vs LAN vs WAN), Ferry version, Go
version it was built with, and whether SQLite was on the same disk as the
upload target.

## Results (fill in before v0.1.0)

Environment: _TODO — instance type, disk, network_
Ferry version: _TODO_

| Benchmark | Result | Notes |
|---|---|---|
| List 20,000-entry directory | _TODO_ | cold, `limit=2000` paginated client-side |
| Upload 1 GiB (chunked, 8 MiB chunks) | _TODO_ | throughput + wall time |
| Download 1 GiB | _TODO_ | throughput + wall time |
| Idle RSS, 0 terminal sessions | _TODO_ | target: under ~30 MB per ARCHITECTURE.md |
| RSS with 8 concurrent terminal sessions | _TODO_ | `ps -o rss -p <pid>` |
| RSS with 32 concurrent terminal sessions (max) | _TODO_ | at `FERRY_TERMINAL_MAX_TOTAL` |
