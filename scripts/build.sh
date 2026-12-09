#!/usr/bin/env bash
# Build release tarballs for Ferry: frontend + cross-compiled binaries for
# linux/amd64 and linux/arm64, packaged with the systemd unit and env
# template, plus a SHA256SUMS file. Run from the repo root (make build-all
# does this for you).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

MODULE="github.com/jsxcultivator/ferry"
VERSION="${VERSION:-$(git describe --tags --dirty --always 2>/dev/null || echo dev)}"
DIST="$ROOT/dist"

echo "==> Building ferry $VERSION"

echo "==> Frontend (web/dist)"
(cd web && npm ci && npm run build)

rm -rf "$DIST"
mkdir -p "$DIST"

build_one() {
  local goarch="$1"
  local outdir
  outdir="$(mktemp -d)"
  echo "==> linux/$goarch"
  CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -trimpath \
    -ldflags "-s -w -X ${MODULE}/internal/version.Version=${VERSION}" \
    -o "$outdir/ferry" ./cmd/ferry

  cp "$outdir/ferry" "$DIST/"
  cp LICENSE README.md "$outdir/"
  mkdir -p "$outdir/deploy"
  cp deploy/ferry.service deploy/ferry.env.example "$outdir/deploy/"

  local tarname="ferry_${VERSION}_linux_${goarch}.tar.gz"
  tar -C "$outdir" -czf "$DIST/$tarname" \
    ferry LICENSE README.md deploy/ferry.service deploy/ferry.env.example
  rm -f "$DIST/ferry"
  rm -rf "$outdir"
  echo "    -> dist/$tarname"
}

build_one amd64
build_one arm64

echo "==> Checksums"
(
  cd "$DIST"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum ferry_*.tar.gz > SHA256SUMS
  else
    shasum -a 256 ferry_*.tar.gz > SHA256SUMS
  fi
)

echo "==> Done:"
ls -la "$DIST"
