# Contributing to Ferry

## Dev setup

Requirements: Go 1.25+ (the filesystem sandbox needs `os.Root` APIs added
in 1.25, including `Chmod`/`Chown`/`Rename`), Node 20+.

```
git clone https://github.com/jsxcultivator/ferry.git
cd ferry
make dev
```
`make dev` runs the Go backend (`go run ./cmd/ferry serve`, using `dev.env`
in the repo root if present) and the Vite dev server together. The frontend
dev server proxies API calls to the backend — check `web/vite.config.*` for
the proxy target if you change `FERRY_ADDR`.

Other useful targets: `make build` (single-platform binary), `make
build-all` (cross-compiled release tarballs via `scripts/build.sh`), `make
test`, `make lint`.

## Repository layout

See `docs/ARCHITECTURE.md`'s "Repository layout" section — it's kept in
sync with the actual tree. In short: `cmd/`, `internal/*` for the Go
backend, `web/` for the React frontend, `deploy/`+`scripts/`+`.github/` for
packaging/CI (owned independently of the application code), `docs/` for
everything in this list.

## Coding standards

- Go: `gofmt`-clean, `go vet` clean. Prefer the standard library; a new
  dependency needs a reason in the PR description (see
  `docs/ARCHITECTURE.md`'s "Key technical decisions" table for the bar
  existing ones cleared).
- The filesystem sandbox (`internal/fsx`) is the security core. Any change
  there needs tests that cover the traversal/symlink/TOCTOU cases it's
  meant to stop, not just the happy path.
- Frontend: TypeScript strict mode, existing ESLint config. Match the
  design system in `docs/DESIGN.md`.
- No `sudo`/setuid calls anywhere in the server process. If a feature needs
  privilege it doesn't have, it should fail with a clear error, not escalate.

## Tests

```
make test     # go vet, gofmt check, go test ./..., frontend tests
make lint     # staticcheck, frontend eslint + typecheck
```
PTY-dependent tests (`internal/terminal`) need a real Linux kernel; they
run in CI on `ubuntu-latest` and may not run on macOS/Windows dev machines.

**Security-sensitive areas need tests, not just review.** That includes at
minimum: `internal/fsx` (path resolution), `internal/auth` (hashing,
sessions, rate limiting, TOTP), `internal/archive` (extraction guards),
`internal/httpapi` (CSRF/Origin checks). A PR touching these without a test
demonstrating the specific case it fixes or guards will get sent back.

## Commit convention

[Conventional Commits](https://www.conventionalcommits.org/): `feat:`,
`fix:`, `docs:`, `chore:`, `refactor:`, `test:`, `ci:`. Scope is optional but
welcome for larger repos, e.g. `fix(fsx): reject NUL bytes in copy dest`.

## Release process

Tags `vX.Y.Z` (SemVer) trigger `.github/workflows/release.yml`: it builds
cross-compiled binaries via `scripts/build.sh`, publishes a GitHub release
with the tarballs and `SHA256SUMS`, and builds+pushes a multi-arch Docker
image to `ghcr.io/jsxcultivator/ferry`. Update `CHANGELOG.md` under
`[Unreleased]` as you go; the release PR moves that section under the new
version heading.

## Pull requests

Use the PR template. Keep PRs scoped to one concern. CI (`go vet`, `gofmt`,
tests, frontend lint/typecheck/build) must pass before review.
