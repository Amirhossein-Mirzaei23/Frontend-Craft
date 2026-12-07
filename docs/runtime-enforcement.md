# Runtime enforcement

frontend-craft has one policy engine in the Go binary and thin host adapters for Claude Code, OMP, and Pi. The OMP and Pi adapters are translations only; they do not make policy decisions themselves.

## Canonical command

Hosts send one JSON request to `frontend-craft runtime check` on stdin and read one JSON response from stdout. Diagnostics go to stderr.

| Request field | Meaning |
| --- | --- |
| `version` | Protocol version, currently `1` |
| `event` | `pre_tool`, `post_tool`, `post_tool_failure`, `agent_end`, `session_start`, or `session_stop` |
| `session_id`, `tool_use_id` | Host/session identity when available |
| `cwd` | Repository working directory; this is the policy state root |
| `plugin_root` | Installed frontend-craft package root |
| `tool_name` | Canonical host tool name (`Bash`, `Write`, `Edit`, etc.) |
| `tool_arguments` | Raw tool arguments, never interpolated into a shell |
| `tool_result`, `tool_error` | Optional post-tool outcome |

A response is versioned and contains `action: allow|block`, with a human-readable `reason` for blocks.

## Decisions and failure modes

- Malformed protocol input fails open with a stderr diagnostic. A missing executable, invalid response, 2.5 s timeout or output exceeding 128 KiB is a transport failure: covered pre-tool calls are blocked, and other events log an error.
- A valid request is decided by the same hook functions used by Claude Code. Closed spec/approval/human-owned gates are intentionally fail-closed.
- `CRAFT_FRONTEND_HOOKS=off` disables policy in every host. The human controls this switch; model tool input is not allowed to set it.
- Post-tool checks record Bash-after violations. Session/agent end checks run the existing Gate A/B verification when the host exposes a reliable lifecycle event.

## Host coverage

| Host | Pre-tool | Post-tool | Lifecycle | Mode |
| --- | --- | --- | --- | --- |
| Claude Code | yes | yes | yes | full when plugin hooks and binary are loaded |
| OMP | `tool_call` | `tool_result` | `agent_end`, `session_shutdown` | pre-tool veto; end verdict is diagnostic |
| Pi | `tool_call` | `tool_result` | `agent_end`, `session_shutdown` | pre-tool veto; end verdict is diagnostic |
| Codex/Hermes mirrors | no | no | no | advisory only |

Event timing differs between hosts. A host that does not emit a lifecycle event cannot provide the corresponding stop verification, and the adapter must not claim full coverage.

## Security boundary

Adapters run with the host process permissions. They are policy enforcement, not an operating-system sandbox. Direct shell commands outside the host tool loop, host bridge calls, and external processes may bypass adapter events. Review extensions before installing project-owned code and use the host trust controls.

The first release supports Linux amd64/arm64 and macOS amd64/arm64 only.

## Installation

From a separate project, install a reviewed local checkout with `pi install -l /path/to/frontend-craft` or `omp plugin link --scope project /path/to/frontend-craft`. Omit `-l` for Pi user scope; use `--scope user` for OMP user scope. Restart the host and grant project trust only after reviewing the package. Update a linked checkout by updating its files and restarting. Remove with `pi remove -l /path/to/frontend-craft` or `omp plugin uninstall --scope project frontend-craft-runtime`. For a temporary policy bypass, start the host with `CRAFT_FRONTEND_HOOKS=off` and a working binary.

`bin/frontend-craft doctor --harness all` inspects on-disk wiring, not a live process: `loaded: unknown` is not proof of enforcement. The Pi/OMP adapters cover native bash/write/edit calls with command or single-file path inputs, not arbitrary tools or reviewer spawns. Their lifecycle callbacks report a failed verification; unlike Claude Stop they cannot veto shutdown.

One-shot process budget: 20 ms mean for a no-op on a local filesystem. On this Linux amd64 checkout the first invocation took 6.71 ms (OS cache not flushed); 100 and 500 warm calls averaged 5.27 and 4.55 ms respectively. Closed-gate Bash snapshots depend on repository size and are outside the no-op budget.

Claude continues to use `.claude-plugin/` and `hooks/hooks.json`; the cross-host package does not replace that integration.
