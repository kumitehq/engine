<h1 align="center">kumite-engine</h1>

<p align="center"><em><strong>Kumite (組手, koo-mee-teh)</strong> is the sparring part of karate: the practice of testing what you know against a live opponent. This project is meant for that kind of practice - in a terminal.</em></p>

<p align="center"><a href="https://kumite.dev">Check it out</a></p>

## What this is

At it's core it's a browser terminal ([xterm](https://xtermjs.org)) talking to a Go backend over WebSocket. The backend manages a pool of Docker containers, and every session gets its own isolated Linux box to run a scenario in. A scenario [is a simple YAML entry](docs/AUTHORING) which describes the starting state of this box, the goal, and the checks to run that decide if this goal was met. It boots, hands you a shell, and afterwards it grades the solution.

This repository contains only the runtime: There are no accounts, no content and no scoreboard. 

## Hosted

If you want to try it out or prefer to have ready made, curated content plus grading without setting up stuff for yourself, then try **[kumite.dev](https://kumite.dev)**: you get loads of scenarios along different paths to learn from, plus managed progress, graded practice, interview preparation tasks and more.

## Quickstart

The stack: Go + xterm + htmx. To build you'll need Go, Docker and Deno.

```bash
just base_image   # the kumite/base image every session runs in
just build        # assets, then ./builds/kumite
```

The engine ships without content. Add at least one scenario under `var/scenarios/<path>/<collection>/`. If this directory is empty or unavailable the boot will fail with an error. See [docs/AUTHORING.md](docs/AUTHORING) for the yaml structure.

Run it:

```bash
./builds/kumite
```

Open <http://localhost:8000/app>.

Set `KE_SCENARIOS_PATH` to serve content from somewhere else:

```bash
KE_SCENARIOS_PATH=/path/to/scenarios ./builds/kumite
```

`KE_SCENARIOS_PATH` also accepts several roots, separated by `:`:

```bash
KE_SCENARIOS_PATH=/content/base:/content/extra ./builds/kumite
```

All given roots are merged. Scenario ids must be unique across all of them. A file watcher runs on all given directories so changed files are reloaded automatically (you still need a browser refresh). A missing extra root is fine as long as there is at least one left. Removals need a full restart.

## Docker

The image is the engine only and needs a Docker socket to start session containers:

```bash
docker build -t kumite/engine .
docker run --rm -p 8000:8000 \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v ./scenarios:/scenarios \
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

## Self hosting

The engine is only one process and holds no state beyond the progress cookie. One container with a scenarios directory mounted is already the whole install. Use `/_/healthz` for aliveness and `/_/readyz` for readyness. On `SIGTERM` the engine stops taking sessions, reports `not-ready` and gives live tasks up to `KE_DRAIN_GRACE` seconds to finish, so a restart does not cut anyone off mid-task.

Behind a reverse proxy, allow the WebSocket upgrade and pass `Origin` through unchanged. 
Size `KE_MAX_POOL_SIZE` to your hardware specs. Every open session gets one container and the container pool is then capped by this value.

# Security

Scenarios are trusted input. `setup` runs shell commands inside the session container. Only mount YAML you wrote or read, and do not put secrets in scenario files.

There are no accounts and no access control. If you expose it beyond localhost, put it behind your own authentication and reverse proxy. Do not expose it directly to the internet!

Session containers run with `--read-only`, `--cap-drop=ALL`, `--security-opt=no-new-privileges` and `--network=none`, as uid 1001, with 64 MB of memory, a quarter CPU, 128 PIDs and a 64 MB tmpfs `/workspace`. Each process has a 300-second CPU-time limit (`--ulimit cpu=300`). See [`pkg/container/container.go`](pkg/container/container.go).

A live session is closed after 15 minutes idling or forceclosed after 2 hours total, even if it is still attached. A disconnected session keeps its container for a 5-minute resume window, then the container returns to the pool. See [`pkg/session/session.go`](pkg/session/session.go).

# License

The engine code and documentation are licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

The bundled fonts are licensed under the SIL Open Font License 1.1, not Apache-2.0. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES) and the full texts under [`ui/assets/public/licenses/`](ui/assets/public/licenses/).

Scenario YAML you author is separate from this repository and is not covered by its license.
