# syntax=docker/dockerfile:1

# ---- frontend -------------------------------------------------------------
FROM node:22-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- backend ----------------------------------------------------------
FROM golang:1.27-bookworm AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
      -ldflags "-s -w -X github.com/jsxcultivator/ferry/internal/version.Version=${VERSION}" \
      -o /out/ferry ./cmd/ferry

# ---- runtime ----------------------------------------------------------
# debian-slim, not distroless/scratch: the terminal feature execs a real
# shell (FERRY_TERMINAL_SHELL) inside the container, so the image needs
# /bin/bash (or sh) and basic coreutils to be useful at all.
FROM debian:bookworm-slim

RUN apt-get update && \
    apt-get install -y --no-install-recommends bash coreutils ca-certificates tzdata && \
    rm -rf /var/lib/apt/lists/* && \
    groupadd --system --gid 10001 ferry && \
    useradd --system --uid 10001 --gid ferry --home-dir /data --shell /usr/sbin/nologin ferry && \
    mkdir -p /data /files && chown ferry:ferry /data /files

COPY --from=build /out/ferry /usr/local/bin/ferry
COPY LICENSE README.md /usr/share/doc/ferry/

ENV FERRY_ADDR=0.0.0.0:8080 \
    FERRY_DATA_DIR=/data \
    FERRY_ROOT=/files \
    FERRY_TLS=off \
    FERRY_TERMINAL_SHELL=/bin/bash

VOLUME ["/data", "/files"]
EXPOSE 8080

USER ferry
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["ferry", "healthcheck", "--addr", "127.0.0.1:8080"]

ENTRYPOINT ["ferry"]
CMD ["serve"]
