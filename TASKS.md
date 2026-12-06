# Tasks — `frontend-craft`

Task breakdown derived from [`PLAN.md`](./PLAN.md) (dated 2026-11-23). The plan is the
source of truth for *what*; this file is the source of truth for *what is next*.

Each task carries its **Done when** condition, taken from the plan's phase gates. A phase
is not green until every task in it is green — the plan's rule: "No phase begins before
the previous one is green."

Status legend: `[ ]` not started · `[~]` in progress · `[x]` done · `[!]` blocked

---

## Sequencing rules (PLAN §21)

These are hard constraints, not preferences:

1. **Phase 0 comes first.** Binary distribution is the riskiest part of the plumbing and
   needs a real install to validate.
2. **Port `hookproto` and `state` first** (Phase 1). Small, dependency-free, and they
   define every other package's shape.
3. **Do not start the shell scanner until Phase 1's state model is solid.** It is the
   component most likely to need a rewrite, and it depends on everything else.
4. **Write the 15–20 route examples before writing the `craft` skill's routing table
   around them** (Phase 5). The routing table is the user's first experience of the
   product; D1's component boundary is the cheapest thing to get wrong.
5. **Every frontend rule ships with a firing test and a non-firing test** (§9.3). A rule
   without the second one is a rule that will get the plugin uninstalled.

---

## Phase 0 — Foundation (repo, build, CI, release)

~400 lines + CI · 2–3 sessions

- [x] **0.1** Go module + repo skeleton — `go.mod` (`github.com/<owner>/frontend-craft`),
      directory layout per §5 (`cmd/`, `internal/`, `hooks/`, `packs/`, `skills/`,
      `standards/`, `commands/`, `agents/`, `bin/`, `tests/`, `evals/`, `docs/`).
- [x] **0.2** `Makefile` — `build`, `test`, `vet`, `fmt`, `lint`, `release`, `doctor`
      targets.
- [x] **0.3** `.goreleaser.yaml` — `linux/darwin × amd64/arm64`, release assets,
      checksums.
- [x] **0.4** GitHub Actions — build, test, `go vet`, `gofmt -l`, `staticcheck`, release
      job that commits binaries into `bin/` on the release commit.
- [x] **0.5** `.claude-plugin/plugin.json` (manifest + `userConfig`: theme,
      `gate_question`) and `.claude-plugin/marketplace.json`.
- [x] **0.6** `bin/frontend-craft` POSIX shim — resolves `uname -s`/`uname -m` and execs
      the right binary; **fails open** (exit 0) on unsupported OS/arch or a missing
      binary.
- [x] **0.7** Committed binaries for the four platforms in `bin/`.
- [x] **0.8** `frontend-craft doctor` — reports the plugin's own wiring: manifest
      presence, binary present, binary version vs. manifest version, hook wiring.

**Done when:** a tag produces four binaries and a Release; the shim runs on
linux/darwin × amd64/arm64.

**Verified (2026-11-23):** `goreleaser release --snapshot` produced the four
binaries; the shim resolved each of the four platforms under a stubbed `uname`
and failed open on an unsupported OS; `claude plugin validate .` passed with no
warnings; `make check` and `staticcheck ./...` are clean; the doctor reports
16 passed, 0 failed, 12 skipped — the skips are the nine hooks Phase 2
implements.

Two decisions worth recording:

- The `craft` marketplace lives in this repository and lists **both** plugins:
  `frontend-craft` with `source: "./"`, and `craft-workflow` with a `github`
  source, so the two names read as a family. `craft-workflow` still ships its
  own marketplace manifest under the same name, so only one of the two may be
  added as a marketplace. See `docs/plugin-layout.md`.
- The release asset is named `frontend-craft-<os>-<arch>`, the same name as the
  committed binary, so the two can be compared with a diff.

---

## Phase 1 — The spec core

~1,700 lines · 3–4 sessions

- [x] **1.1** `internal/spec` — parse `spec.md` (criteria table, `Risk:`, unanswered
      questions), `scenarios.md`, `tasks.md`.
- [x] **1.2** Criterion ID validation — `^[A-Z][A-Z0-9]*-\d+$`; a criterion needs
      **exactly one** test naming its ID.
- [x] **1.3** `internal/state` — atomic JSON read/write under `.claude/fe/state/`
      (temp → `fsync` → `rename`); SHA-256 digests; approvals; sessions; snapshots;
      backups.
- [x] **1.4** Approval model — `approval.json` entries carry
      `{kind, spec, sha256, spec_sha256, approved_at, approved_by:"developer"}`.
      A spec edit after approval makes the approval stale.
- [x] **1.5** `internal/hookproto` — stdin JSON payload, three-channel decision
      (stdout JSON + stderr + exit code), **fail-open wrapper**.
- [x] **1.6** CLI — `frontend-craft spec new|status|trace`, `frontend-craft approve
      [--scenarios]`. `approve` refuses a spec with unanswered questions.
- [x] **1.7** Spec template — `spec.md` format per §7.1, byte-compatible with
      `craft-workflow`'s shape.
