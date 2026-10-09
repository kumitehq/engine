dev: assets
    air -c .air.toml

assets:
    cd public/assets && deno task build

# builds the base image for use in all contsiners.
image:
  docker build -t tpg/base:latest -f ./container/data/Dockerfile.default .
