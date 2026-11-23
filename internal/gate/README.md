# gate

The gate: whether it is shut, and what a write is allowed to do.

Phase 2

## The two gates

| Gate | Closed until |
|---|---|
| the spec gate | `spec.md` is approved |
| the scenarios gate | `scenarios.md` is approved |

A source file is governed by the spec gate; a test file by the scenarios
gate. The gates apply on the `task` and `project` routes — a `quick` request
carries no rule, so it has no spec and no gate.

## How the state is read

`Compute(store)` reads the repository and answers the question "is the gate
shut?".

- No spec at all → no gate. There is nothing to enforce.
- A spec that nobody approved → the gate is shut. The route in an
  unapproved spec is **not** trusted: the agent wrote that file, and a file
  the agent wrote must not be able to open the gate.
- A spec that was approved and has not changed → the source gate is open.
- The scenarios approval carries the spec's digest, so a spec edited after
  the scenarios were approved closes the scenarios gate too.
- A spec directory with no `ACTIVE` pointer is still a spec. Removing the
  pointer is not a way out.

## The file classification

`ClassifyPath(path)` says what a path is: a source file, a test file, a file
in the plugin's own namespace (`.claude/fe/`), or none of those.

A test file is a file named `*.test.*` or `*.spec.*`, a file named
`test_*.py`, or a file under `test/`, `tests/`, `__tests__/`, `e2e/`,
`spec/` or `specs/`.

The list of source extensions is the default. Phase 3 replaces it with the
extensions the detected stack pack declares.

## The policy

`CheckWrite` and `CheckBash` answer the same question in two shapes:

| The write | While the gate is shut |
|---|---|
| a source file | refused |
| a test file | refused (until the scenarios are approved) |
| a file in `.claude/fe/` | allowed — the agent must be able to write the spec |
| a file outside the repository | allowed |
| a read-only command | allowed |
| an allowlisted command | allowed |
| a known write to a governed file | refused |
| a known write to anything else | allowed |
| an unknown command | refused |
| a command the scanner cannot read | refused |

The last two are the deliberate exception to the fail-open rule: a command
the scanner cannot reason about might be a write.

## The allowlist

`.claude/fe/config.json` is the developer's:

```json
{ "allow_commands": ["docker", "docker build"] }
```

An entry matches the command's name, or the beginning of its text. The file
belongs to the developer: the approval hook refuses the agent writing it,
because an allowlist the agent can edit is not an allowlist — it is a way
around the gate.