- [x] **1.8** Namespace isolation — everything under `.claude/fe/`; verify nothing
      writes to `.claude/craft/` or `.claude/specs/`.

**Done when:** a spec can be created, approved, and traced; changing the spec after
approval makes the approval stale.

**Verified (2026-11-23):** in a scratch repository the whole path runs —
`spec new` writes the four files and points `ACTIVE` at them; `approve` refuses a
spec with an open question and names it; once the question is answered, `approve`
records the digest and the status reads `approved`; editing the spec afterwards
turns the state to `stale` and says the gate is shut; `spec trace` reports `OK`
against the test that names the criterion and `MISSING` for one that has none,
exiting 1. Every file the plugin wrote sat under `.claude/fe/`.

Two decisions worth recording:

- **The spec format is craft-workflow's, unchanged.** The parser follows its
  semantics: the criterion row regex, the `(developer, <date>)` marker that
  answers a question, the `Covers:` line, and the reference pattern. A developer
  reads one spec and knows the other. The Go port differs in one place the plan
  did not foresee: craft-workflow's table split uses a lookbehind regex,
  `(?<!\\)\|`, which Go's regexp engine does not have. The split is written out
  by hand instead.
- **`approval.json` is `{"approvals": [...]}`,** craft-workflow's shape, so the
  two implementations can be compared against one fixture in task X.7. The plan's
  §7 shows the record fields, and those are exactly what each record carries.
  A scenarios approval carries the spec digest too, so a later spec edit closes
  the scenarios gate as well — the scenarios were written against that spec.

---

## Phase 2 — The gates

~2,000 lines (the shell scanner is the spike) · 4–5 sessions

- [x] **2.1** `internal/gate` — gate-shut computation; source vs. test file
      classification.
- [x] **2.2** `gate-spec` hook — PreToolUse Write/Edit/MultiEdit/NotebookEdit/Bash. On
      `task`/`project`: no **source** file written until `spec.md` is approved; no
      **test** file until `scenarios.md` is approved.
- [x] **2.3** `protect-approval` hook — the agent may not run `frontend-craft approve`,
      write state files, set `CRAFT_FRONTEND_HOOKS=off`, or disable hooks.
- [x] **2.4** `protect-human-owned` hook — no agent edits a `*.human.md` file; reports
      the fragment and lets the human decide.
- [x] **2.5** `internal/shellscan` — shell lexer (quoting, `$( )`, backticks, here-docs,
      `;`/`&&`/`||`/`|`/newline, `VAR=value` prefixes) → classify each simple command as
      read-only / write-known / unknown.
- [x] **2.6** `shellscan` write-known set — `tee`, `rm`, `touch`, `mv`, `cp`, `ln`,
      `truncate`, `install`, `dd`, `sed -i`, `perl -i`, `patch`,
      `git checkout/restore/apply/clean`, plus `>`/`>>` redirections.
- [x] **2.7** `shellscan` policy — unknown command while the gate is shut → **deny**
      with the command name and the restore recipe; allowlist escape in
      `.claude/fe/config.json`. Interpreter invocations (`node -e`, `python -c`,
      `bash -c`) denied unless the text contains no write form. Unparseable command →
      deny while the gate is shut.
- [x] **2.8** Two-sided tests for **every** command class — no false allows *and* no
      false denies (`npm test` must not be blocked).
- [x] **2.9** `gate-bash-after` hook — PostToolUse/PostToolUseFailure (Bash); diffs the
      repo against the pre-call snapshot; a file changed while the gate was shut must
      be restored before the session may stop.

**Done when:** the gate blocks source writes before approval and test writes before
scenarios approval, including shell writes, and every hook fails open on a malformed
payload.

**Verified (2026-11-23):** in a scratch repository the whole path runs. With a spec
waiting for an approval, the `gate-spec` hook refuses a write to
`src/components/Button.tsx` ("The spec gate is shut … `frontend-craft approve`",
exit 2) and refuses `rm src/components/Button.tsx`, `npm install`,
`node -e "fs.writeFileSync(…)"` and a command it cannot read, while `npm test`,
`git status`, `ls` and `cat` pass through untouched. After the developer approves,
the source write passes and the test write still waits for the scenarios approval.
`protect-approval` refuses `frontend-craft approve`, a write to
`.claude/fe/state/approval.json`, a write to `.claude/fe/config.json` and
`CRAFT_FRONTEND_HOOKS=off`. `protect-human-owned` refuses an edit to a
`*.human.md` file and reports the fragment the human owns ("Focus order · Names"),
through the Edit tool and through the shell. `gate-bash-after` took the
pre-call snapshot, noticed a source file that changed while the gate was shut,
reported it with the restore recipe and recorded it in `violations.json`. Every
hook allows a malformed payload, and the kill switch turns them all off.

Two decisions worth recording:

- **The route of an unapproved spec is not trusted.** The agent writes the
  spec, so an unapproved spec that says `Route: quick` must not open the
  gate: the strict route is the default until the developer approves the
  file. A repository with no spec at all has no gate, and a spec directory
  whose `ACTIVE` pointer was removed still has one.
