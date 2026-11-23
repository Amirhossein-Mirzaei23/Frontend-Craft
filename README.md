# frontend-craft

A spec-driven engineering workflow for frontend work, as a Claude Code plugin.

It gives frontend work (Nuxt, Next.js, Vue, React, Angular) the same discipline
`craft-workflow` gives backend work: a written spec the developer approves
before code exists, criterion-to-test traceability, two gates, and review lenses
that route by what the diff actually touches.

> **Status: Phase 2 (the gates).** The plugin is wired and the binary ships;
> the spec gate now enforces itself, the stack packs and the board arrive in
> later phases. See [`TASKS.md`](./TASKS.md) for the plan and
> [`PLAN.md`](./PLAN.md) for the design.

## Install

```bash
/plugin marketplace add amirtlbyn/frontend-craft
/plugin install frontend-craft@craft
```

The `craft` marketplace holds both plugins: `frontend-craft` for frontend work,
`craft-workflow` for backend work. **Install one per repository** — a repository
should use one plugin or the other, not both (D4 in [PLAN.md](./PLAN.md)).

## Use

```
/frontend-craft add a health-check page
```

The plugin detects the stack on first use and writes nothing to the host
repository until a spec starts.

## The workflow so far

Phase 0 shipped the plugin and the binary. Phase 1 shipped the spec core.
Phase 2 shipped the gates:

```bash
frontend-craft spec new health-check --title "Add a health check page"
# write the spec, then have the developer approve it
frontend-craft approve
frontend-craft spec status
frontend-craft spec trace
```

`approve` is a human action. It refuses a spec with an open question — the
agent must ask, not assume — and it binds the approval to the SHA-256 of
`spec.md`. Edit the spec afterwards and the state turns to `stale`: the gate
shuts until the developer approves the change.

`spec trace` maps every acceptance criterion to the test that names it. A
criterion with no test fails the trace, and a criterion with two is a warning:
a criterion that needs two tests is usually two criteria.

### The gates

While the spec is not approved, no **source** file is written; while the
scenarios are not approved, no **test** file is written. The hooks enforce it
on the Write and Edit tools and on the shell:

- `gate-spec` refuses a source file, a test file, and a shell command that
  might write — `rm src/Button.tsx`, `npm install`, `node -e "…writeFile…"`.
  `npm test`, `git status` and the rest of an ordinary working day pass
  through untouched.
- `protect-approval` refuses the agent running `frontend-craft approve`,
  writing the state files, editing the allowlist, or setting
  `CRAFT_FRONTEND_HOOKS=off`.
- `protect-human-owned` refuses an edit to a `*.human.md` file and reports
  the rule the human owns.
- `gate-bash-after` diffs the repository after a Bash call and reports a
  source or test file that changed while the gate was shut.

A command the plugin genuinely cannot prove is safe can be allowlisted by the
developer in `.claude/fe/config.json`:

```json
{ "allow_commands": ["docker", "docker build"] }
```

The file belongs to the developer: the agent may not write it.

## Build

```bash
make build       # the host binary into bin/
make binaries    # all four release platforms into bin/
make check       # gofmt, go vet, go test, build
make doctor      # report the plugin's own wiring
```

There are no third-party Go dependencies. Everything is stdlib, because a hook
binary that pulls a dependency tree is a hook binary that breaks on a user's Go
version or a yanked module.

## Distribution

A plugin is a cloned git directory, so the binary must already be on disk. The
four platform binaries are **committed** in `bin/`, and `bin/frontend-craft` is a
POSIX shim that resolves `uname` to the right one and execs it. The GitHub
Release holds the same artifacts, so an update can replace the committed copy
without a reinstall.

The cost is real: roughly 25–35 MB of binaries in the git history. The plan
records the alternative (a download-on-first-use shim) and why it was rejected —
it needs network access at install time and breaks in air-gapped setups.

## Namespaces

`craft-workflow` owns `.claude/craft/` and `.claude/specs/`. This plugin owns
`.claude/fe/` and `.claude/fe/specs/`. The namespaces stay separate, so the two
plugins never collide on one active spec. The spec *file format* is identical,
so a developer reads one and knows the other.

The kill switch is `CRAFT_FRONTEND_HOOKS=off`, so it can never be confused with
`craft-workflow`'s `CRAFT_HOOKS=off`.

## License

MIT. See [LICENSE](./LICENSE).
