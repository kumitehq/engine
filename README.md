<h1 align="center">kumite-engine</h1>

<p align="center"><em><strong>Kumite (組手, koo-mee-teh)</strong> is the sparring part of karate: the practice of testing what you know against a live opponent. This project is meant for that kind of practice - in a terminal.</em></p>

<p align="center"><a href="https://kumite.dev">Check it out</a></p>

## What this is

This project provides an environment to run prepared training scenarios. A terminal running in your browser ([xterm](https://xtermjs.org)) talking to a Go backend over WebSocket, which manages a pool of Docker containers. Every connect gets access to its own isolated Linux box, which is seeded with a scenario definition: [a YAML entry](docs/AUTHORING.md) that describes starting state, goal and checks that decide success.

## Hosted

If you'd rather try it first, or want ready made curated content plus grading without the setup hassle, then try the integrated version at **[kumite.dev](https://kumite.dev)**: you get loads of scenarios along different learning paths, plus managed progress, graded interview practice and an assessment center.

## Quickstart

The build stack is Go + xterm + htmx. To build on your own you'll need Go, Docker and Deno:

```bash
just base_image   # the kumite/base image every session runs in
just build        # assets, then ./builds/engine
```

Then add at least one scenario under `var/scenarios/<path>/<collection>/`. If this directory is empty or unavailable the boot will fail with an error. See [docs/AUTHORING.md](docs/AUTHORING.md) for the yaml structure.

Check the version:

```bash
./builds/engine -v
```

Run it:

```bash
./builds/engine
```

Open <http://localhost:8000/app>. Set `KE_SCENARIOS_PATH` to serve content from somewhere else:

```bash
KE_SCENARIOS_PATH=/path/to/scenarios ./builds/engine
```

`KE_SCENARIOS_PATH` also accepts several roots, separated by `:`:

```bash
KE_SCENARIOS_PATH=/content/base:/content/extra ./builds/engine
```

All given roots are merged. Scenario ids must be unique across all of them. A file watcher runs on all given directories so changed files are reloaded automatically (you still need a browser refresh). A missing extra root is fine as long as there is at least one left.

## Docker

The image contains the engine and the Docker CLI. It starts session containers through a Docker daemon and needs access to either the host socket or `DOCKER_HOST` for a remote one. 

```bash
docker build -t kumite/engine .
docker run --rm -p 8000:8000 \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$PWD/scenarios:/scenarios" \
  kumite/engine
```

## Configuration

| Variable            | Default                 | Meaning                                                                                                      |
| ------------------- | ----------------------- | ------------------------------------------------------------------------------------------------------------ |
| `KE_BIND_ADDR`      | `0.0.0.0:8000`          | HTTP listen address                                                                                          |
| `KE_SCENARIOS_PATH` | `var/scenarios`         | One or more scenario roots containing `<path>/<collection>/*.yaml`; separate with the OS path-list character |
| `KE_SECRET`         | random per start        | Progress-cookie key. Set it to keep progress across restarts. Needs 32 characters.                           |
| `KE_ENVIRONMENT`    | `prod`                  | Set to `dev` to enable the scenario jump menu and debug logging                                              |
| `KE_ENTRY_SCENARIO` | alphabetically first ID | Starting scenario ID                                                                                         |
| `KE_MAX_POOL_SIZE`  | 20                      | Maximum size of the container pool and parallel sessions. Adjust to your hardware.                           |
| `KE_DRAIN_GRACE`    | `30m`                   | How long a draining engine waits for live sessions on `SIGTERM`. `/_/readyz` returns 503 while draining.     |
| `KE_SESSION_GRACE`  | `5m`                    | How long a disconnected shell is held for resume before its container returns to the pool.                   |
| `KE_SESSION_SWEEP`  | `30s`                   | How often detached sessions are checked for cleanup.                                                         |
| `KE_SESSION_IDLE_TIMEOUT` | `15m`            | How long a live session may go without input before it is swept.                                             |
| `KE_SESSION_MAX_LIFETIME` | `2h`             | Hard maximum lifetime of a live session, regardless of activity.                                             |

## Self hosting

The engine is only one process and holds no state beyond the progress cookie. Useful URLs: 

- `/_/healthz` hints liveness (Status: 200)
- `/_/readyz` for readiness (Status: 200 or 503 on draining) 
- `/_/status` returns details about running sessions (JSON)

On `SIGTERM`: no new sessions are created, returns `503 not-ready`. Gives live tasks up to `KE_DRAIN_GRACE` seconds to finish, so a restart does not cut anyone off mid-task.

Behind a reverse proxy, allow the WebSocket upgrade and pass `Origin` through unchanged. Size `KE_MAX_POOL_SIZE` to your hardware specs. Every session keeps one container and the container pool size is capped by this value.

## Security

Scenarios are trusted input. `setup` runs shell commands inside the session container. Only mount YAML you wrote or read, and do not put secrets in scenario files.

No access control. If you expose it beyond localhost, put it behind your own authentication and reverse proxy. Do not expose it directly to the internet.

Session containers run with `--read-only`, `--cap-drop=ALL`, `--security-opt=no-new-privileges` and `--network=none`, as uid 1001, with 64 MB of memory, .25 CPU, 128 PIDs and a 64 MB tmpfs `/workspace`. Each process has a 300-second CPU-time limit (`--ulimit cpu=300`). See [`pkg/container/container.go`](pkg/container/container.go).

A live session is closed after 15 minutes idling and killed after 2 hours total, even if it is still attached. A disconnected session keeps its container for a 5-minute resume window, after which the container returns to the pool and gets wiped. See [`pkg/session/session.go`](pkg/session/session.go).

## License

The engine code and documentation are licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

The bundled fonts are licensed under the SIL Open Font License 1.1, not Apache-2.0. See [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES.md) and the full texts under [`ui/assets/public/licenses/`](ui/assets/public/licenses/).

Scenario YAML you author is separate from this repository and is not covered by its license.
