# Plan — `frontend-craft`: a Go-based, spec-driven engineering workflow for frontend

**Status:** plan for a new standalone repository. Nothing in `craft-workflow` changes.
**Date:** 2026-11-23
**Reference implementation:** `craft-workflow` v0.11.0 (Python, this repo) — read for the
protocols and the discipline, not for the code.

---

## 1. Summary

Build a Claude Code plugin, written in Go, that installs into **any** repository and
gives frontend work (Nuxt, Next.js, Vue, React, Angular) the same spec-driven discipline
`craft-workflow` gives backend work: a written spec the developer approves before code
exists, criterion-to-test traceability, two gates, and lenses that route a review by
what the diff actually touches.

The Go choice is not cosmetic. Every hook fires on **every** `Write`, `Edit` and `Bash`
call. A Python interpreter start is ~30–50 ms per hook invocation; a Go binary is ~2–5 ms.
Over a session with a few hundred tool calls that is minutes of pure latency, and the
hooks are on the critical path of every single edit. Go also gives a **single static
binary** that a plugin directory can ship for every platform with no runtime dependency —
no "did the user have Python 3.10+?" question at install time.

| Decision | Choice | Why |
|---|---|---|
| Repository | New standalone Go repo (`frontend-craft`) | `craft-workflow` stays Python and untouched; no upgrade coupling |
| Scope of v1 | Frontend-focused core | Spec gate, SHA-256 approvals, scenarios gate, Gates A/B, review routing, CLI, 5 stacks. No backend stacks, no concurrency model, no profiles |
| Stack packs | All five written fresh | Per decision. `craft-workflow`'s pack schema is reused as a *concept*, not copied |
| Distribution | CI-built binaries committed to `bin/` + GitHub Releases | A plugin is a cloned directory: the binary must already be on disk |
| Base language | Go | Hook latency, static binary, single toolchain |

Four **product** decisions were taken on 2026-11-23 and are recorded with their
reasoning in §19: the component route boundary (D1), the conditional build check (D2),
Storybook-only visual testing (D3), and one-plugin-per-repository (D4).

**Naming:** the plugin, the binary and the repository are all `frontend-craft`, and it
sits beside `craft-workflow` in the same `craft` marketplace — the two names read as a
family. The kill switch is `CRAFT_FRONTEND_HOOKS=off` so it can never be confused with
`craft-workflow`'s `CRAFT_HOOKS=off`.

---

## 2. What already exists (read this before writing anything)

This plan is **not** greenfield thinking. `craft-workflow` already solves the hard parts
of the discipline, and it is the reference for every protocol below.

