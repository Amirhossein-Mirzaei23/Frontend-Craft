# Runtime enforcement

frontend-craft has one policy engine in the Go binary and thin host adapters for Claude Code, OMP, Pi, and Codex. The adapters are translations only; they do not make policy decisions themselves. Codex is currently an explicit blocked lane until its native tool veto and reviewer-spawn evidence are available.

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

## Release qualification

`make release-candidate` builds the platform binaries once, copies every host-consumed file (including the root `agents/` reviewer definitions) into `dist/candidate/`, and writes `manifest.json`. Every payload file has a SHA-256 digest; `artifactIdentity` is the digest of the complete file list, excluding the manifest itself. The tarball is canonical: qualification lists it for traversal and link entries, extracts it into a clean temporary root, verifies the manifest and archive SHA-256, and passes only that installed root to a host driver. Qualification must not rebuild or load files from the source checkout:

```sh
make release-candidate
bun tests/release/qualify.ts --host claude --manifest dist/candidate/manifest.json \
  --archive dist/frontend-craft-candidate-0.1.0-<identity-prefix>.tar.gz
```

The qualifier creates two Git consumers and a shared temporary host profile. It emits a versioned report with the policy, run/attempt, host job metadata, archive digest, installed-root path, installed-file digests, ordered scenario evidence, and reviewer correlation IDs. It emits `pass`, `fail`, or `unavailable` records with the manifest identity and evidence paths. `unavailable` is a release failure for a required lane, not a pass. Native host lanes run on trusted release runners because the host CLIs and credentials are not assumed to exist on developer machines. Aggregation requires complete ordered evidence from exactly one successful job per required host in the same workflow run and attempt.

## Host contract

The release claim is about enforced edits and a verifiable review. It does not claim identical shutdown semantics.

| Host | Qualified install/removal | Router/reviewer contract | Stop behaviour |
| --- | --- | --- | --- |
| Claude Code 2.1.337 (pin the version actually run) | Marketplace candidate revision, project scope; remove the same project plugin | namespaced `/frontend-craft:craft`; packaged reviewer and Claude hook events | Claude may veto stop when its Stop hook is active |
| omp 19.4.9 (pin the version actually run) | project-owned candidate package/profile; remove that project registration | registered runtime extension and reviewer mechanism | end verdict is observable; no host veto is claimed |
| Pi 1.6.0 (pin the version actually run) | project-scoped package source; restart after install; remove package | declared `pi.extensions` runtime adapter and reviewer mechanism | end verdict is observable; no host veto is claimed |
| Codex CLI 0.157.1 (pin the version actually run) | blocked pending proof of project-scoped install | generated `.codex/agents` are packaged, but advisory mirrors are not qualification evidence | blocked; no veto or review evidence is claimed |

For every qualified lane, the report records the exact host version, artifact identity, install scope, router entry, reviewer spawn identity, policy reason, before/after hashes, and uninstall/isolation result. A host-specific driver may report `unavailable`; it must never turn missing native capabilities into a synthetic pass.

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

`bin/frontend-craft doctor --harness all` inspects on-disk wiring, not a live process: `loaded: unknown` is not proof of enforcement. The Pi/OMP adapters cover native bash/write/edit calls and Agent/Task reviewer spawns. Multi-target edits are rejected before execution because the shared policy contract is single target, with multiple hunks allowed for that target. Conflicting top-level `path`, `filePath`, and `file_path` aliases are also rejected before the runtime; aliases that resolve to the same target are normalized while retaining each nested target field. Successful and failed Agent/Task results both reach the runtime bridge as `post_tool` or `post_tool_failure`; only a successful correlated result can satisfy reviewer completion. Their lifecycle callbacks report a failed verification; unlike Claude Stop they cannot veto shutdown.

One-shot process budget: 20 ms mean for a no-op on a local filesystem. On this Linux amd64 checkout the first invocation took 6.71 ms (OS cache not flushed); 100 and 500 warm calls averaged 5.27 and 4.55 ms respectively. Closed-gate Bash snapshots depend on repository size and are outside the no-op budget.

Claude continues to use `.claude-plugin/` and `hooks/hooks.json`; the cross-host package does not replace that integration.
