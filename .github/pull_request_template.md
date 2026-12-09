## What

<!-- What does this change do? -->

## Why

<!-- What problem does it solve, or what does it enable? -->

## How to test

<!-- Steps to verify, or which CI job covers it -->

## Checklist

- [ ] `make test` passes locally
- [ ] `make lint` passes locally
- [ ] If this touches `internal/fsx`, `internal/auth`, `internal/archive`,
      or `internal/httpapi`: added/updated tests covering the specific
      security property (see `CONTRIBUTING.md`)
- [ ] Updated `docs/API.md` / `docs/CONFIGURATION.md` if the contract changed
- [ ] Added a `CHANGELOG.md` entry under `[Unreleased]`
