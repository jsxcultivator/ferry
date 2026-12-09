VERSION ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
MODULE  := github.com/jsxcultivator/ferry
LDFLAGS := -s -w -X $(MODULE)/internal/version.Version=$(VERSION)

.PHONY: web build build-all test lint dev clean

web: ## Build the embedded frontend (web/dist)
	cd web && npm ci && npm run build

build: web ## Build a ferry binary for the host OS/arch into ./ferry
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ferry ./cmd/ferry

build-all: ## Cross-compile release tarballs into dist/ (see scripts/build.sh)
	VERSION=$(VERSION) bash scripts/build.sh

test: ## Run Go and frontend tests
	go vet ./...
	gofmt -l . | (! grep .)
	go test ./...
	cd web && npm test --if-present

lint: ## Run linters (staticcheck, frontend eslint/typecheck)
	go run honnef.co/go/tools/cmd/staticcheck@latest ./...
	cd web && npm run lint && npm run typecheck

dev: ## Run backend (with --config dev.env if present) and Vite dev server together
	@echo "Starting backend on :8080 and Vite dev server on :5173 (Ctrl+C stops both)"
	@( trap 'kill 0' EXIT; \
	   go run ./cmd/ferry serve $$( [ -f dev.env ] && echo --config dev.env ) & \
	   (cd web && npm run dev) & \
	   wait )

clean: ## Remove build artifacts
	rm -rf ferry dist web/dist
