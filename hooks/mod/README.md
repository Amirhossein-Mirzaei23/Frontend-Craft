# frontend-craft board mod

`craft.tsx` is the planned TypeScript/TSX entry point for the board. It is
TypeScript/TSX because the Claude Code mod API requires that language; the
engineering engine, state model, and gate enforcement remain in Go.

The board is a renderer only. It accepts the versioned JSON printed by
`frontend-craft ui-state` (`frontend-craft/ui-state/v1`), renders the live
active spec, criteria, scenarios, Gate A, Gate B, findings, and cost field, and
never writes state files or repository files. Missing, malformed, or
unsupported values render as `unknown`/`unavailable`; they are not treated as
passing evidence. It does not enforce gates and does not replace the Go hooks.

## Actions

The renderer exposes host callbacks rather than importing a private or
unsupported Claude runtime:

- `o` requests the active spec files (`spec.md`, `scenarios.md`, `design.md`,
  and `tasks.md`) through the host's file-opening mechanism.
- `a` requests the existing developer approval workflow. The host must invoke
  `frontend-craft approve`; it must not write approval state or bypass
  `protect-approval`.
- `7` requests the host theme picker.
- `d` requests adjudication for the selected finding, or the first blocking
  finding when none is selected. The host must invoke
  `frontend-craft review adjudicate <id> ...`; it must not edit JSON. Finding
  adjudication and spec approval remain developer-only actions.
- `refresh` is an optional host callback used after an action to re-run
  `frontend-craft ui-state` and render the new evidence.

The callbacks are intentionally dependency-injected. The installed local
Claude Code CLI (`claude plugin validate`) currently exposes plugin manifests,
hooks, commands, skills, and agents, but no public TSX mod/board runtime or
supported action API. Consequently this repository does not invent imports,
subprocess APIs, lifecycle handlers, or a fake mod host. `craft.tsx` is
statically usable as the renderer contract and will be bindable when Claude
Code ships a supported mod runtime. Runtime rendering and keyboard actions are
not exercised locally until that API exists.

## Validation and loading

Validate the plugin and the source with the repository's available tooling:

```sh
claude plugin validate .
bun build --no-bundle hooks/mod/craft.tsx --outfile /tmp/frontend-craft-board.js
```

There is no supported local command to load `hooks/mod/craft.tsx` into Claude
Code today. Do not claim visual or runtime success from plugin validation: it
checks the plugin package, not board rendering. When a Claude Code mod runtime
becomes available, its documented loader should bind the callbacks above and
refresh from `frontend-craft ui-state` rather than adding state or gate logic to
the board.
