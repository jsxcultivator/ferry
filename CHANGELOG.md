# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- Initial public groundwork: architecture, API contract, configuration
  reference, design system docs.
- File browser, Monaco editor, and xterm.js terminal over a single Go binary.
- Chunked resumable uploads, ZIP/TAR archive extract and create with
  zip-slip/bomb guards, recursive chmod/chown.
- Session-based auth with Argon2id, optional TOTP 2FA, per-IP/username
  login lockout.
- SQLite storage (pure Go, no CGO) for users, sessions, prefs, bookmarks,
  recent files.
- Deployment tooling: `install.sh`, systemd unit, Docker image and compose
  file, Nginx/Caddy/Cloudflare Tunnel reverse-proxy guides.
- CI (lint, test, cross-compile) and release (tag-triggered binary +
  container publishing) workflows.

## [0.1.0] - Unreleased

First tagged release. Scope: see `docs/ARCHITECTURE.md` for goals and
non-goals. Numbers in `docs/BENCHMARKS.md` are pending a first measured run.

[Unreleased]: https://github.com/jsxcultivator/ferry/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/jsxcultivator/ferry/releases/tag/v0.1.0