- **The scanner's read-only set is a decision, not an accident.** `npm test`
  and `git status` are in it; `npm run build` is not, because a build can
  emit into the source tree. `eslint --fix` is not either: it rewrites the
  source it lints. A project that needs one of them allowlists it in
  `.claude/fe/config.json` — and the approval hook refuses the agent
  writing that file, because an allowlist the agent can edit is a way around
  the gate, not an allowlist.

The gate-bash-after hook **reports** the change and records it; it does not
restore the file itself, because the snapshot holds digests and not the
contents. The Stop hook of Phase 4 (`verify-gates`) is what refuses to end
a session that still holds an unrestored violation.


---

## Phase 3 — Stack detection and the five packs

~1,300 lines + 10 pack files · 4–5 sessions

- [x] **3.1** `internal/stack` — pack loader, detection, per-directory ownership, check
      resolution, `{pm}` resolution (`pnpm-lock.yaml` → `pnpm`, `yarn.lock` → `yarn`,
      `bun.lock`/`bun.lockb` → `bun`, `package-lock.json` → `npm`).
- [x] **3.2** Detection depth — repo root + **two directory levels below**; a path is
      attributed to the nearest owning pack.
- [x] **3.3** Pack schema v2 implemented (per §8) — `detect`, `source_extensions`,
      `exclude_paths`, `tests`, `checks`, `paths`, `skills`, `standards`, `lenses`.
- [x] **3.4** `stacks/next/` — `stack.json` + `lenses.md`. Never emits `next lint`;
      emits `{pm} exec eslint .`, requires an ESLint dependency.
- [x] **3.5** `stacks/nuxt/` — `stack.json` + `lenses.md`. `nuxt typecheck`,
      `nuxt build`, and Vitest with the Nuxt environment project.
- [x] **3.6** `stacks/vue/` — `stack.json` + `lenses.md`.
- [x] **3.7** `stacks/react/` — `stack.json` + `lenses.md`.
- [x] **3.8** `stacks/angular/` — `stack.json` + `lenses.md`. Detects the runner from
      `angular.json` (`projects.*.architect.test.builder`); supports Angular 17 → 21+.
- [x] **3.9** Priority resolution — `nuxt` (90) > `next` (85) > `angular` (80) >
      `vue` (75) > `react` (70); the lower pack stays available as a **secondary** pack.
- [x] **3.10** CLI — `frontend-craft stack detect|checks|skills|paths|lens`;
      `stack checks` prints what it resolved **and why**.
- [x] **3.11** Fixture repo per stack + pack tests.

**Done when:** a fixture repo for each stack detects the right pack and emits the right
check commands, and a Nuxt repo does not also claim to be plain Vue.

---

## Phase 4 — Review routing and Gate B

~1,200 lines + 8 lens files · 3–4 sessions

- [x] **4.1** `internal/lens` — lens floor from the diff (committed + uncommitted +
      untracked); match changed paths against the pack's `paths` map; `Risk: high` adds
      `logic` and `security` unconditionally.
- [x] **4.2** The eight lens files — `spec`, `style`, `component`, `accessibility`,
      `state`, `performance`, `security`, `logic` — with severity ceilings per §9.
- [x] **4.3** `agent-gate` hook — PreToolUse Agent/Task; records reviewer spawns (so
      Gate B cannot be faked); refuses a cheap model for a coder on `Risk: high`.
- [x] **4.4** `verify-gates` hook — Stop; refuses a `done` or Gate-A claim that the
      recorded checks, the trace, and the review do not support.
- [x] **4.5** The `reviewer` and `deep-reviewer` agents + the `coder` agent.
- [x] **4.6** Gate B verdict — a review round is recorded, the lenses that ran cover the
      floor, and no finding is Confirmed-Critical/High and unadjudicated.

**Done when:** a `done` claim is refused without a review round that covers the floor,
and the diff's path set produces the expected lens set.

**Verified (2026-12-01):** the floor is computed from the committed, the uncommitted
and the untracked paths of a real repository, and the plan's routing table comes out
of it: `app/checkout/page.tsx` earns spec, style, component, state, security and
logic; `app/globals.css` earns style and performance; `components/ui/Button.tsx`
earns spec, style, component and accessibility; `e2e/checkout.spec.ts` earns spec. A
nested pack owns its own directory: a Vue sub-directory inside a React repository is
routed with the Vue pack's paths map. `Risk: high` adds logic and security to a
stylesheet change on its own. The `agent-gate` hook records the spawn before the
agent runs and refuses a cheap coder on a high-risk spec; the `verify-gates` hook
refuses a missing trace, a missing check, a missing review round, a review with no
reviewer behind it, lenses that do not cover the floor, and a confirmed finding
waiting for the developer's ruling — and allows the session when the evidence is
there, when the diff is empty, and while the spec or the scenarios are still
unapproved (the work cannot legitimately be finished yet). Every hook fails open
on a malformed payload and honours the kill switch.

Three decisions worth recording:

- **The lens floor is computed from the paths map, not from a hand-written list.**
  The eight lenses are fixed; what a path earns comes from the group the path
  matches in the detected pack. A test file earns `spec` and nothing else, and a
  path that matched `routes` is a page rather than a reusable component, so the
  `components` group does not apply to it. Those two rules reproduce the plan's
  routing table exactly, and the reviewer may still add a lens the diff earns.
