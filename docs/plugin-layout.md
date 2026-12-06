# Plugin layout

What each directory holds, and the phase that fills it. The task list is
[`TASKS.md`](../TASKS.md); the design is [`PLAN.md`](../PLAN.md).

| Path | Holds | Phase |
|---|---|---|
| `cmd/frontend-craft/` | The one entry point. Everything else is a package under `internal/`. | 0 |
| `internal/hookproto/` | The hook contract: the three-channel decision, the fail-open wrapper, the hook registry. | 0 (registry), 1 (protocol) |
| `internal/state/` | Atomic JSON state under `.claude/fe/state/`: session, approvals, reviews, findings, trace. | 1 |
| `internal/spec/` | Parsing `spec.md`, `scenarios.md`, `tasks.md`; the criterion-ID rule; the trace matcher. | 1 |
| `internal/gate/` | Gate-shut computation, source vs. test classification, the Gate A and Gate B verdicts. | 2 |
| `internal/shellscan/` | The Bash write-effect scanner. The riskiest module in the plan. | 2 |
| `internal/stack/` | Pack loading, stack detection per directory, check resolution. | 3 |
| `internal/lens/` | The lens floor computed from the changed paths. | 4 |
| `internal/ui/` | The board's JSON model. | 6 |
| `internal/cli/` | The command surface. Hand-rolled: no third-party dependencies. | 0 (grows each phase) |
| `internal/version/` | The build identity, set by `-ldflags` at release time. | 0 |
| `hooks/hooks.json` | The wiring. Every hook points at `bin/frontend-craft hook <name>`. | 0 |
| `hooks/mod/craft.tsx` | The board renderer, in TypeScript/TSX because Claude Code's mod API requires it. It reads `frontend-craft ui-state`; it enforces nothing. | 6.2 |
| `stacks/` | One pack per stack: `stack.json` and `lenses.md`. Five ship: nuxt, next, vue, react, angular. | 3 |
| `lenses/` | The eight generic lenses: spec, style, component, accessibility, state, performance, security, logic. | 4 |
| `skills/` | The skills the workflow loads. `craft` is the router. | 5 |
| `standards/` | The vendored standards, layered under the project's own `aidocs/`; `frontend-craft std` reads the effective set. | 5 |
| `commands/` | The slash commands. | 5 |
| `agents/` | The reviewer, the deep-reviewer, the coder. | 4 |
| `bin/` | The four committed platform binaries and the `frontend-craft` shim that execs the right one. | 0 |
| `tests/` | Integration tests: a synthetic repository going through a full task. | 2 |
| `evals/` | Behaviour evals, run with and without the plugin. | 7 |
| `docs/` | This file and what follows it. | 0 |

## Two directories that look empty on purpose

`commands/` holds the Phase 5 slash-command definitions. It cannot carry a
`README.md`: Claude Code loads every `.md` in `agents/` and `commands/` as an
agent or a command definition, so a placeholder note would register a bogus
agent named `README`. `claude plugin validate` warns about exactly that.

`agents/` held the same `.gitkeep` until Phase 4, and now holds the three
agent definitions: `reviewer.md`, `deep-reviewer.md` and `coder.md`. They
carry the same rule: every `.md` in that directory is an agent.

## The namespaces the plugin owns

Inside a host repository, `frontend-craft` owns:

```
.claude/fe/
├── state/       session, approval, reviews, findings, trace
├── specs/       ACTIVE, and <YYYY-MM-DD>-<slug>/{spec,scenarios,design,tasks,log}.md
├── snapshots/
└── backups/
```

`craft-workflow` owns `.claude/craft/` and `.claude/specs/`. The namespaces stay
separate so two plugins never fight over one active spec.
