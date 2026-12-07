#!/usr/bin/env just

version := `git describe --tags --always --dirty 2>/dev/null || echo dev`
commit  := `git rev-parse --short HEAD 2>/dev/null || echo none`
date    := `date -u +%Y-%m-%dT%H:%M:%SZ`

dev: assets
  air -c .air.toml

build: assets
  mkdir -p builds
  go build -ldflags="-s -w \
      -X github.com/kumitehq/engine/pkg/buildinfo.Version={{version}} \
      -X github.com/kumitehq/engine/pkg/buildinfo.Commit={{commit}} \
      -X github.com/kumitehq/engine/pkg/buildinfo.Date={{date}}" \
      -trimpath -o builds/engine ./cmd/engine

test: assets
  go test -cover ./...

assets:
  cd ui/assets && deno install && deno task build

# builds the base image for use in all containers.
base_image:
  docker build -t kumite/base:latest -f ./pkg/container/data/Dockerfile.default .