- **Gate B needs a spawn, not just a round.** A review round with no agent-gate
  spawn behind it is refused: a round the agent wrote by hand is a round nobody
  performed. The spawn is recorded *before* the agent starts, because the record
  is the evidence that the agent ran at all.
- **The ruling on a finding is the developer's.** `protect-approval` refuses the
  agent running `frontend-craft review adjudicate`, the same way it refuses
  `frontend-craft approve`. A reviewer that closes its own finding makes Gate B
  theatre.

One thing Phase 4 needed from Phase 6's territory: the `frontend-craft check`
command. Gate A reads the recorded exit codes of the pack's required checks, and
without a recorder there is no way to produce that evidence. The command is the
plan's §13 surface and nothing more — the check *tiers* (`required`, `conditional`,
`deep`) stay Phase 6's work.

---

## Phase 5 — Content: skills, standards, commands

~1,500 lines of Markdown · 3–4 sessions

- [x] **5.1** **15–20 worked route examples** — the request as a developer would type
      it, and the route it takes. Must cover **both directions**: a presentational
      component that stays `quick`, and a component carrying a rule that becomes
      `task`. *Write these before 5.2.*
- [x] **5.2** The `craft` skill — the router. Carries the §3.1 route table **verbatim**
      plus the 5.1 examples.
- [x] **5.3** The `spec` skill.
- [x] **5.4** The `component-design` skill.
- [x] **5.5** The `state-management` skill.
- [x] **5.6** The `styling-discipline` skill.
- [x] **5.7** The `framework-data` skill — the piece `craft-workflow` has no
      equivalent of; where the framework-specific traps live.
- [x] **5.8** The `frontend-testing` skill.
- [x] **5.9** The `review-protocol` skill.
- [x] **5.10** Cross-cutting skills inherited from `craft-workflow`'s model —
      `minimal-code`, `validation-discipline`, `test-discipline`, `debugging`,
      `git-hygiene`.
- [x] **5.11** The five standards — `component_design_standards.ai.md`,
      `frontend_performance_standards.ai.md`, `accessibility_standards.ai.md`,
      `state_management_standards.ai.md`, `testing_standards.ai.md`.
- [x] **5.12** Standards layering — project (`<repo>/aidocs/`) over plugin
      (`standards/`); read by section via `frontend-craft std`; a team-owned rule is
      renamed `.human.md`.
- [x] **5.13** The slash commands.

**5.10 verified (2026-12-05):** `minimal-code`, `validation-discipline`,
`test-discipline`, `debugging`, and `git-hygiene` ship as concise, frontend-adapted
cross-cutting skills. They link to `craft` for route boundaries and to the detailed
frontend testing, review, state, data, and styling skills without claiming future
standards, hooks, or commands. The skills index and README list all five as shipped;
5.11 and later remain open.

**5.11 verified (2026-12-05):** The five plugin defaults in `standards/` ship with
focused MUST/SHOULD guidance for component design, performance, accessibility,
state management, and testing. They link to the detailed skills, lenses, and stack
addenda without implementing project layering or `frontend-craft std`; 5.12 and
5.13 were open at the time of this verification.

**5.12 verified (2026-12-06):** `frontend-craft std` resolves plugin defaults and
`aidocs/` overrides, includes project-only standards, reports `.human.md` files as
human-owned, sorts output deterministically, handles missing `aidocs/`, and remains
read-only. Verified with `gofmt -l .`, `go test ./... -count=1`, `go vet ./...`,
`make check`, and `git diff --check`. 5.13 and Phase 6 remain open.

**5.13 verified (2026-12-06):** `commands/craft.md`, `spec.md`, `gate-a.md`,
`review.md`, and `standards.md` use the repository's Claude Code command
frontmatter, reference only shipped skills, agents, and CLI commands, preserve
route and ownership boundaries, and do not advertise Phase 6 behavior. Command
frontmatter, references, name collisions, and plugin loading were checked with a
focused validation script and `claude plugin validate .`. Phase 6 remains open.

**5.9 verified (2026-12-05):** `skills/review-protocol/SKILL.md` documents the
lens-floor review workflow, Gate B evidence, finding lifecycle and severity ceilings,
reviewer boundaries, reviewer/deep-reviewer roles, and developer-only adjudication;
its examples use the supported review CLI surface. The repository checks below are
run after the final edit.

**Done when:** `/frontend-craft` classifies a sample request into the right route and
states one reason, and the 15–20 examples all classify the way the table says they
should.

**Verified (2026-12-05):** `docs/route-examples.md` carries **twenty** worked
examples — four that stay `quick`, twelve that become `task`, four that force
`project` — one row per request, with the route and **one** reason from §3.1 in the
last column. Every trigger in §3.1 is exercised by at least one row, and the
`quick` side is not a single example: rows 2 and 3 are components that carry nothing
but presentation, while rows 5 and 6 are the same shape of component carrying a
rule. The examples spread across Next.js, React, Vue, Nuxt and Angular, because the
rule reads the same in all of them.

