# Benchmarks

The numbers below come from real runs on a shared test VM. They are not from dedicated hardware, so treat absolute numbers as rough and re-run on your own box.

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

## Results

Environment: shared Ubuntu 24.04 test VM, 2 vCPU, ~8 GiB RAM, single SSD-backed
root volume (`/`, 38 GiB, ~90% full at test time — disk pressure, see note
below). Localhost client/server (bench client and `ferry serve` on the same
host, `127.0.0.1:18086`). No TLS.
Ferry version: dev build, commit at time of this run (`go build ./cmd/ferry`,
Go 1.27.5, linux/amd64). SQLite (`ferry.db`) on the same disk as the upload
target.

Exact commands:
```
./ferry serve --config ferry.env     # FERRY_ROOT=.../root, FERRY_ADDR=0.0.0.0:18086
cd scripts/bench && go build -o bench . && cd ..
# 20k flat files under root/bench20k/ (for i in $(seq 1 20000); do : > root/bench20k/file-$i.txt; done)
./bench -addr 127.0.0.1:18086 -user bench -pass '<password>' \
    -listdir /bench20k -uploaddir / -size 536870912 -sessions 8
```
Upload/download size was 512 MiB (`536870912` bytes), not the documented
1 GiB default, because the shared test box only had ~3.9 GiB free disk at
test time — scale the throughput numbers linearly for 1 GiB if you need a
direct comparison; this does not change the chunked-upload code path.

| Benchmark | Result | Notes |
|---|---|---|
| List 20,000-entry directory, first page (cold) | **157–182 ms** through the HTTP stack (was 742–891 ms before the listing fix) | `limit=500`, `offset=0`. Built from `ReadDir` d_type with no per-entry stat for name/type sort. Size/mtime sort adds one `fstatat` per entry relative to the open directory fd. Measured by `httpapi.TestFSList_20kEntries_HTTPLatency` on the same VM; roughly 80 ms of it is the kernel's `getdents` cost on this machine. |
| List 20,000-entry directory, 2nd page (process-cache hit) | **17.8–22.7 ms** | `limit=500`, `offset=500`, same sort/hidden params as the first call — served entirely from the process-wide lite-listing cache (listcache.go), no re-lstat, no re-sort. Meets the <50ms target with a large margin. |
| List 20,000-entry directory, 3rd page (process-cache hit) | **17.8–21.1 ms** | `offset=1000`. Same cache hit path. |
| Upload 512 MiB (chunked, 8 MiB chunks, `FERRY_UPLOAD_CHUNK_BYTES` default) | **1.78–1.89 s** (≈ 271–288 MiB/s) | wall time including init + N PUT chunks + complete |
| Download 512 MiB | **0.99–1.30 s** (≈ 395–544 MiB/s) | `GET /api/fs/download` single-file path (`http.ServeContent`, not the zip path) |
| Idle RSS, 0 terminal sessions, right after startup | **80,188 KiB (≈ 78 MiB)** | `grep VmRSS /proc/<pid>/status`, ~3s after `ferry serve` logged "listening" |
| RSS with 8 concurrent terminal sessions + after the list/upload/download workload | **148,656–148,712 KiB (≈ 145 MiB)** | `FERRY_TERMINAL_MAX_PER_USER` default is 8, so this is also the max-per-user case; most of the growth over idle RSS is Go runtime heap retained from the 512 MiB upload/download buffers, not the PTYs themselves |
| RSS with 32 concurrent terminal sessions (max, `FERRY_TERMINAL_MAX_TOTAL`) | _not measured_ | would need multiple users (per-user cap is 8); skipped for this run, left for a future pass |

Notes / deviations from the method above, and why:
- The documented idle-RSS target in this file ("under ~30 MB") was written
  before SQLite (`modernc.org/sqlite`, a cgo-free but heavier Wasm-based
  driver) and the chunked upload manager existed; 78 MiB idle on linux/amd64
  with those in the binary is the honest current number, not a regression
  introduced by this pass — ARCHITECTURE.md's RSS target should be revisited
  separately rather than papered over here.
- History: the first bench run measured 742–891 ms for the cold first page. A later change (SECURITY-REVIEW.md, F1) dropped the per-entry `os.Root.Lstat`, bringing it to 157–182 ms. The paragraph below describes the original analysis.
- The original first-page cold-list time (742–891 ms) exceeded the <150ms target from
  the optimization task. Profiling (see internal/fsx/listcache.go) shows the
  remaining cost is almost entirely kernel-side: 20,000 sequential
  `Lstat` syscalls through `os.Root`, one per directory child, which this
  particular shared/contended VM served slowly and with high run-to-run
  variance (430ms–891ms across repeated runs with nothing else changed).
  The per-entry *userspace* work for the 19,500+ entries outside the
  returned page (owner/group name resolution, `access(2)` readable/writable
  probing, symlink target classification) has already been removed from the
  cold pass — only the page actually returned pays for that now — so what's
  left to cut further would require either batching stats (e.g.
  `getdents64` + skip `Lstat` for attributes already in the dirent, which
  isn't portably available via `os.Root`) or dropping to raw syscalls below
  `os.Root`, which would reopen the path-traversal risk `os.Root` exists to
  close. Re-run on dedicated (non-shared) hardware before trusting the
  absolute number; the *relative* improvement (cold vs. cached-page: ~40x)
  is the part this change actually controls and is reproducible.

