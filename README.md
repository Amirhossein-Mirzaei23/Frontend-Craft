# frontend-craft

A spec-driven engineering workflow for frontend work, as a Claude Code plugin.

It gives frontend work (Nuxt, Next.js, Vue, React, Angular) the same discipline
`craft-workflow` gives backend work: a written spec the developer approves
before code exists, criterion-to-test traceability, two gates, and review lenses
that route by what the diff actually touches.

> **Status: Phase 7 harness and integration work.** The plugin is wired, the binary ships, the
> spec gate enforces itself, the five stack packs are available, and the review routing
> decides which lenses a diff earns. The board renderer reads `frontend-craft ui-state`
> but does not enforce gates. The first thirteen skills now ship: `craft` (the router),
> `spec`, `component-design`, `state-management`, `styling-discipline`, `framework-data`,
> `frontend-testing`, `review-protocol`, `minimal-code`, `validation-discipline`,
> `test-discipline`, `debugging`, and `git-hygiene`. The five plugin standards now ship,
> including project layering through `frontend-craft std`; the Phase 5 slash commands
> now ship. See [`TASKS.md`](./TASKS.md) for the plan and [`PLAN.md`](./PLAN.md) for the design.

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

Phase 0 shipped the plugin and the binary. Phase 1 shipped the spec core. Phase 2 shipped
the gates. Phase 3 adds repository-aware stack detection and five validated packs.
Phase 4 adds the review routing and the second gate. Phase 5 has shipped the skills,
plugin standards, standards layering, and slash commands. Phase 6.1 adds the read-only
`frontend-craft ui-state` JSON model, 6.2/6.3 add the documented TSX board renderer,
and 6.4-6.6 add the implemented `component-gate` and `a11y-static` hooks with
whole-file, fail-open rule contracts. Phase 6.7-6.10 add explicit check tiers,
conditional builds, expiry, and developer-owned check overrides.

The skills that ship today:

| Skill | Loads when |
|---|---|
| [`craft`](./skills/craft/SKILL.md) | any frontend coding request — it classifies the route first |
| [`spec`](./skills/spec/SKILL.md) | writing, changing, approving, or tracing a spec |
| [`component-design`](./skills/component-design/SKILL.md) | creating or changing a component |
| [`state-management`](./skills/state-management/SKILL.md) | adding state, a store, a cache, or a form |
| [`styling-discipline`](./skills/styling-discipline/SKILL.md) | touching CSS, Tailwind, or a design-system primitive |
| [`framework-data`](./skills/framework-data/SKILL.md) | reading or writing data through the framework — server, client, cache, mutations |
| [`frontend-testing`](./skills/frontend-testing/SKILL.md) | choosing assertions, writing a test, deciding unit versus e2e coverage |
| [`review-protocol`](./skills/review-protocol/SKILL.md) | reviewing diffs and producing Gate B evidence |
| [`minimal-code`](./skills/minimal-code/SKILL.md) | keeping implementation within the approved contract |
| [`validation-discipline`](./skills/validation-discipline/SKILL.md) | selecting and recording meaningful checks |
| [`test-discipline`](./skills/test-discipline/SKILL.md) | keeping frontend tests contractual and isolated |
| [`debugging`](./skills/debugging/SKILL.md) | diagnosing failures from evidence to root cause |
| [`git-hygiene`](./skills/git-hygiene/SKILL.md) | preserving repository state and scoped diffs |

```bash
frontend-craft stack detect
frontend-craft stack checks
frontend-craft stack skills
frontend-craft stack paths
frontend-craft stack lens
frontend-craft std
frontend-craft std component_design_standards
frontend-craft ui-state [--cwd DIR] [--root DIR]
frontend-craft sync [--root DIR]
```

`frontend-craft runtime check` is the canonical JSON bridge used by the Pi and OMP
extensions in [`integrations/runtime/`](./integrations/runtime/). Install or link the
package with the host's package manager, then inspect `frontend-craft doctor --json`.
The runtime adapters enforce the same Go policy as Claude; the generated Codex/Hermes
mirrors remain advisory only.

`frontend-craft sync` generates `.agents/skills/`, `.codex/agents/`, and `AGENTS.md` from
this repository's `skills/` and `agents/` sources. `frontend-craft doctor` fails when
those generated files are missing or stale. Codex and Hermes do not run the Claude
hooks, so their mirrored workflow is prose-only and skipped gates do not block there.

The behaviour eval definitions can be checked without model credentials:

```bash
make validate-evals
```
A real comparison requires an explicit `FRONTEND_CRAFT_EVAL_RUNNER`; without one the
harness emits an auditable unavailable report rather than synthetic scores.


The Phase 5 slash commands are `craft`, `spec`, `gate-a`, `review`, and `standards`.
They load the existing skills and agents, orchestrate the implemented CLI surface,
and keep developer-only approval and adjudication actions with the developer.