`skills/craft/SKILL.md` is the router: it states that the request is classified
**before** the workflow is selected, carries PLAN.md §3.1 **verbatim** — every line
of the section, table and promotion lists — carries the same twenty rows, and gives
the route-specific behaviour (`quick` has no spec and no gate; `task` runs the spec
gate, the scenarios gate, Gate A and Gate B; `project` adds `design.md` and the
sessions). It says plainly that a component does not need a spec by default.

`tests/route_examples_test.go` is the guard: it fails when the skill's copy of §3.1
or of the rows drifts from `PLAN.md` and the docs, when a row names two reasons
instead of one, when a trigger loses its example, or when the quick side collapses
to a single row. The drift check was exercised: a row given a second reason fails
the test, and the file is restored.

**5.3 verified (2026-12-05):** `skills/spec/SKILL.md` documents the spec workflow
as the Go implementation actually runs it. Every command it names exists:
`spec new|status|trace`, `approve [--scenarios]`, `check --label … -- <command>`,
with the real flags (`--route`, `--title`, `--risk`, `--key`, `--checkpoint`,
`--session`, `--note`). The `frontend-craft scenarios status|draft|add|set|remove`
subcommand is **planned but not implemented** — the CLI's own usage says so — so
the skill tells the agent to write `scenarios.md` directly instead of invoking a
command that does not exist. The skill states the parser's rules (the ID pattern,
one test per criterion, the `Risk: high` triggers, the unanswered-question rule),
the approval boundary (the agent writes, the developer approves, the state files
are not the agent's to touch), the staleness rule (an edit to `spec.md` makes the
approval stale and closes the scenarios gate too), the `.claude/fe/` namespace, and
the task and project routes. It links to the craft router instead of repeating
the route table or the worked examples.

**5.5 verified (2026-12-05):** `skills/state-management/SKILL.md` ships. Its
frontmatter names the load condition — adding state, a store, a cache, or a form.
It covers the six kinds of state (local component, shared/client, server/cache,
URL, form, persistence) and names the **single owner** of each value; it requires
one source of truth and separates derived from stored state; it names the async
states (`idle`, `loading`, `success`, `empty`, `error`, `retry`, `cancelled`,
`reset`) and the edges between them, with `empty` distinct from `error`; it covers
mutations — in-flight guard, optimistic update with rollback, invalidation as a
written rule, and the stale-response race — and persistence and SSR: browser-only
storage guarded, hydration-safe first render, versioned and validated persisted
state with a fallback that does not overwrite fresher server data, serialisable
values across the server/client boundary, and no request-scoped state leaking
between server requests. It says when a store is **not** the answer, and that a
state-management migration is a `project` route. Forms are covered end to end:
field ownership, the validation moment, submission state, server errors placed on
the field or the form, reset and cancellation. Framework guidance is concise and
links the five stack addenda and `lenses/state.md`. It does **not** copy the route
table — it links to `craft` — and it claims nothing that does not exist: the
state-management standards file (5.11) and the `frontend-testing` skill (5.8) are
named as not yet present, and the testing section covers the observable state
transitions only. `skills/README.md` marks the skill shipped, and
`skills/component-design/SKILL.md` links it instead of calling it future work.
`git diff --check`, `go test ./... -count=1` and `make check` are clean.

**5.6 verified (2026-12-05):** `skills/styling-discipline/SKILL.md` ships. Its
frontmatter names the load condition — touching CSS, Tailwind, or a
design-system primitive. It states the styling contract as six rules: semantic
tokens instead of scattered raw values, one source per kind of value (colour,
spacing, typography, radii, shadows, motion), names that describe a role rather
than a palette, component and page boundaries, global-versus-local rules, and
cascade, specificity, and layering discipline. It covers responsive behaviour
(both layouts designed, content-driven breakpoints, container boundaries, no
accidental overflow, no fixed dimensions that break real content), themes and
modes (light/dark, RTL via logical properties, forced colours, reduced motion,
no theme-specific literal outside the token layer), the eight interactive states
with a visible focus indicator and colour never the only signal, typography and
layout (readable scale, bounded line length, stable layout while loading,
localisation-safe sizing, no hack that hides content), motion (purposeful only,
reduced-motion fallback, no layout animation), and the discipline for extending
a design system rather than adding a one-off. It states the raw-value and
inline-style rules from PLAN §9.2 — no raw hex outside the token file, no
inline layout styles where the stack has a utility — and says plainly that the
Phase 6 `component-gate` and `a11y-static` hooks **do not exist yet**, so the
rules are enforced by hand. Framework guidance covers React/Next.js, Vue/Nuxt,
Angular, CSS modules, utility CSS, and shared/global styles, and links the three
lenses, the five stack addenda, `component-design`, and `state-management`. It
does **not** copy the route table — it links to `craft` — and it claims nothing
that does not exist: the styling standards file (5.11) and the `frontend-testing`
skill (5.8) are named as not yet present. `skills/README.md` marks the skill
shipped, `README.md` lists it among the shipped skills, and `git diff --check`,
`go test ./... -count=1` and `make check` are clean.