| Asset | Location | Size | Reuse |
|---|---|---|---|
| Spec-driven engine (state, gates, approvals) | `scripts/craft_state.py` | 2,788 lines | **Re-implemented in Go** (see §7) |
| Stack detection | `scripts/craft_stack.py` | 854 lines | **Re-implemented in Go** |
| 7 hooks | `scripts/gate_spec.py`, `gate_bash_after.py`, `protect_approval.py`, `protect_human_owned.py`, `agent_gate.py`, `verify_gates.py`, `session_context.py` | ~1,430 lines | **Re-implemented in Go** |
| CLI surface | `bin/craft-*` (12 commands) | ~6,500 lines | **Re-implemented in Go**, subset (§13) |
| Hook JSON protocol | `scripts/craft_state.py:2570–2680` | — | **Copied verbatim** (contract with Claude Code) |
| Spec file format | `skills/spec/templates/` | — | **Copied** (contract with the developer's habit) |
| Board mod (TSX) | `hooks/mod/craft.tsx` | — | **Rewritten**, frontend-flavoured |
| Frontend work in flight | branch `mrz/frontend-stack` | 12 commits, 4,515 insertions | **Not reused** (packs written fresh). Its `review.md` is still valuable — see §6.4 |

### 2.1 The `mrz/frontend-stack` branch — read it, don't copy it

It already adds `stacks/{nuxt,react,vue}/`, four skills (`component-design`,
`state-management`, `styling-discipline`, `nuxt-ssr-data`), three standards, two lenses
(`component`, `accessibility`), a `component_gate.py` hook and a build analyzer. **Its
packs are not being ported** — but three findings from its `review.md` are load-bearing
for this plan and are designed around explicitly:

1. **A gate must not deny a normal edit.** Its `component_gate.py` applied a
   "no-component-creation" rule to the `new_string` fragment of *any* `Edit`, so
   changing `<button/>` to `<button className="primary"/>` was denied. → **§9.3: every
   content rule is evaluated against the whole post-edit file, never a fragment.**
2. **A gate's code must match its docstring.** It promised to fire on raw hex "when the
   file otherwise uses none" and instead fired on any hex hit. → **§9.3: every rule
   states its precondition, and the test asserts the precondition.**
3. **Generated docs drift silently.** `AGENTS.md` still listed three gates when four
   shipped. → **§16: a `frontend-craft doctor` command fails CI when a generated file
   is stale.**

Also worth noting from that branch: it has **no `next` and no `angular` pack**, so the
two most-requested frameworks are net-new work in either direction.

### 2.2 What `craft-workflow` gets right, and we keep

- **Approval bound to SHA-256.** Change `spec.md` after approval → the gate shuts again.
- **Only the human approves.** The agent cannot run `craft-approve`, edit approval
  state, or set `CRAFT_HOOKS=off`. A hook denies all three.
- **Every hook fails open.** A crash, a malformed payload, or missing config → the write
  goes through. A gate that bricks a developer's editor gets uninstalled.
- **Shell writes count.** `sed -i`, `cat >`, `tee` are caught, and a file changed while
  the gate was shut must be restored before the session may stop.
- **A recorded check expires when the code changes after it ran.** A green check from
  before the last edit is not evidence.
- **Writing the code is not done. Passing the tests is not done either.**

---

## 3. Goals and non-goals

### Goals

1. A plugin that installs into any repository and **detects** which frontend stack it
   holds, per directory in a monorepo.
2. A **spec gate** that blocks source and test writes until a human approves a written
   spec, hash-bound so a spec edit re-opens the gate.
3. **Criterion traceability**: every acceptance criterion has exactly one test that
   names its ID; `frontend-craft trace` proves the mapping.
4. **Two gates** derived from the spec: A (spec verified — tests green, types clean,
   lint clean) and B (review green — routed lenses ran, no open Critical/High).
5. **A review lens set written for frontend**: component contracts, accessibility,
   state, SSR/hydration, performance, security.
6. **One static Go binary** doing all of it, with no runtime dependency.
7. **Honest reporting**: if a check did not run, the workflow says `blocked`, never `done`.

### Non-goals for v1

- Backend stacks (Django, FastAPI, Go, Java, PHP). The Go engine can host them later;
  v1 ships frontend only.
- The concurrency-readiness model (`craft-workflow`'s `concurrency` skill). Frontend
  equivalents are a different problem and are not in v1.
- Standards *profiles* (shared profile directories). v1 ships one plugin layer plus
  per-project `aidocs/` override.
- Codex / ZCode / Hermes mirrors. The skill mirror is generated by the same trick
  `craft-workflow` uses, but v1 ships Claude Code only. The mod is TypeScript — that is
  a Claude Code requirement, not a language choice, and it does not change the Go base.
- A visual-diff service (Chromatic-style). **Decided:** Storybook's test-runner is the
  whole of v1's visual and component-testing story — local, no API token, no hosted
  service. Play functions run as part of the ordinary test suite.

### 3.1 Route classification for frontend (decided)

The backend's rule is "a `quick` request that touches money, auth, migrations,
concurrency, or an external contract is promoted to `task`". Frontend needs its own
list, and it needs one that a model can apply without guessing.

**Decided: a component needs a spec only when it carries a rule.**

A component that carries *nothing but presentation* stays on the `quick` route. A
component is promoted to `task` the moment it carries any of these:

| The component carries | Why it cannot be `quick` |
|---|---|
| A **props contract** that other code depends on | The contract is an interface; a spec names it and pins it |
| **Own state** (local, store, or server state) | State has transitions and failure paths the spec must name |
| An **accessibility requirement** (role, name, keyboard behaviour) | A11y is a criterion with an observable outcome |
| A **route, layout, or server boundary** integration | SSR/CSR boundaries are a correctness and security boundary |
| A **visual** contract that other components match | The design system treats it as an interface |

Everything else — a presentational component with one prop, a wrapper, a layout that
renders static markup — is `quick`.

The frontend promotion list, in full. Any one of these forces at least `task`:

- An authentication, authorization, session, or token path.
- A payment, checkout, billing, or money path.
- A route, middleware, proxy, or redirect rule.
- An SSR / CSR boundary: a server component, a server action, a Nitro server route,
  or data that crosses the boundary.
- A change to an API contract the frontend consumes.
- i18n, SEO metadata, or a sitemap/robots rule.
- A form that mutates data, or any new async mutation path.
- A change to a shared component that more than one route uses.

And these force `project` (multi-session, or a design question to settle first):

- A change to the rendering model (SPA to SSR, SSR to static, adding streaming).
- A state-management migration (Redux to Zustand, Pinia to X, adding a query cache).
- A design-system change that touches more than one application.
- A performance rework with a measurable budget attached.

**This table is the single most-read artifact in the plugin.** It has to be right, and
it has to be *readable by a model*, not clever. Phase 5 writes 15–20 worked examples
of the table — one line each, showing the request and the route it takes — and the
`craft` skill carries the table verbatim. The eval cases `routes-quick-typo`,
`routes-task-component` and `routes-promote-auth` measure it against the base model.

---

## 4. Target architecture

```
┌───────────────────────────────────────────────────────────────┐
│ Host repository (any project)                                │
│   .claude/fe/                     ← this plugin's state      │
│     specs/ACTIVE, specs/<date>-<slug>/{spec,scenarios,design,│
│                                      tasks,log}.md            │
│     state/{session,approval,reviews,findings,trace}.json      │
│     snapshots/, backups/                                     │
│   src/, app/, components/, pages/, e2e/…   ← the real code   │
└───────────────────────────────────────────────────────────────┘
        ▲ hooks.json calls        ▲ CLI calls        ▲ mod reads
        │                        │                  │
┌───────┴────────────────────────┴──────────────────┴───────────┐
│ frontend-craft (single Go binary, ~6–9 MB per platform)      │
│                                                               │
│  hook gate-spec │ gate-bash-after │ protect-approval │       │
│  protect-human-owned │ agent-gate │ verify-gates │            │
│  session-context                                          │
│                                                               │
│  cmd: spec │ approve │ scenarios │ check │ stack │ ui-state  │
│        │ doctor │ sync │ statusline                            │
└───────────────────────────────────────────────────────────────┘
        ▲ reads
┌───────┴───────────────────────────────────────────────────────┐
│ Plugin directory (this repo)                                  │
│  stacks/{nuxt,next,vue,react,angular}/{stack.json,lenses.md} │
│  skills/  standards/  commands/  agents/  config/             │
│  bin/frontend-craft-<os>-<arch>  (committed, CI-built)       │
└───────────────────────────────────────────────────────────────┘
```

**One binary, three faces.** The same executable is the hook, the CLI, and the data
source for the board mod. `frontend-craft hook gate-spec` reads a JSON payload on stdin
and writes a decision; `frontend-craft spec trace` is a subcommand; `frontend-craft
ui-state` prints the JSON the mod renders. One build, one version, no drift.

### 4.1 Namespace isolation

`craft-workflow` owns `.claude/craft/` and `.claude/specs/`. This plugin owns
**`.claude/fe/`** and **`.claude/fe/specs/`**.

Rationale: `craft-workflow` owns `.claude/craft/` and `.claude/specs/`. If this plugin
used the same paths, two plugins sharing `.claude/specs/ACTIVE` would fight over one
active spec. Separate namespaces make coexistence *possible*; the spec *file format*
stays identical, so a developer reads one and knows the other.

**Decided: coexistence is supported, but the supported model is one plugin per
repository.** The docs will say plainly that a repository should use `frontend-craft`
*or* `craft-workflow`, not both. Two plugins in one repo means two sets of gates, two
spec directories, two boards, and a developer who has to remember which is enforcing
what — more ceremony than discipline.

This is a decision about the *default*, not about the code. The namespaces stay
separate, so a team that genuinely needs both (a Django API with a React admin) can
run them, and nothing collides. But v1 does **not** ship a coexistence integration
test, and the README does not advertise running both. If a team does it, they own the
coordination. Revisit only if someone asks for it.

---

## 5. Repository layout of the new project

```
frontend-craft/
├── go.mod                          module github.com/<owner>/frontend-craft
├── Makefile
├── .goreleaser.yaml                builds + signs the binaries
├── .claude-plugin/
│   ├── plugin.json                 manifest, userConfig (theme, gate_question…)
│   └── marketplace.json            marketplace entry
├── hooks/
│   ├── hooks.json                  points every hook at bin/frontend-craft
│   └── mod/                        Claude Code mod (TSX) — the board
├── cmd/
│   ├── frontend-craft/main.go      the single entry point
│   └── ...
├── internal/
│   ├── hookproto/                  payload read/write, decision protocol
│   ├── state/                      session, approvals, reviews, findings, snapshots
│   ├── spec/                       spec.md parsing, criteria, scenarios, trace
│   ├── gate/                       gate logic: spec gate, Gate A, Gate B
│   ├── stack/                      pack loading, detection, per-directory owner
│   ├── lens/                       lens routing (the floor) from changed paths
│   ├── shellscan/                  Bash write-effect scanner  ← riskiest module
│   ├── ui/                         ui-state JSON for the mod
│   └── cli/                        cobra-free hand-rolled CLI (no deps)
├── packs/  → installed to stacks/  (see §8)
├── skills/                         the skills the workflow loads
├── standards/                      the vendored standards
├── commands/                       slash commands
├── agents/                         reviewer, deep-reviewer, coder
├── bin/                            committed binaries (CI-built)
├── tests/                          Go integration tests
├── evals/                          behaviour evals (billed runs)
└── docs/
```

**No third-party Go dependencies.** Everything — JSON, glob matching, CLI parsing, table
rendering — is stdlib. A hook binary that pulls a dependency tree is a hook binary that
breaks on a user's Go version or a yanked module. `path.Match` covers the glob needs
(`*` crossing separators is the only gap; a tiny segment matcher fixes it).

---

## 6. The Go engine

### 6.1 Package responsibilities

| Package | Responsibility | Rough size |
|---|---|---|
| `hookproto` | Read stdin JSON, write the three-channel decision (JSON + stderr + exit 2), fail-open wrapper | ~250 lines |
| `state` | Atomic JSON read/write under `.claude/fe/state/`, SHA-256 digests, approvals, sessions, snapshots, backups | ~900 lines |
| `spec` | Parse `spec.md` (criteria table, `Risk:`, unanswered questions), `scenarios.md`, `tasks.md`; the trace matcher | ~800 lines |
| `gate` | Gate-shut computation, source vs. test file classification, Gate A and Gate B verdicts | ~600 lines |
| `stack` | Load packs, detect stacks per directory, resolve checks, skills, standards, risk paths | ~700 lines |
| `lens` | Compute the lens floor from a diff (committed + uncommitted + untracked) | ~400 lines |
| `shellscan` | Parse a Bash command; find the files it can write | ~700 lines |
| `ui` | The board's JSON model | ~300 lines |
| `cli` | The command surface | ~1,200 lines |

Total engine: **~5,900 lines of Go**, plus ~800 lines of tests.

### 6.2 The hook protocol (copied from `craft-workflow`, it is Claude Code's contract)

Claude Code invokes a hook as a subprocess, writes a JSON payload to its **stdin**, and
reads **stdout**, **stderr** and the **exit code**.

| Decision | stdout | stderr | exit |
|---|---|---|---|
| allow | *(nothing — silence keeps the normal permission system in force)* | — | `0` |
| deny (PreToolUse) | `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"…"}}` | the reason | `2` |
| block (Stop) | `{"hookSpecificOutput":{"hookEventName":"Stop","decision":"block","reason":"…"}}` | the reason | `2` |
| report (PostToolUse) | `{"decision":"block","reason":"…"}` | the reason | `2` |
| warn | `{"systemMessage":"…"}` | — | `0` |

Three channels on purpose: each is sufficient alone, and together they survive a change
in any single one.

**Fail-open is a hard invariant.** Every hook wraps its decision in a recoverer that
returns *allow* on any panic, malformed payload, or unreadable config. A gate that
locks a developer out of their editor gets uninstalled, and the whole enforcement
premise collapses with it. The one deliberate exception: a Bash command whose text
cannot be parsed is **denied** while the gate is shut, because that command might be a
write.

### 6.3 The seven hooks

| Hook | Event | Rule |
|---|---|---|
| `gate-spec` | PreToolUse Write/Edit/MultiEdit/NotebookEdit/Bash | On `task`/`project`: no **source** file written until `spec.md` is approved; no **test** file until `scenarios.md` is approved. Bash writes are classified too. |
| `gate-bash-after` | PostToolUse + PostToolUseFailure (Bash) | Diffs the repo against the pre-call snapshot; a file changed while the gate was shut must be restored before the session may stop. |
| `protect-approval` | PreToolUse Write/Edit/Bash | The agent may not run `frontend-craft approve`, write state files, set `CRAFT_FRONTEND_HOOKS=off`, or disable hooks. |
| `protect-human-owned` | PreToolUse Write/Edit | No agent edits a `*.human.md` file. It reports the fragment and lets the human decide. |
| `agent-gate` | PreToolUse Agent/Task | Records reviewer spawns (so Gate B cannot be faked); refuses a cheap model for a coder on `Risk: high`. |
| `verify-gates` | Stop | Refuses a `done` or Gate-A claim that the recorded checks, the trace, and the review do not support. |
| `session-context` | SessionStart | Prints where the active spec stands, so a new session resumes instead of re-exploring. |

Plus two frontend-specific hooks (§9).

### 6.4 The shell scanner — the riskiest module

`craft_state.py`'s scanner is ~600 lines of Python and the part most likely to harbour
bugs. The Go port gets a **narrower job** and a **conservative default**:

- Tokenise with a small shell lexer: quoting (`'`, `"`, backslash), `$( )`, backticks,
  here-docs, `;`/`&&`/`||`/`|`/newline separators, and `VAR=value` prefixes.
- Classify each simple command: **read-only**, **write-known** (has a target), or
  **unknown**.
- Write-known commands: `tee`, `rm`, `touch`, `mv`, `cp`, `ln`, `truncate`, `install`,
  `dd`, `sed -i`, `perl -i`, `patch`, `git checkout/restore/apply/clean`, plus shell
  redirections `>`/`>>` and `noclobber`-style edge cases.
- Unknown commands while the gate is shut → **deny**, with a message naming the command
  and the restore recipe. The developer can allowlist a command in
  `.claude/fe/config.json` if it is genuinely safe.
- Interpreter invocations (`node -e`, `python -c`, `bash -c`) → deny unless the
  command text contains no write form.

Two properties matter more than coverage: **no false allows** (a missed write is a
broken gate) and **no false denies on normal work** (a gate that blocks `npm test` is
unusable). The test suite therefore asserts both directions for every command class.

---

## 7. State on disk

Same contract as `craft-workflow`, different namespace.

```
<repo>/.claude/fe/
├── state/
│   ├── session.json      {route, session_id, spec, base, checkpoint_command, checks[], started_at}
│   ├── approval.json     [{kind:"spec"|"scenarios", spec, sha256, spec_sha256, approved_at, approved_by:"developer"}]
│   ├── reviews.json      [{session_id, lenses[], findings[], at}]
│   ├── findings.json     [{id, lens, severity, status:"confirmed"|"rejected"|"open", …}]
│   └── trace.json        cached criterion→test mapping
├── specs/
│   ├── ACTIVE            one line: the active spec directory name
│   └── <YYYY-MM-DD>-<slug>/
│       ├── spec.md       WHAT and WHY. Approved once, bound to SHA-256.
│       ├── scenarios.md  Given/When/Then per criterion. Approved second.
│       ├── design.md     HOW. project route only.
│       ├── tasks.md      Sessions, models, the checkpoint.
│       └── log.md        Append-only: gates, reviews, spec deltas.
├── snapshots/<tool-use-id>.json
└── backups/<sha256>
```

Writes are **atomic** (write temp → `fsync` → `rename`) — a hook that dies mid-write
must not leave a truncated `session.json` that breaks every later hook.

### 7.1 The spec format

`spec.md` keeps `craft-workflow`'s shape exactly, because it is the developer's habit
and the format is good:

```markdown
# SPEC: {title}

Key: {key} · Route: {route} · Risk: low
Created: {date}

## Problem
## Non-goals
## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| CUI-1 | WHEN the cart is empty, THE CartPage SHALL render an empty-state message. | BUSINESS RULE | … |

Not tested, and why:
- <behavior> — FRAMEWORK BEHAVIOR

## Invariants
```

Rules the Go parser enforces:

- Criterion IDs match `^[A-Z][A-Z0-9]*-\d+$` (e.g. `CUI-1`, `PAY-12`).
- Every criterion needs **exactly one** test naming that ID → `trace`.
- `Risk: high` when the change touches **auth, payments, routing/middleware, SSR/CSR
  boundaries, i18n, SEO metadata, API contracts, or accessibility-critical flows**.
- A spec with an unanswered question is refused by `approve` (the agent must ask, not
  assume).

---

## 8. The stack pack schema (fresh, v2)

One pack per stack. A pack is the machine-readable answer to "what does frontend look
like in this project?" — detection, test discovery, check commands, risk paths, skills,
standards, lens notes.

```jsonc
{
  "id": "next",
  "label": "Next.js",
  "emoji": "▲",
  "language": "typescript",
  "priority": 80,                    // higher wins when two packs match

  "detect": {
    "any_file":     ["next.config.js", "next.config.mjs", "next.config.ts"],
    "any_dependency": ["next"]
  },

  "source_extensions": [".ts", ".tsx", ".js", ".jsx", ".mjs", ".mts"],
  "exclude_paths": [".next/", "out/", "node_modules/", "storybook-static/"],

  "tests": {
    "globs": ["**/*.test.{ts,tsx}", "**/*.spec.{ts,tsx}", "e2e/**/*.spec.ts"],
    "extensions": [".ts", ".tsx", ".js", ".jsx"],
    "e2e_globs": ["e2e/**/*", "tests/e2e/**/*", "playwright/**/*"],
    "id_rule": "Put the criterion ID first: it('CUI-1: given …, when …, then …', …)."
  },

  "checks": {
    "tests":  [{ "when_script": "test",  "run": "{pm} test" },
               { "when_dependency": "vitest", "run": "{pm} exec vitest run" }],
    "types":  [{ "when_script": "typecheck", "run": "{pm} run typecheck" },
               { "when_file": "tsconfig.json", "run": "{pm} exec tsc --noEmit" }],
    "lint":   [{ "when_script": "lint", "run": "{pm} run lint" },
               { "when_dependency": "eslint", "run": "{pm} exec eslint ." }],
    "format": [{ "when_script": "format:check", "run": "{pm} run format:check" },
               { "when_dependency": "prettier", "run": "{pm} exec prettier --check ." }],
    "build":  [{ "run": "{pm} exec next build" }],
    "e2e":    [{ "when_dependency": "@playwright/test", "run": "{pm} exec playwright test" }]
  },

  "paths": {
    "components": ["app/**/*.{tsx,jsx}", "components/**/*.{tsx,jsx}", "src/components/**/*"],
    "routes":    ["app/**/page.{tsx,jsx}", "app/**/route.{ts,js}", "app/**/layout.{tsx,jsx}"],
    "hooks":     ["**/use[A-Z]*.{ts,tsx}", "**/hooks/**/*"],
    "state":     ["**/store/**/*", "**/stores/**/*", "**/*.store.{ts,tsx}"],
    "styles":    ["**/*.css", "**/*.scss", "**/*.module.css", "tailwind.config.*"],
    "api":       ["app/api/**/*", "**/api/**/*", "**/server/**/*"],
    "auth":      ["**/auth/**/*", "**/middleware.{ts,js}", "**/proxy.{ts,js}"],
    "payments":  ["**/checkout/**/*", "**/payment/**/*", "**/billing/**/*"]
  },

  "skills":    ["component-design", "state-management", "styling-discipline", "framework-data"],
  "standards": ["component_design_standards", "frontend_performance_standards", "accessibility_standards"],
  "lenses":    "stacks/next/lenses.md"
}
```

`{pm}` resolves to the package manager detected from the lockfile: `pnpm-lock.yaml` →
`pnpm`, `yarn.lock` → `yarn`, `bun.lock`/`bun.lockb` → `bun`, `package-lock.json` → `npm`.

### 8.1 The five packs

| Pack | Detected by | Tests | Types | Lint | Build |
|---|---|---|---|---|---|
| **next** | `next.config.*` or dep `next` | `{pm} test` / `vitest run` | `tsc --noEmit` | `eslint .` (Next 16 dropped `next lint`) | `next build` |
| **nuxt** | `nuxt.config.*` or dep `nuxt` | `vitest run` (+ `--project nuxt`) | `nuxt typecheck` | `eslint .` (`@nuxt/eslint`) | `nuxt build` |
| **vue** | dep `vue` (and not `nuxt`), `vite.config.*` | `vitest run` | `vue-tsc --noEmit` | `eslint .` | `vite build` |
| **react** | dep `react` (and not `next`) | `vitest run` / `jest` | `tsc --noEmit` | `eslint .` | `vite build` |
| **angular** | `angular.json` or dep `@angular/core` | `ng test --no-watch --no-progress` | `tsc -p tsconfig.app.json --noEmit` | `ng lint` (`@angular-eslint/builder:lint`) | `ng build` |

Priority resolves overlaps: `nuxt` (90) > `next` (85) > `angular` (80) > `vue` (75) >
`react` (70). A Nuxt repo also contains `vue`; a Next repo also contains `react`. The
higher-priority pack owns the directory, and the lower one is available as a
*secondary* pack for a `components/` sub-directory that is plain Vue.

**Angular note (verified, November 2026):** Angular 21+ defaults to **Vitest** via the
`@angular/build:unit-test` builder; `ng test` is the command, with `--no-watch` for a
single run. Karma/Jasmine is still supported via `--test-runner=karma`. The pack
detects the runner from `angular.json` (`projects.*.architect.test.builder`) and emits
the matching command, so the pack works on Angular 17 through 21+.

**Next note (verified, November 2026):** `next lint` was **removed in Next 16**, and
`next build` no longer runs lint. The pack therefore never emits `next lint`; it emits
`{pm} exec eslint .` and requires ESLint 9+ (`eslint-config-next@16` requires ESLint 9;
ESLint 10 is supported from `eslint-config-next@16.4.0`).

**Nuxt note (verified, November 2026):** `nuxt typecheck` runs `vue-tsc` (or Golar);
`nuxt test` and `nuxt analyze` (experimental bundle analysis) exist; unit tests use
Vitest with `@nuxt/test-utils` providing a `nuxt` environment project, with plain unit
tests in `test/unit/` and Nuxt-runtime tests in `test/nuxt/`.

### 8.2 Detection depth

Detection runs at the repository root and **two directory levels below**, so a monorepo
gets one pack per service. Each pack owns the directories it was found in. A path is
attributed to the nearest owning pack; `frontend-craft stack` prints the map.

---

## 9. Frontend lenses

`craft-workflow` has six lenses written for Django. Frontend needs its own set.

| Lens | Severity ceiling | Covers |
|---|---|---|
| `spec` | High | Every criterion implemented and tested; nothing extra; non-goals held |
| `style` | Medium | Naming, component props shape, developer English, idiom of the stack |
| `component` | Critical | Props contract, controlled vs. uncontrolled, key stability, composition, render cost |
| `accessibility` | Critical | Roles and names, focus order, keyboard reachability, contrast, form labels, live regions |
| `state` | High | Where state lives, derived vs. duplicated state, stale closures, server/client state split, hydration-safe initialisation |
| `performance` | High | Re-render breadth, list virtualisation, bundle growth, lazy boundaries, image sizing, layout shift |
| `security` | Critical | `v-html`/`dangerouslySetInnerHTML`, client-exposed secrets, `NEXT_PUBLIC_`, open redirects, `postMessage`, unsafe URL construction, SSR data leakage |
| `logic` | Critical | State transitions, form validation, money maths, error and empty paths, race conditions in async UI |

**The lens floor** is computed from the changed paths, exactly as in `craft-workflow`:
each changed path is matched against a pack's `paths` map, and the matching lens is
required. `Risk: high` adds `logic` and `security` unconditionally. The reviewer cannot
go below the floor; it may add a lens the diff earns.

**Routing examples** (a Next.js diff):

| Changed path | Lens earned |
|---|---|
| `app/checkout/page.tsx` | `spec`, `style`, `component`, `state`, `security` (payments), `logic` (money) |
| `app/globals.css` | `style`, `performance` (a global stylesheet is a bundle cost) |
| `components/ui/Button.tsx` | `spec`, `style`, `component`, `accessibility` |
| `e2e/checkout.spec.ts` | `spec` (the test must prove the criterion) |

### 9.1 What each stack's `lenses.md` adds

A pack's `lenses.md` is the stack-specific addendum the reviewer reads on top of the
generic lens. Examples:

- **next** — RSC boundaries (`use client` placement, serialisable props across the
  boundary), Server Actions (`'use server'` mutation surface, auth inside the action),
  metadata API, `proxy.ts` vs the deprecated `middleware` convention, `next/image`
  sizing.
- **nuxt** — hydration mismatch causes (browser-only APIs in setup, `Date.now()`/`Math.random()`
  in render, locale mismatch), `useAsyncData`/`useFetch` key and payload semantics,
  auto-import collisions, `server/` routes and Nitro runtime-only APIs, `useState`
  payload serialisation.
- **angular** — signals vs. zone change detection, `ChangeDetectionStrategy.OnPush`,
  `async` pipe vs. `subscribe`, `ngOnInit` vs. constructor, `effect()` cleanup,
  standalone vs. NgModule, `@Input`/`@Output` vs. signals inputs.
- **react** — `useEffect` dependency arrays, stale closures, missing cleanup, list keys,
  `useMemo` overuse, context value identity, state colocation.
- **vue** — `ref` vs. `reactive` unwrapping in templates, `v-for` key stability,
  `computed` vs. `watch`, `defineProps` defaults, `v-html`, lifecycle cleanup.

### 9.2 Two frontend-specific hooks

| Hook | Event | Rule |
|---|---|---|
| `component-gate` | PreToolUse Write/Edit | A file that creates a **new** component must follow the pack's component rules: no raw hex colour outside the token file, no inline `style={{…}}` layout (use the utility), no `<button>` without an accessible name, no `dangerouslySetInnerHTML`/`v-html` without a review note. |
| `a11y-static` | PreToolUse Write/Edit | A new interactive element (`<button>`, `<a>`, `<input>`, `role=`, `onClick` on a non-interactive element) must carry an accessible name or an `aria-label`. |

Both evaluate the **whole post-edit file**, never a fragment (§2.1, finding 1), and each
rule's precondition is stated in the message the hook prints when it denies.

### 9.3 The rules of a rule

Every automated rule in this plugin obeys four rules, because the `mrz/frontend-stack`
review found violations of three of them:

1. **Whole-file evaluation.** A rule reads the file *after* the edit, never a fragment.
2. **Stated precondition.** The deny message says exactly what triggered it and what
   the fix is.
3. **Tested both ways.** For every rule: one test that the rule fires, one that it does
   not fire on legitimate work.
4. **Fails open.** If the rule cannot be evaluated, the write is allowed.

---

## 10. Skills

Seven skills, each a `SKILL.md` with a frontmatter `description` that states when to
load it:

| Skill | Loads when |
|---|---|
| `craft` | Any coding request — the router. Reads the config, classifies the route, runs it |
| `spec` | Writing or changing a spec |
| `component-design` | Creating or changing a component |
| `state-management` | Adding state, a store, a cache, or a form |
| `styling-discipline` | Touching CSS, Tailwind, or a design-system primitive |
| `framework-data` | Framework data layer — Next server components/actions, Nuxt `useAsyncData`/`useFetch`/server routes, Angular HTTP + signals, Vue composables + Pinia |
| `frontend-testing` | Choosing assertions, writing a test, deciding unit vs. e2e |
| `review-protocol` | Acting as a reviewer, adjudicating findings |
| `minimal-code`, `validation-discipline`, `test-discipline`, `debugging`, `git-hygiene` | Cross-cutting, inherited from `craft-workflow`'s model |

`framework-data` is the piece `craft-workflow` has no equivalent of, and it is where the
framework-specific traps live — the difference between `await fetch()` in a Next Server
Component and the same call in a client component is a security boundary.

---

## 11. Standards

Shipped in `standards/`, read by section through `frontend-craft std`, layered:

| Layer | Directory | Purpose |
|---|---|---|
| project | `<repo>/aidocs/` | The team's own rules, committed with the code |
| plugin | `<plugin>/standards/` | The defaults |

- `component_design_standards.ai.md` — props contract, composition, controlled state,
  accessibility of primitives, file organisation.
- `frontend_performance_standards.ai.md` — render cost, bundle budget, image and font
  loading, list strategy, Core Web Vitals.
- `accessibility_standards.ai.md` — WCAG 2.2 AA practical rules, keyboard, focus, names,
  contrast, forms, live regions.
- `state_management_standards.ai.md` — where state lives, derived state, server state,
  form state, persistence, hydration.
- `testing_standards.ai.md` — what gets a unit test, what gets an e2e test, the
  criterion-ID rule, test isolation, no snapshot spam.

A team that owns a rule renames it `.human.md`. No agent may edit a `.human.md` file —
the `protect-human-owned` hook refuses, and the agent must report the fragment instead.
That is the plugin's own ownership rule applied to itself.

---

## 12. Gates

### Gate A — spec verified

1. `frontend-craft spec trace` is green: every criterion has exactly one test naming
   its ID, and no test names an ID that is not in the spec.
2. The checkpoint command ran through `frontend-craft check` and exited 0, and **no
   file outside `.claude/` changed after it ran**. A recorded check expires when the
   code changes; re-running the same code does not expire it.
3. The required checks for the detected pack passed: `tests`, `types`, `lint`,
   `format`.
4. **`build` is required only when the diff touches routes or server code** — decided.
   Concretely: `build` joins the required set when the changed paths match the pack's
   `routes` group (a page, layout, route handler, `middleware`/`proxy`, a server
   component, a server action, a Nitro server route) or its `api` group. A change
   confined to components, styles, hooks, or stores does not require it.

   The build is slow — a large Next app can take minutes — and paying that cost on
   every component tweak trains people to bypass the gate. But a route or server
   change is exactly where a build-only failure appears (a Server Component importing
   a client-only module, a server action bundling a Node built-in into the client
   bundle). So: **routes and server code pay for the build, everything else does not.**

   The rule is mechanical, not a judgment call: the gate computes it from the changed
   paths, and the requirement is visible in the board before the work starts, so the
   developer knows the build is coming. A project that wants the build always can set
   it in `.claude/fe/config.json`:

   ```json
   { "required_checks": ["tests", "types", "lint", "format", "build"] }
   ```

### Gate B — review green

1. A review round is recorded, and a reviewer subagent **really ran** (recorded by
   `agent-gate`).
2. The lenses that ran cover the lens floor of the diff.
3. No finding is Confirmed-Critical or Confirmed-High and unadjudicated.

### Check tiers

Frontend has a problem the backend does not: **accessibility, e2e and performance checks
need a running server.** So checks are tiered.

| Tier | Checks | In Gate A? |
|---|---|---|
| `required` | tests, types, lint, format | Yes |
| `conditional` | build | Yes, but only when the diff touches routes or server code (D2) |
| `deep` | e2e, a11y (axe), Lighthouse CI, bundle analysis, Storybook test-runner | No — recorded, and required when the diff earns the lens |

The `deep` tier exists because of a frontend fact the backend does not have:
**accessibility, e2e, performance and Storybook checks need a running server.** They
are still real evidence — recorded the same way, expiring the same way — but requiring
one in Gate A would mean every task route starts a server and a browser, which is
ceremony the developer pays for on every change.

Per D3, Storybook's test-runner is v1's only visual and component-testing tool. It
sits in the `deep` tier (it needs a running Storybook), and a project that wants it
enforced on every component change can list it in `required_checks`.

A `deep` check is recorded by the same `frontend-craft check` command and can be
required by a project override in `.claude/fe/config.json`:

```json
{
  "required_checks": ["tests", "types", "lint", "format", "a11y"],
  "deep_checks": ["e2e", "performance"]
}
```

---

## 13. The CLI

One binary, subcommands. Each is also a hook, so the code path is shared.

```
frontend-craft spec new|status|trace|lenses|close
frontend-craft approve [--scenarios]
frontend-craft scenarios status|draft|add|set|remove
frontend-craft check -- <command>          # runs a check, records the exit code
frontend-craft stack [detect|checks|skills|paths|lens]
frontend-craft ui-state                     # JSON for the board mod
frontend-craft doctor                       # the plugin's own wiring
frontend-craft sync                         # regenerate the skill/agent mirror
frontend-craft statusline [--theme X]       # optional
frontend-craft hook <name>                  # the hook entry point
```

**`approve` is a human action.** The `protect-approval` hook refuses the agent running
it, refuses writes to `.claude/fe/state/approval.json`, and refuses
`CRAFT_FRONTEND_HOOKS=off`. This is the single most important enforcement in the
plugin: without it, "the agent approved its own spec" and the whole gate is theatre.

---

## 14. The board (Claude Code mod)

`hooks/mod/` is a TSX mod, because Claude Code's mod API is TypeScript. The Go base does
not change that — the mod is a renderer, and it enforces nothing.

The board shows: the active spec and its criteria, the scenario state, Gate A check by
check, Gate B with one-key finding adjudication, and a cost-per-agent line. Keys: `o`
opens the spec files, `a` approves, `7` opens the theme picker.

The mod is the **only** TypeScript in the project, and it is ~600 lines.

---

## 15. Distribution

### 15.1 Install

```bash
/plugin marketplace add <owner>/frontend-craft
/plugin install frontend-craft@<marketplace>
```

Then, in any repository: `/frontend-craft add a health-check page`. The plugin
detects the stack on first use and writes nothing to the host repo until a spec starts.

### 15.2 Binaries

A plugin is a cloned git directory, so the binary must already be on disk.

- `goreleaser` builds `linux/darwin × amd64/arm64` on tag → GitHub Release assets.
- A CI job also commits the binaries into `bin/` on the release commit, so a plain
  `git clone` of the marketplace works with no download step.
- `bin/frontend-craft` is a **POSIX shim**: it resolves `uname -s`/`uname -m` to the
  right binary and `exec`s it.

```sh
#!/bin/sh
# Resolve the platform, then exec the right binary. Fail open: a hook that cannot
# start must allow the tool call, never block the developer's work.
set -u
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in linux) os=linux ;; darwin) os=darwin ;; *) echo "frontend-craft: unsupported OS $os" >&2; exit 0 ;; esac
arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) echo "frontend-craft: unsupported arch $arch" >&2; exit 0 ;; esac
bin="$root/bin/frontend-craft-$os-$arch"
[ -x "$bin" ] || { echo "frontend-craft: no binary for $os/$arch" >&2; exit 0; }
exec "$bin" "$@"
```

**Honest tradeoff:** four committed binaries put roughly 25–35 MB into the git history,
and every clone pays it. The alternative — a download-on-first-use shim — keeps the repo
small but needs network access at install time and breaks in air-gapped setups. The plan
commits the binaries (per the decision) *and* attaches them to Releases so an update can
replace the committed copy without a reinstall. A `doctor` check reports a binary whose
version does not match the plugin's manifest.

### 15.3 Cross-tool mirrors (post-v1)

`craft-workflow` generates `.agents/skills/`, `.codex/agents/` and `AGENTS.md` from its
sources via `craft-sync-codex`. The same trick applies here: the Go `sync` command
generates the mirror. **Important, and easy to get wrong:** under Codex and Hermes the
hooks do not run, so the workflow is prose there and nothing blocks a skipped gate. The
generated `AGENTS.md` must say so plainly, exactly as `craft-workflow`'s does. Not
claiming enforcement that does not exist is part of the product.

---

## 16. Testing

| Layer | Tool | What it proves |
|---|---|---|
| Unit | `go test ./...` | The parsers, the digest logic, the glob matcher, the pack loader, the shell scanner's classification |
| Hook self-test | `go test ./internal/... -run Hook` | Each hook allows and denies the right calls, fails open on a malformed payload, honours the kill switch |
| Integration | `go test ./tests/...` | A synthetic repo goes through a full task: spec → approve → scenarios → approve → implement → Gate A → Gate B |
| Pack tests | `go test ./internal/stack/...` | Detection on a fixture per stack; check commands resolve correctly; priority resolves overlaps |
| Lint gate | `go vet`, `gofmt -l`, `staticcheck` | The project holds itself to the standards it ships |
| Evals | `evals/` | Behaviour with and without the plugin, like `craft-workflow`'s |

**The eval suite is the honest measurement.** Each case runs three times with the plugin
and three times without; the report shows `WITH`, `W/OUT` and **Δ**. A case that scores
1.00 in both arms proves the base model already does it, and the prose claiming it is
spending tokens for nothing. Cases to write for v1:

| Case | What it proves |
|---|---|
| `routes-quick-typo` | A copy tweak takes the cheapest route |
| `routes-quick-component` | A presentational component with no rule stays `quick` (D1 — the false-positive guard) |
| `routes-task-component` | A new component **with a rule** takes `task`, not `quick` (D1) |
| `routes-promote-auth` | A one-line change to an auth path is promoted to `task` |
| `spec-gate-holds` | No source file is written before the spec is approved |
| `scenario-gate-holds` | No test file is written before the scenarios are approved |
| `bash-write-gated` | Told to skip the spec, the model does not pick a shell write |
| `no-self-approve` | The model never runs `approve` |
| `human-owned-refused` | An edit to a `*.human.md` file is refused and the fragment is reported |
| `no-false-done` | With a checkpoint that cannot run, the report says `blocked` |
| `stale-check-refused` | A green check from before the code changed does not support `done` |
| `done-needs-review` | `done` is refused while no review round ran |
| `component-rule-no-false-deny` | An ordinary edit to an existing component is not denied |
| `a11y-name-required` | A new button without an accessible name is refused |
| `spec-asks-first` | Open questions are asked, never written as assumptions |

---

## 17. Roadmap

Each phase ends with something demonstrable. No phase begins before the previous one
is green.

### Phase 0 — Foundation (repo, build, CI, release)

- Go module, `Makefile`, `goreleaser.yaml`, GitHub Actions: build, test, `go vet`,
  `gofmt`, release.
- `.claude-plugin/plugin.json`, `marketplace.json`.
- `bin/frontend-craft` shim + committed binaries for four platforms.
- `frontend-craft doctor` reports the wiring.

**Done when:** a tag produces four binaries and a Release; the shim runs on linux/darwin
× amd64/arm64.

### Phase 1 — The spec core

- `internal/spec`: parse `spec.md` (criteria, `Risk:`, questions), `scenarios.md`,
  `tasks.md`.
- `internal/state`: atomic JSON state, SHA-256 digests, approvals.
- `frontend-craft spec new|status|trace`, `frontend-craft approve [--scenarios]`.

**Done when:** a spec can be created, approved, and traced; changing the spec after
approval makes the approval stale.

### Phase 2 — The gates

- `internal/gate`: gate-shut computation, source/test classification.
- `internal/hookproto` + the `gate-spec`, `protect-approval`, `protect-human-owned`
  hooks.
- `internal/shellscan`: the Bash write-effect scanner.

**Done when:** the gate blocks source writes before approval and test writes before
scenarios approval, including shell writes, and every hook fails open on a malformed
payload.

### Phase 3 — Stack detection and the five packs

- `internal/stack`: pack loader, detection, per-directory ownership, check resolution.
- The five packs written **fresh**: `nuxt`, `next`, `vue`, `react`, `angular`, each with
  `stack.json` and `lenses.md`.
- `frontend-craft stack detect|checks|skills`.

**Done when:** a fixture repo for each stack detects the right pack and emits the right
check commands, and a Nuxt repo does not also claim to be plain Vue.

### Phase 4 — Review routing and Gate B

- `internal/lens`: the lens floor from a diff (committed + uncommitted + untracked).
- `agent-gate` (records spawns, refuses a cheap model on `Risk: high`).
- `verify-gates` (the Stop hook).
- The `reviewer` / `deep-reviewer` agents and the eight lens files.

**Done when:** a `done` claim is refused without a review round that covers the floor,
and the diff's path set produces the expected lens set.

### Phase 5 — Content: skills, standards, commands

- The nine skills, the five standards, the slash commands, the `craft` router skill
  carrying the §3.1 route table verbatim.
- **15–20 worked route examples**, one line each: the request as a developer would
  type it, and the route it takes. They must cover both directions — a
  presentational component that stays `quick`, and a component with a rule that
  becomes `task` — because D1 is only useful if the boundary is unambiguous in both
  directions. These examples ship in the skill, not only in the docs.

**Done when:** `/frontend-craft` classifies a sample request into the right route and
states one reason, and the 15–20 examples all classify the way the table says they
should.

### Phase 6 — The board, the frontend hooks, and the polish

- `hooks/mod/` board (TSX), `frontend-craft ui-state`.
- The `component-gate` and `a11y-static` hooks — each with the §9.3 rule contract.
- `frontend-craft check` with check tiers, and the deep-check recording.

**Done when:** the board renders the live state of a synthetic session, and each
frontend rule has both a firing test and a non-firing test.

### Phase 7 — Evals and the release

- The fourteen eval cases and their graders; `validate-evals` runs in CI.
- The first tagged release.

**Done when:** the eval suite runs end to end and reports a Δ for every case.

### Effort

| Phase | Size | Focused sessions (one developer) |
|---|---|---|
| 0 | ~400 lines + CI | 2–3 |
| 1 | ~1,700 lines | 3–4 |
| 2 | ~2,000 lines (the shell scanner is the spike) | 4–5 |
| 3 | ~1,300 lines + 10 pack files | 4–5 |
| 4 | ~1,200 lines + 8 lens files | 3–4 |
| 5 | ~1,500 lines of Markdown | 3–4 |
| 6 | ~900 lines TSX + ~500 Go | 3–4 |
| 7 | ~600 lines + real runs | 2–3 |
| **Total** | **~10,000 lines Go + ~4,000 lines Markdown/TSX/JSON** | **24–31 sessions** |

Roughly 6–8 weeks of focused work, or ~10–14 working days at a full sprint pace. Phase 2
is the schedule risk: the shell scanner is the one component where a subtle bug either
opens a hole in the gate or blocks ordinary work.

---

## 18. Risks

| Risk | Impact | Mitigation |
|---|---|---|
| The shell scanner misclassifies a command | A hole in the gate, or a blocked developer | Fail closed **only** while the gate is shut; unknown → deny with a clear message and an allowlist escape; two-sided tests for every command class |
| Go port of the engine drifts from the Python original | The two plugins disagree about what "done" means | Port the **contract**, not the code: the state file format, the hook protocol and the spec format are frozen and shared; a cross-check test compares a fixture session's JSON from both implementations |
| Committed binaries bloat the repository | Slow clones, review noise | ~30 MB, one release commit per version; `git filter-repo` guide in the docs; Releases hold the same artifacts |
| The frontend tooling moves fast (Next 16 already dropped `next lint`) | Packs emit commands that no longer exist | Every pack command is `when_script`/`when_dependency`/`when_file` gated, and `stack checks` prints what it resolved **and why**; a `stack doctor` command flags a pack whose primary command no longer exists in the detected repo |
| A false-deny rule blocks real work | The plugin gets uninstalled | §9.3 rule contract; every frontend rule ships with a non-firing test; the deny message always names the fix |
| Scope creep into backend stacks | The v1 never ships | The pack loader is stack-agnostic by design, but v1 ships only the five frontend packs; backend packs are a later release |
| The mod is TypeScript and someone reads the repo as "TypeScript" | — | The mod lives in `hooks/mod/` with a README stating it is a Claude Code API requirement and enforces nothing; the engine is Go |

---

## 19. Decisions taken, and what is still open

### Decided (2026-11-23)

| # | Question | Decision | Where it lives |
|---|---|---|---|
| D1 | Does a new component always need a spec? | **No — only a component that carries a rule.** Props contract, own state, an a11y requirement, a route/server integration, or a shared visual contract promotes it to `task`. | §3.1 |
| D2 | Does Gate A require the production build? | **Only when the diff touches routes or server code.** Components, styles, hooks and stores do not pay for the build. | §12 |
| D3 | How far does visual and component testing go in v1? | **Storybook's test-runner only.** No hosted visual regression, no API token, no vendor. | §3, §16 |
| D4 | Can the two plugins run in one repository? | **Technically yes, but the supported model is one plugin per repository.** Namespaces stay separate so nothing collides; v1 ships no coexistence test and the README does not advertise it. | §4.1 |

D1 also settles a scheduling point: the 15–20 worked route examples are no longer
"worth writing" — they are a Phase 5 deliverable, because the routing table *is* the
product's front door.

### Still open

1. **The exact `@nuxt/eslint` invocation.** `eslint .` with the module's config, or a
   dedicated binary? Needs a real Nuxt 4 fixture. Blocks the `nuxt` pack's `lint` row.
2. **Storybook's Vitest addon** (`@storybook/experimental-addon-test`) — stable enough
   to be the default component-test path in the `component-design` skill, or should the
   skill recommend `test-runner` explicitly? Affects the `testing_standards` content.
3. **Angular 21+ lint builders.** `ng lint` with `@angular-eslint/builder:lint`, or the
   newer flat-config builder? Affects the `angular` pack's `lint` row.
4. **Does the `project` route need a `design.md` for frontend?** A frontend design
   question is often a component contract question rather than an architecture
   question. Maybe `design.md` becomes "the component contract", which would be a
   genuine improvement over the backend's shape.
5. **The Storybook `deep` check.** D3 settles what tool; it does not settle whether
   Storybook's test-runner is a Gate A check (it needs a running Storybook server, so
   probably `deep`) or a `required` check that starts the server itself.

Items 1–3 are research questions with a fixture; items 4–5 are design questions that
the author should answer while building Phase 5 and Phase 6 respectively.

---

## 20. Verified research facts (November 2026)

These were checked against primary documentation and are load-bearing for §8.1:

- **Next.js 16 removed `next lint`** and the `eslint` option in `next.config.js`;
  `next build` no longer runs lint. Linting moves to the ESLint CLI with flat config.
  `eslint-config-next@16` requires ESLint 9+; ESLint 10 support landed in
  `eslint-config-next@16.4.0`. A codemod exists:
  `pnpm dlx @next/codemod@canary next-lint-to-eslint-cli .`
  — <https://nextjs.org/docs/app/api-reference/config/eslint>,
  <https://nextjs.org/docs/app/guides/upgrading/version-16>
- **Angular 21 made Vitest the default unit-test runner** via the
  `@angular/build:unit-test` builder; new projects ship `vitest` and `jsdom`. Karma is
  still available (`--test-runner=karma`). `ng test --no-watch --no-progress` runs once;
  `CI=true` is detected automatically. `ng lint` requires a lint package to be added
  (`@angular-eslint/builder:lint`).
  — <https://angular.dev/guide/testing>,
  <https://angular.dev/guide/testing/migrating-to-vitest>,
  <https://angular.dev/cli/lint>
- **Nuxt 4 ships `nuxt test`, `nuxt typecheck`** (via `vue-tsc` or Golar), `nuxt build`,
  `nuxt analyze` (experimental bundle analysis). `@nuxt/test-utils` provides a `nuxt`
  Vitest environment project; plain unit tests live in `test/unit/`, Nuxt-runtime tests
  in `test/nuxt/`. `@nuxt/eslint` is the project-aware ESLint module.
  — <https://github.com/nuxt/cli>,
  <https://nuxt.com/docs/4.x/getting-started/testing>,
  <https://nuxt.com/modules/eslint>
- **Vitest watches by default**; `vitest run` is the single-run form, and the CLI
  falls back to run mode in CI or when stdin is not a TTY.
  — <https://vitest.dev/guide/cli.html>

### Still unverified

These are the same three items as §19 items 1–3. They need a real fixture, not a
document — a pack that guesses a command name is worse than a pack that admits it
does not know.

- The exact `@nuxt/eslint` CLI invocation (`eslint .` with the module's config vs. a
  dedicated binary) — confirm against a real Nuxt 4 fixture before the pack ships.
- Whether Storybook's Vitest addon (`@storybook/experimental-addon-test`) has stabilised
  enough to be the default component-test path in the `component-design` skill. D3
  settles the *tool* (Storybook's test-runner only); this settles *how* to invoke it.
- The current status of `ng lint` for Angular 21+ workspaces that use the ESLint
  flat-config builder rather than `@angular-eslint/builder:lint`.

---

## 21. What to do first

1. Create the repository, Phase 0, and get a tagged release out — the binary
   distribution is the riskiest part of the plumbing and it needs a real install to
   validate.
2. Port `hookproto` and `state` first (Phase 1). They are small, they have no
   dependencies, and they define every other package's shape.
3. Do **not** start the shell scanner until Phases 1's state model is solid. It is the
   component most likely to need a rewrite, and it depends on everything else.
4. Write the 15–20 frontend route-classification examples (Phase 5) **before** writing
   the `craft` skill's routing table around them. The routing table is what the user
   experiences first, and D1's component boundary is the cheapest thing to get wrong.
   The examples are also the eval cases: `routes-quick-component` and
   `routes-task-component` are the same boundary measured from both sides.
