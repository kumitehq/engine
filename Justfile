#!/usr/bin/env just

# socket binds won't work on mac/colima linux vms, so we'll just forward the tcp comm
docker_sock := `docker context inspect "$(docker context show)" --format '{{.Endpoints.docker.Host}}' | sed 's|^unix://||'`

dev: assets
  air -c .air.toml

build: assets
  mkdir -p builds
  go build -ldflags='-s -w' -trimpath -o builds/tpg ./cmd/tpg

stage: base_image
  docker build -t local/tpg-stage:latest .
  # TODO: this is mac only.
  kill $(cat /tmp/tpg-socat.pid) 2>/dev/null || true
  nohup socat TCP-LISTEN:2375,bind=127.0.0.1,fork UNIX-CONNECT:{{ docker_sock }} \
    >/tmp/tpg-socat.log 2>&1 & \
    echo $! > /tmp/tpg-socat.pid
  trap 'just kill_stage' INT TERM EXIT; \
  docker run -it --rm -v ./var:/app/var \
    -e DOCKER_HOST=tcp://host.docker.internal:2375 \
    -p 8000:8000 local/tpg-stage:latest

test:
  go test -v -cover ./...

# needed to get rid of the socat listener
kill_stage:
  kill $(cat /tmp/tpg-socat.pid) && rm -f /tmp/tpg-socat.pid

assets:
  cd public/assets && deno task build

# builds the base image for use in all containers.
base_image:
  docker build -t tpg/base:latest -f ./pkg/container/data/Dockerfile.default .
