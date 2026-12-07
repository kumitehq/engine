#!/usr/bin/env just

dev: assets
  air -c .air.toml

build: assets
  mkdir -p builds
  go build -ldflags='-s -w' -trimpath -o builds/kumite ./cmd/kumite

test: assets
  go test -cover ./...

assets:
  cd ui/assets && deno install && deno task build

# builds the base image for use in all containers.
base_image:
  docker build -t kumite/base:latest -f ./pkg/container/data/Dockerfile.default .
