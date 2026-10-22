# Authoring a scenario

A scenario is a YAML entry that describes one terminal task: what the user sees, what the container starts with, and how to tell whether the task is done. A file can hold one scenario or several. The engine ships without content. You mount a `scenarios` directory, add the YAML and open `/app`. The engine serves the app at `/app`; `/` redirects there. Landing, accounts, and billing belong to the hosted service.

## Mounting a scenario

Set `TP_DATA_PATH` to the parent data directory and put your content under `scenarios/` (the folder name is fixed):

```text
<TP_DATA_PATH>/scenarios/<path>/<collection>/*.yaml
```

For a local run, that looks like this:

```text
var/
└── scenarios/
    └── linux/
        └── core/
            └── 010-first-steps.yaml
```

With the default container, mount your content at `/app/var/scenarios`. The collection directory is just a label. Use `core`, `extra`, or anything else; the engine does not assign meaning to it. The engine needs at least one scenario. If the mount is missing or empty, it exits at startup with a message that points to this doc.

## Choose the entry scenario

By default, `/app` starts at the alphabetically first scenario ID. Set `TP_ENTRY_SCENARIO` to a scenario ID when you want a different starting point. The ID must exist in the mount; an unknown ID stops the engine at startup. A signed progress cookie still takes precedence, so returning users resume where they left off.

## Write the file

```yaml
hello-note:
  title: "Write a note"
  instructions: |
    Create /workspace/hello.txt with one line:

        hello
  hints:
    - "Use echo with a redirect."
    - "Check the file with cat."
  required_commands:
    - echo
  checks:
    - run: ["cat", "/workspace/hello.txt"]
      equals: "hello"
  order: 1
```

The top-level key, `hello-note`, is the scenario's id. Keys must be unique across the whole mount. `order` sorts scenarios inside one `path/collection` track; it does not have to be unique across different tracks.

## Fields

| Field | Required | Meaning |
|---|---|---|
| key | yes | Scenario id; unique across the mount |
| `title` | yes | Short name shown in the UI |
| `instructions` | yes | The task text |
| `hints` | no | Ordered hints, revealed one at a time |
| `required_commands` | no | Advisory command words; does not gate the verdict |
| `checks` | yes | End-state probes; at least one is required |
| `order` | yes | Position within the same path + collection |
| `files` | no | Files written into `/workspace` before the shell starts |
| `setup` | no | Shell commands run after `files:` |
| `reset` | no | Wipe `/workspace` first; defaults to `true` |

**Note**: Set `order` explicitly. A missing `order` is `0`, so several omissions will collide in the same track.

## Checks

Checks run in the order written in the user's live container when they press `Check`, and stop at the first failure.

```yaml
checks:
  - run: ["test", "-f", "/workspace/result.txt"]
  - run: ["cat", "/workspace/result.txt"]
    equals: "ready"
```

- `run` is an argv list. It runs directly, not through a shell.
- Exit code `0` passes, everything else fails the scenario.
- `equals` is optional. If set, combined output is trimmed and compared exactly.
- All checks must pass.
- Reach for `["sh", "-c", "..."]` only when you need shell features.

`required_commands` is separate and advisory only. The engine looks for the command word in what the user typed, ignoring paths and flags, and adds a note when a command was skipped. It never decides the verdict; `checks` does.

## Starting state

Use `files:` and `setup:` when the scenario should open with something already broken or prepared.

```yaml
broken-config:
  title: "Fix the config"
  instructions: |
    /workspace/app.conf is wrong. Fix it so mode is "fixed".
  order: 2
  files:
    - path: /workspace/app.conf
      content: |
        mode=broken
  setup:
    - "chmod 600 $WORKSPACE/app.conf"
  checks:
    - run: ["grep", "-qx", "mode=fixed", "/workspace/app.conf"]
```

- `files[].path` must be absolute and below `/workspace`.
- `files[].content` is written over stdin. Keep it as inline text or generate it in `setup:`; no base64 blobs.
- `setup` runs after `files:`. It is a shell, and the author is trusted.
- `$WORKSPACE` and `$SESSION_ID` are substituted before `setup` runs. Everything else is left to the shell.
- `reset` defaults to `true`, so `/workspace` is wiped before seeding. A scenario that builds on the previous one sets `reset: false`. Setup runs on every entry, so make it idempotent in that case.

## Try it

1. Mount the scenarios directory and start the engine.
2. Open `/app`.
3. Solve the scenario in the terminal.
4. Press Check. It should pass.
5. Try the obvious wrong answer. It should fail.
6. Open the hints one by one.
7. Use Restore to rebuild the starting state.
8. Use Reset progress to go back to the first scenario in the track.
9. Solve it, advance, and confirm the next scenario starts cleanly.

If that works, the scenario is done. The checks are the source of truth; you do not need to store a solution in the YAML.

## Common mistakes

- The same key appears twice in the mount.
- Two scenarios in one `path/collection` share an `order`.
- A scenario has no `checks`.
- A fixture path is relative, dirty, duplicated, or outside `/workspace`.
- `setup` assumes a variable other than `$WORKSPACE` or `$SESSION_ID` is expanded.
- The mount is empty, or a file sits outside `<path>/<collection>/`.
- `TP_ENTRY_SCENARIO` names a scenario that is not in the mount.

The loader rejects malformed files, duplicate keys or orders, missing checks, bad fixture paths, and files outside the path/collection layout at startup. A missing setup variable is not a load error: the shell sees an empty value.

## Trust

Checks and setup run commands inside the session container. Only mount YAML you trust, and do not put secrets in scenario files.