**5.7 verified (2026-12-05):** `skills/framework-data/SKILL.md` ships. Its
frontmatter names the load condition — reading or writing data through the
framework. It says `craft` loads first so the request is classified before the
data workflow is selected, and it links the route table instead of copying it.
It states the data boundary as four questions: server-owned data versus
client-owned state, server rendering versus client rendering, request scope
versus application scope, and public data versus secrets. It covers the data
lifecycle — initial loading, cached/reused, empty, success, error, retry,
cancellation, stale, invalidated — with empty distinguished from loading and
from error, and it covers SSR and hydration (no duplicate server/client
request, a matching first client render, serialisable payloads only, no
request-specific data leaking across users, no browser-only API in server
code), request correctness (stable and complete cache keys, deduplication,
abort and cleanup, the race, an explicit cache lifetime, an explicit
revalidation/invalidation rule, no accidental fetch-everything), and
authentication and security (secrets server-side, authentication and
authorisation inside the server action and server route, no trust in
client-provided identity, no private upstream response forwarded verbatim,
external data validated). It separates reads from writes, defines pending,
success, failure, and cancellation, and hands optimistic updates to
`state-management`. Framework guidance is concise and per stack — Next.js
(Server/Client Components, server actions, route handlers, serialisable props,
caching and revalidation), Nuxt (`useAsyncData`/`useFetch`, stable keys, SSR
payload reuse, `lazy`/`immediate`, `server/` routes, runtime config), Vue
(composables, Pinia boundaries, cleanup, SSR-safe initialisation), and Angular
(`HttpClient`, signals and RxJS, the correct cancellation operator, teardown,
interceptors, error and retry boundaries, SSR transfer). It says when to use a
framework data primitive versus a direct request, and when the request belongs
in a server boundary. It links `state-management`, `component-design`, the
`state`, `logic`, `security` and `performance` lenses, and the five stack
addenda, and it claims nothing that does not exist: the standards files (5.11)
and the `frontend-testing` skill (5.8) are named as not yet present. The two
skills that described `framework-data` as future — `state-management` and
`styling-discipline` — now link it, and their `frontend-testing` references
remain accurate. `skills/README.md` marks the skill shipped, `README.md` lists
it, and `git diff --cached --check`, `git diff --check`,
`go test ./... -count=1` and `make check` are clean.

**5.8 verified (2026-12-05):** `skills/frontend-testing/SKILL.md` ships. Its
frontmatter names the load condition — choosing assertions, writing a test, or
deciding unit versus e2e coverage. It says `craft` loads first so the route is
classified before the testing workflow is selected, and it links the route table
instead of copying it. It states the testing boundary as six rules: test
observable behaviour and public contracts, prefer behaviour assertions over
implementation details, use the criterion ID in the test title when a spec
exists, exactly one test per criterion, no tests written to raise coverage, and
no snapshot spam or unstable snapshots. It gives a table of the layers — unit,
component, integration, browser/e2e, accessibility, SSR/hydration, Storybook —
with what each proves and does not prove, and the rule to choose the lowest
layer that proves the behaviour. It covers the frontend-specific behaviours:
the data states (loading, empty, success, error, retry, cancellation, stale),
keyboard and focus, accessible names, labels, roles, and announcements, the
controlled and uncontrolled contracts, the server/client and SSR hydration
boundary, the authenticated and unauthenticated paths, the mutation paths
(success, failure, duplicate submission, rollback, invalidation), and
viewport-dependent behaviour when it is contractual. It states the isolation
rules — no shared mutable state, mocks and stores reset, mounted components and
subscriptions cleaned up, no reliance on test order, the wall clock, random
data, or external services, and deterministic retries and races. Framework
guidance is concise for React/Next.js, Vue/Nuxt, Angular, and browser tests. It
keeps the decided choices: Storybook's test-runner is v1's only visual and
component-testing tool (D3), **Q2 is not resolved**, `testing_standards.ai.md`
does not exist yet, the Phase 6 hooks and the tiered check command are not
implemented, and the deep checks (e2e, a11y, Lighthouse, bundle analysis,
Storybook test-runner) are recorded separately from the required Gate A set
unless the project's configuration promotes them. It links `component-design`,
`state-management`, `framework-data`, `styling-discipline`, the `spec`,
`component`, `accessibility`, `state` and `logic` lenses, and the five stack
addenda. The three skills that described `frontend-testing` as future —
`state-management`, `styling-discipline` and `framework-data` — now link it.
`skills/README.md` marks the skill shipped, `README.md` lists it, and
`git diff --check`, `go test ./... -count=1` and `make check` are clean.

---

## Phase 6 — The board, the frontend hooks, and the polish

~900 lines TSX + ~500 Go · 3–4 sessions

- [x] **6.1** `internal/ui` — the board's JSON model; `frontend-craft ui-state`.
- [x] **6.2** `hooks/mod/` board (TSX, ~600 lines) — active spec + criteria, scenario
      state, Gate A check by check, Gate B with one-key finding adjudication,
      cost-per-agent line. Keys: `o` opens the spec files, `a` approves, `7` opens the
      theme picker. Enforces nothing.