Detection inspects the repository root and two directory levels below it. A directory can
match more than one pack; the primary pack uses priority `nuxt` 90, `next` 85, `angular`
80, `vue` 75, and `react` 70, while lower-priority matches remain visible as secondary
packs. `stack checks` prints each command and the evidence that selected it. Missing or
ambiguous lockfiles leave `{pm}` commands unresolved instead of guessing.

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
- `agent-gate` records every agent the plugin lets run, so a review round
  cannot be faked, and refuses a cheap model for a coder when the spec
  carries `Risk: high`.
- `component-gate` and `a11y-static` enforce new component and accessibility rules
  while allowing existing-file edits and failing open when evidence is unavailable.
- `verify-gates` refuses to end a session whose Gate A or Gate B evidence is
  missing: no recorded checks, no criterion trace, no review round, lenses
  that do not cover the floor, or a confirmed finding waiting for a ruling.

A command the plugin genuinely cannot prove is safe can be allowlisted by the
developer in `.claude/fe/config.json`:

```json
{ "allow_commands": ["docker", "docker build"] }
```

The file belongs to the developer: the agent may not write it.

### The lenses and Gate B
The diff decides which lenses the review has to cover:

```bash
frontend-craft lens floor        # the lenses this diff earns
frontend-craft lens list         # the eight lenses and their severity ceilings
frontend-craft lens show spec    # one lens file
```

The floor is computed from the committed, the uncommitted and the untracked
paths, matched against the paths map of the pack that owns each path. A
component earns `spec`, `style`, `component` and `accessibility`; a checkout
page earns `security` and `logic` on top; a spec with `Risk: high` adds
`logic` and `security` whatever the diff touches. The eight lenses live in
[`lenses/`](./lenses), and each stack pack adds its own traps in
`stacks/<stack>/lenses.md`.

The reviewer records what it found, and the recording is the evidence:

```bash
frontend-craft review record --agent reviewer --lenses spec,component \
  --finding '{"id":"F-1","lens":"component","severity":"critical","status":"confirmed","title":"the input is uncontrolled when no value is passed"}'
frontend-craft review status
```

A confirmed finding of severity critical or high holds the end of the session
until the **developer** rules on it — `frontend-craft review adjudicate F-1
--status accepted --note "…"` — and the agent is refused that command, the
same way it is refused the approval.

The Stop hook enforces the two gates once the spec **and** the scenarios are
approved. Before that, the work cannot legitimately be finished, and the
session belongs to the developer: a gate that locks the agent out of its own
turn is a gate people turn off.

The three agents in [`agents/`](./agents) do the work: `reviewer` and
`deep-reviewer` review a diff against the floor, `coder` implements a spec
and records the checks.

```bash
frontend-craft check --label tests -- npm test
```

records the exit code of a command. A check that is not recorded is a check
that did not happen, however green it was in the output. Checks are classified as
`required`, `conditional`, or `deep`; route/API diffs require `build`, while deep
checks stay outside Gate A unless `.claude/fe/config.json` promotes them.

## Build

```bash
make build       # the host binary into bin/
make binaries    # all four release platforms into bin/
make check       # gofmt, go vet, go test, build
make doctor      # report the plugin's own wiring
```

See [`docs/runtime-enforcement.md`](./docs/runtime-enforcement.md) for Pi/OMP
installation, event coverage, trust, disable, and security-boundary details.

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

## Model provider

This repository talks to no model API of its own. When you want the coding
agent to run on [Numes](https://numes.ai) instead of its default provider, the
provider lives in the agent's own configuration, not in this repository:

```yaml
# ~/.omp/agent/models.yml
providers:
   numes:
      baseUrl: https://api.numes.ai/api/v1
      api: openai-completions
      apiKey: NUMES_API_KEY # the name of an environment variable, not a key
      authHeader: true
      discovery:
         type: openai-models-list # GET {baseUrl}/models, the live catalogue
         injectV1: false # baseUrl already ends in /api/v1
      compat:
         supportsStore: false # the API rejects store
         supportsDeveloperRole: false # instructions go as a system message
         supportsReasoningEffort: false # no effort on statically declared models
         maxTokensField: max_tokens
```

The key goes in `.env` at the repository root; it is gitignored, and
`.env.example` is the committed template.

```bash
cp .env.example .env
# paste the key from https://numes.ai/dashboard/keys after NUMES_API_KEY=
```

The agent reads `.env` from its launch directory, so a session started in this
repository picks the key up with no shell export. Numes model IDs are
`author/model` slugs, so a model is selected as `numes/openai/gpt-6-luna`;
`omp models find <substring>` lists what the key can reach.

## Namespaces

`craft-workflow` owns `.claude/craft/` and `.claude/specs/`. This plugin owns
`.claude/fe/` and `.claude/fe/specs/`. The namespaces stay separate, so the two
plugins never collide on one active spec. The spec *file format* is identical,
so a developer reads one and knows the other.

The kill switch is `CRAFT_FRONTEND_HOOKS=off`, so it can never be confused with
`craft-workflow`'s `CRAFT_HOOKS=off`.

## License

MIT. See [LICENSE](./LICENSE).
