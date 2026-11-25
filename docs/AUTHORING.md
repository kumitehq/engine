# Authoring a scenario

A scenario is a YAML entry that describes a task to be done: the starting state, the expected state and the checks that can look up whether this state was reached on submit. One file can hold one or more scenarios.

## Mounting a scenario

Set `KE_SCENARIOS_PATH` to one or more scenario roots:

```text
<root>/<path>/<collection>/*.yaml
```

Several roots are possible and separated by `:`. They are merged together, used ids must be unique across all of them.

For a local run, the structure looks like this:

```text
var/
└── scenarios/
    └── linux/
        └── core/
            └── 010-first-steps.yaml
```

Mount your scenario root at `/scenarios` and point `KE_SCENARIOS_PATH` there. The collection directory is used a label, the file name does not really matter, it's the order and id that counts. The engine needs at least one scenario across all roots. If every root is missing or empty, it exits at startup with a message that points to this doc.

All roots are watched and changes reload files automatically. Additions and edits do not need an app restart (but a browser reload). Removing a scenario that a live session still uses waits for a restart or a drain.

## Metadata

A track is a directory pair: `<path>/<collection>/`. It may carry `_meta.yaml`:

```yaml
name: "Linux basics"
description: "Learn sed, awk and jq."
order: 10
```

- `name` and `description` label the track in the menu.
- `order`, defines the order it appears. Without one the track follows the ordered ones.
- `listed: false` keeps it out of the menu and refuses `/app/<path>`, for a track reached only through its own link.
- `next: linux/free` names the follow-up. The end-of-track popup links to it. A `next` that names no listed track fails loading.
- `done` is the closing line on the popup once a track is finished.
- `image`, `memory` and `cpus` override the sandbox for every task in the set. Empty values keep `kumite/base:latest`, `64m` and `.25` CPUs. Use this only when the set genuinely needs another image. The container always stays read-only, networkless and capability-free.

```yaml
image: "kumite/devops:1"
memory: "256m"
cpus: "0.5"
```

## Choose the entry scenario

By default, `/app` starts at the alphabetically first scenario ID. Set `KE_ENTRY_SCENARIO` to a scenario ID when you want a different starting point. The ID must exist in the mount, an unknown ID stops the engine at startup. A signed progress cookie still takes precedence: returning users resume where they left off.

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
  order: 10
```

The top-level key, `hello-note`, is the scenario's id. Keys must be unique across all roots. `order` sorts scenarios inside one `path/collection` track; it does not have to be unique across different tracks. Colliding `order`s will sort alphabetically by id.

## Fields

| Field | Required | Meaning |
|---|---|---|
| key | yes | Scenario id; unique across all roots |
| `title` | yes | Short name shown in the UI |
| `instructions` | yes | The task text. Markdown; a `>` blockquote renders as a note |
| `hints` | no | Ordered hints, revealed one at a time |
| `links` | no | Manuals and references shown with the task |
| `required_commands` | no | Advisory command words; does not gate the verdict |
| `checks` | yes | End-state probes; at least one is required |
| `reference` | no | One way to solve it, shown only after the checks pass |
| `show_reference` | no | Set `false` to keep `reference` hidden for a track |
| `order` | yes | Position within the same path + collection |
| `cwd` | no | Directory the shell lands in; defaults to `/workspace` |
| `files` | no | Files written into `/workspace` before the shell starts |
| `setup` | no | Shell commands run after `files:` |
| `reset` | no | Wipe `/workspace` first; defaults to `true` |

**Note**: Set `order` explicitly. A missing `order` is `0`, so several omissions will collide in the same track. Use multiples of 10, so a task can be inserted between two others without renumbering.

## Checks

Checks run in the order written in the user's session container when they press `Check`. The verdict runs all of them so it can name every remaining failure.

```yaml
checks:
  - run: ["test", "-f", "/workspace/result.txt"]
  - run: ["cat", "/workspace/result.txt"]
    equals: "ready"
```

- `run` is an argv list. It runs directly, not through a shell.
- `name` is optional, labels the check in a run report, and is shown to the
  learner when the check fails. Describe the property, never the expected value:
  `the copy source exists`, not `COPY main.sh`.
- Onlny exit code `0` passes, everything else fails the scenario.
- `equals` is optional. If set, combined output is trimmed and compared exactly.
  For a multiline value, use `|-` so the YAML block's trailing newline is not
  part of the expectation.
- Reach for `["sh", "-c", "..."]` only when you need shell features.

`required_commands` is separate and advisory only. The engine looks for the command word in what the user typed, ignoring paths and flags, and adds a note when a command was skipped. 

## Reading

A task should link the manual or reference it teaches:

```yaml
links:
  - label: "GNU sed manual"
    url: "https://www.gnu.org/software/sed/manual/sed.html"
```

Every task needs at least one link. A long-form tutorial or a wiki page is a
good companion when the manual is terse. Use `https` only. All links render as a list in the
runbook under the instruction text.

## Reference solution

`reference:` is a list of shell commands that reach the goal. It's meant as a teaching
aid, not the verdict. The engine keeps it server-side and renders it only after all 
`checks` pass, and displays it as one possible option.

```yaml
  reference:
    - "grep ERROR /workspace/app.log > /workspace/errors.txt"
```

## Seeding starting state

Use `files:` and `setup:` when the scenario should open with something already broken or prepared.

```yaml
broken-config:
  title: "Fix the config"
  instructions: |
    /workspace/app.conf is wrong. Fix it so mode is "fixed".
  order: 10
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
- `files[].content` is written over stdin. Keep it as inline text or generate it in `setup:`, no base64 blobs.
- `setup` runs after `files:`. It is a shell, and the author is trusted.
- `$WORKSPACE` and `$SESSION_ID` are substituted before `setup` runs. Everything else is left to the shell.
- `cwd:` moves the shell when the scenario loads. Create the directory in `files:` or `setup:` first; a missing directory leaves the shell where it was.
- `reset` defaults to `true`, so `/workspace` is wiped before seeding. A scenario that builds on the previous one sets `reset: false`. Setup runs on every entry, so you have to make it idempotent in that case.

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

If that works, the scenario is done. The checks are the source of truth.

## Common mistakes

- The same key appears twice in the mount.
- Two scenarios in one `path/collection` share an `order`.
- A scenario has no `checks`.
- A fixture path is relative, dirty, duplicated, or outside `/workspace`.
- `setup` assumes a variable other than `$WORKSPACE` or `$SESSION_ID` is expanded.
- The mount is empty, or a file sits outside `<path>/<collection>/`.
- `KE_ENTRY_SCENARIO` names a scenario that is not in the mount.

The loader rejects malformed files, duplicate keys or orders, missing checks, bad fixture paths, and files outside the path/collection layout at startup. A missing setup variable is not a load error: the shell sees an empty value.