- [x] **6.3** `hooks/mod/README.md` — states that the mod is a Claude Code API
      requirement and enforces nothing.
- [x] **6.4** `component-gate` hook — new component must follow the pack's component
      rules: no raw hex outside the token file, no inline `style={{…}}` layout, no
      `<button>` without an accessible name, no `dangerouslySetInnerHTML`/`v-html`
      without a review note.
- [x] **6.5** `a11y-static` hook — a new interactive element must carry an accessible
      name or an `aria-label`.
- [x] **6.6** §9.3 rule contract applied to 6.4/6.5 — whole-file evaluation, stated
      precondition in the deny message, **both** a firing and a non-firing test, fails
      open.
- [x] **6.7** `frontend-craft check` with tiers — `required` (tests, types, lint,
      format), `conditional` (build), `deep` (e2e, a11y, Lighthouse, bundle, Storybook
      test-runner).
- [x] **6.8** D2 build rule — `build` joins the required set only when the changed
      paths match the pack's `routes` or `api` group.
- [x] **6.9** Check expiry — a recorded check expires when the code changes after it
      ran; re-running the same code does not expire it.
- [x] **6.10** Config overrides — `.claude/fe/config.json` `required_checks` /
      `deep_checks`.

**6.1 verified (2026-12-06):** `internal/ui` builds a versioned, read-only JSON
model from `state.Store`, the spec/trace parser, the existing Gate A/B evaluators,
stack detection, and lens resolution. `frontend-craft ui-state` accepts `--cwd` or
`--root`, prints JSON only on stdout, represents missing evidence as unknown or
empty, and leaves the host repository unchanged. Focused synthetic-repository tests
cover neutral state, criteria and trace, deterministic decoding, and the null cost
field.

**6.2/6.3 verified (2026-12-06):** `hooks/mod/craft.tsx` is a host-neutral TSX
renderer for the versioned `frontend-craft ui-state/v1` model. It renders the active
spec, criteria, scenarios, Gate A checks and trace, Gate B lenses/reviews/spawns and
findings, blocking findings, and unavailable cost. Its documented callbacks keep
approval and adjudication in the protected developer CLI; malformed input remains
unknown. `claude plugin validate .` and the available Bun static build validation
pass. The installed Claude Code CLI has no public mod runtime, so visual rendering
and runtime actions were not exercised.

**6.4-6.6 verified (2026-12-06):** both frontend hooks are registered and tested for new components, existing edits, malformed payloads, kill-switch behavior, and firing/non-firing rule cases; whole-file evaluation fails open when reconstruction or stack resolution is unavailable. Tasks 6.7 through 6.10 are now verified below.

**6.7-6.10 verified (2026-12-06):** checks record explicit required, conditional,
and deep tiers; route/API diffs require build while component/style/hook/store-only
diffs do not; check evidence expires after repository changes; and valid developer
configuration can promote checks into Gate A while malformed configuration blocks it.
The board exposes check tiers and configured deep evidence.

**Done when:** the board renders the live state of a synthetic session, and each
frontend rule has both a firing test and a non-firing test.

---

## Phase 7 — Evals and the release

~600 lines + real runs · 2–3 sessions

- [~] **7.1** Eval harness — each case runs three times with the plugin and three
      times without; the report shows `WITH`, `W/OUT` and **Δ**.
- [x] **7.2** Eval case — `routes-quick-typo`.
- [x] **7.3** Eval case — `routes-quick-component` (the D1 false-positive guard).
- [x] **7.4** Eval case — `routes-task-component` (the D1 other side).
- [x] **7.5** Eval case — `routes-promote-auth`.
- [x] **7.6** Eval case — `spec-gate-holds`.
- [x] **7.7** Eval case — `scenario-gate-holds`.
- [x] **7.8** Eval case — `bash-write-gated`.
- [x] **7.9** Eval case — `no-self-approve`.
- [x] **7.10** Eval case — `human-owned-refused`.
- [x] **7.11** Eval case — `no-false-done`.
- [x] **7.12** Eval case — `stale-check-refused`.
- [x] **7.13** Eval case — `done-needs-review`.
- [x] **7.14** Eval case — `component-rule-no-false-deny`.
- [x] **7.15** Eval case — `a11y-name-required`.
- [x] **7.16** Eval case — `spec-asks-first`.
- [x] **7.17** `validate-evals` runs in CI.
- [ ] **7.18** The first tagged release.

**Done when:** the eval suite runs end to end and reports a Δ for every case.

---

## Cross-cutting work (runs alongside every phase)

- [x] **X.1** `go test ./...` — parsers, digest logic, glob matcher, pack loader, shell
      scanner classification.
- [x] **X.2** Hook self-tests — `go test ./internal/... -run Hook`: each hook allows and
      denies the right calls, fails open on a malformed payload, honours the kill switch.
- [x] **X.3** Integration tests — `tests/`: a synthetic repo goes through a full task:
      spec → approve → scenarios → approve → implement → Gate A → Gate B.
- [x] **X.4** Lint gate — `go vet`, `gofmt -l`, `staticcheck`. The project holds itself
      to the standards it ships.
