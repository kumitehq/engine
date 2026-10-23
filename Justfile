#!/usr/bin/env just

dev: assets
  air -c .air.toml

build: assets
  mkdir -p builds
  go build -ldflags='-s -w' -trimpath -o builds/tpg ./cmd/tpg

test:
  go test -cover ./...

assets:
  cd ui/assets && deno install && deno task build

# builds the base image for use in all containers.
base_image:
  docker build -t tpg/base:latest -f ./pkg/container/data/Dockerfile.default .
