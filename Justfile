#!/usr/bin/env just

# socket binds won't work on mac/colima linux vms, so we'll just forward the tcp comm
docker_sock := `docker context inspect "$(docker context show)" --format '{{.Endpoints.docker.Host}}'`

dev: assets
  air -c .air.toml

build: assets
  mkdir -p builds
  go build -ldflags='-s -w' -trimpath -o builds/tpg ./cmd/tpg

stage:
  docker build -t local/tpg-stage:latest .
  # TODO: this is mac only.
  nohup socat TCP-LISTEN:2375,bind=127.0.0.1,fork UNIX-CONNECT:{{ docker_sock }} \
    >/tmp/tpg-socat.log 2>&1 & \
    echo $! > /tmp/tpg-socat.pid
  docker run -it -v ./var:/app/var \
    -e DOCKER_HOST=tcp://host.docker.internal:2375 \
    -p 8000:8000 local/tpg-stage:latest

# needed to get rid of the socat listener
kill-stage:
  kill $(cat /tmp/tpg-socat.pid) && rm /tmp/tpg-socat.pid

assets:
  cd public/assets && deno task build

# builds the base image for use in all contsiners.
image:
  docker build -t tpg/base:latest -f ./container/data/Dockerfile.default .
