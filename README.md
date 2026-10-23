# kumite-engine

## What?

A browser-based terminal (all hail [xterm](https://xtermjs.org)) that connects over WebSocket to a Go backend, which manages a pool of Docker containers and proxies the session into one of them. Each session gets its own isolated
Linux box.

## Why?

This is meant as a playground and sparring partner that lives in your browser. Feed it custom scenarios and run them on live Linux boxes. Each scenario starts from a state you define and is judged by rules you decide. Build mazes to solve as a game or practice the things you always wanted to learn!

Most importantly it is the heart of **[kumite.sh](https://kumite.sh)**: your daily terminal sparring partner that gives you curated scenarios for different paths, gradeable interview practise for multiple topics and more. The engine works on its own.

If you like this and want to support the project, create an account at [kumite.sh](https://kumite.sh) or sponsor it via [GitHub Sponsors](https://github.com/sponsors/tjblackheart). Thanks!

## Quickstart

To build and run this you'll need Go, Docker and Deno.

```bash
docker build -t tpg/base:latest -f pkg/container/data/Dockerfile.default . # build the base container image
(cd ui/assets && deno install && deno task build) # build the assets
mkdir -p builds && go build -o builds/tpg ./cmd/tpg
```

Or you can just use the recipes defined in the [Justfile](Justfile).

Add at least one scenario under `var/scenarios/<path>/<collection>/`. See [`docs/AUTHORING.md`](docs/AUTHORING.md) for the format, checks, fixtures, and the manual test bar. The scenarios directory must not be empty, the engine will fail at startup and print the path it looked in.

```bash
./builds/tpg
```

Open <http://localhost:8000/app> and start hacking away.

To use a different data directory:

```bash
TP_DATA_PATH=/srv/tpg ./builds/tpg
```

The engine reads `<TP_DATA_PATH>/scenarios` and nothing else.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `TP_BIND_ADDR` | `0.0.0.0:8000` | HTTP listen address |
| `TP_DATA_PATH` | `var` | Parent directory containing `scenarios/` |
| `TP_SECRET` | random per start | Progress-cookie signing key; set it to keep progress across restarts |
| `TP_ENVIRONMENT` | `prod` | Set to `dev` to enable the scenario jump menu and debug logging |
| `TP_ENTRY_SCENARIO` | alphabetically first ID | Starting scenario ID |
| `TP_MAX_POOL_SIZE` | 20 | Maximum size of the container pool and parallel sessions |

## Deployment

If you run this behind nginx as reverse proxy, don't forget to add headers to the forwarding:

```nginx
proxy_http_version 1.1;
proxy_set_header Upgrade $http_upgrade;
proxy_set_header Connection "upgrade";
proxy_set_header Host $host;
proxy_set_header X-Forwarded-Proto $scheme;
```

Keep the `Origin` header intact; the engine's cross-origin protection relies on it.

## Security

Scenarios are trusted input. `setup` runs shell commands inside the session container. Only mount YAML you trust, and do not put secrets in scenario files.

The engine has no accounts or access control. If you expose it beyond localhost, put it behind your own authentication and reverse proxy. Do not expose it directly to the internet.

Terminal containers run with a read-only root filesystem, all capabilities dropped, no network, and memory, CPU, and PID limits. See [`pkg/container/container.go`](pkg/container/container.go).

## License

The engine code and documentation are licensed under the Apache License, Version 2.0. See [`LICENSE`](LICENSE).

The bundled fonts are licensed under the SIL Open Font License 1.1, not Apache-2.0. See [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md) and the full texts under [`ui/assets/public/licenses/`](ui/assets/public/licenses/).

Scenario YAML you author is separate from this repository and is not covered by its license.