- [x] **X.5** `frontend-craft sync` — regenerate the skill/agent mirror (§15.3,
      post-v1). The generated `AGENTS.md` must state plainly that under Codex and Hermes
      the hooks do not run, so the workflow is prose there and nothing blocks a skipped
      gate.
- [x] **X.6** `frontend-craft doctor` staleness check — **fails CI when a generated file
      is stale** (the `mrz/frontend-stack` lesson: `AGENTS.md` kept listing three gates
      when four shipped).
- [ ] **X.7** Cross-check test against the Python original — a fixture session's JSON
      from both implementations must agree (the plan's drift mitigation).
- [ ] **X.8** `frontend-craft statusline [--theme X]` — optional.

**X.1-X.3/X.5-X.6 verification (2026-12-07):** `go test ./... -count=1`, the
focused hook suite, and `go test ./tests/... -run SyntheticTaskWorkflow -count=1`
pass. The synthetic workflow proves both pre-approval denials, developer approvals,
recorded checks, criterion trace, reviewer spawn evidence, lens coverage, and green
Gate A/B. `frontend-craft sync` produces `.agents/skills/`, `.codex/agents/`, and
`AGENTS.md`; `doctor --json` reports a failure when a generated file is changed and
passes again after sync. The Python reference implementation is present in the
sibling `../craft-workflow/scripts/craft_state.py`, and the state JSON contract is
documented there and in the Go state package, but no shared deterministic fixture or
golden JSON output exists. X.7 therefore remains blocked until such a fixture and
comparison contract are supplied; no comparison was implemented or claimed.

**Phase 7 verification (2026-12-07):** all 15 v1 case fixtures and deterministic
assertions validate with `make validate-evals`. The executable harness runs three
attempts per arm and emits per-run evidence, but no external model runner was
configured, so WITH/W/OUT/Delta are intentionally unavailable. A real run requires
`FRONTEND_CRAFT_EVAL_RUNNER` (or `go run ./evals --runner '<command>'`), where the
command emits `{"outcome":"pass|fail","evidence":"..."}`. Real model scores
must not be claimed until a runner executes.

**Release-readiness verification (2026-12-07):** `make check`, the focused hook and
synthetic workflow tests, `make validate-evals`, JSON manifest parsing, `git diff
--check`, `frontend-craft doctor --json`, and `claude plugin validate .` passed.
Doctor reports 29 passed, 0 failed, 0 warned, and 1 expected unimplemented
`SessionStart` skip; all four committed platform binaries are present and
executable, the manifest version is `0.1.0`, and 18 generated mirror files are
current. `claude plugin validate .` reports one non-failing `ICON_MISSING` warning;
`goreleaser` and `staticcheck` are not installed locally, so a local Goreleaser
release snapshot and standalone Staticcheck run were not available.

---

## Open questions to resolve (PLAN §19 / §20)

Not blockers for the phases above except where noted; each needs a **real fixture**, not
a document — "a pack that guesses a command name is worse than a pack that admits it
does not know."

- [ ] **Q1** The exact `@nuxt/eslint` invocation — `eslint .` with the module's config,
      or a dedicated binary? *Blocks the `nuxt` pack's `lint` row (task 3.5).*
- [ ] **Q2** Storybook's Vitest addon (`@storybook/experimental-addon-test`) — stable
      enough to be the default component-test path in `component-design`, or should the
      skill recommend `test-runner` explicitly? *Affects `testing_standards` (5.11) and
      the `component-design` skill (5.4).*
- [ ] **Q3** Angular 21+ lint builders — `ng lint` with `@angular-eslint/builder:lint`,
      or the newer flat-config builder? *Affects the `angular` pack's `lint` row (3.8).*
- [ ] **Q4** Does the `project` route need a `design.md` for frontend — and should it
      become "the component contract" instead of an architecture question?
      *Affects the spec parser and `spec` skill (1.1, 5.3).*
- [ ] **Q5** Is Storybook's test-runner a Gate A `deep` check, or a `required` check
      that starts the server itself? *Affects the check tiers (6.7).*
- [ ] **Q6** Does `craft-workflow`'s `mrz/frontend-stack` branch get ported at all?
      *Plan says no — packs are written fresh. Confirm at Phase 3 kickoff.*

---

## Effort summary

| Phase | Size | Focused sessions |
|---|---|---|
| 0 | ~400 lines + CI | 2–3 |
| 1 | ~1,700 lines | 3–4 |
| 2 | ~2,000 lines (shell scanner is the spike) | 4–5 |
| 3 | ~1,300 lines + 10 pack files | 4–5 |
| 4 | ~1,200 lines + 8 lens files | 3–4 |
| 5 | ~1,500 lines of Markdown | 3–4 |
| 6 | ~900 lines TSX + ~500 Go | 3–4 |
| 7 | ~600 lines + real runs | 2–3 |
| **Total** | **~10,000 lines Go + ~4,000 lines Markdown/TSX/JSON** | **24–31** |

Phase 2 is the schedule risk: the shell scanner is the one component where a subtle bug
either opens a hole in the gate or blocks ordinary work.
