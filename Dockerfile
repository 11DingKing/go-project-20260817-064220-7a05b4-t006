# syntax=docker/dockerfile:1.7

# ---- build stage ----
# Pinned to a Go 1.26 image (no "latest"); supports linux/amd64 and linux/arm64.
FROM golang:1.26-bookworm AS builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64

WORKDIR /src

# Cache module layer (no external dependencies, but keeps the build reproducible).
COPY go.mod ./
RUN go mod download

COPY . .

# Static, stripped binary for any target platform.
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/golddca ./cmd/golddca

# ---- runtime stage ----
# Minimal image; only the compiled binary is copied in. No source, no build
# toolchain, no exposed ports (this is a local CLI tool, not a service).
FROM alpine:3.20

RUN addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app

COPY --from=builder /out/golddca /usr/local/bin/golddca

USER 10001:10001
WORKDIR /data
ENTRYPOINT ["/usr/local/bin/golddca"]
