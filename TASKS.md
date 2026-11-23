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

- [ ] **3.1** `internal/stack` — pack loader, detection, per-directory ownership, check
      resolution, `{pm}` resolution (`pnpm-lock.yaml` → `pnpm`, `yarn.lock` → `yarn`,
      `bun.lock`/`bun.lockb` → `bun`, `package-lock.json` → `npm`).
- [ ] **3.2** Detection depth — repo root + **two directory levels below**; a path is
      attributed to the nearest owning pack.
- [ ] **3.3** Pack schema v2 implemented (per §8) — `detect`, `source_extensions`,
      `exclude_paths`, `tests`, `checks`, `paths`, `skills`, `standards`, `lenses`.
- [ ] **3.4** `stacks/next/` — `stack.json` + `lenses.md`. Never emits `next lint`
      (removed in Next 16); emits `{pm} exec eslint .`, requires ESLint 9+.
- [ ] **3.5** `stacks/nuxt/` — `stack.json` + `lenses.md`. `nuxt typecheck`,
      `nuxt build`, Vitest with the `nuxt` environment project.
- [ ] **3.6** `stacks/vue/` — `stack.json` + `lenses.md`.
- [ ] **3.7** `stacks/react/` — `stack.json` + `lenses.md`.
- [ ] **3.8** `stacks/angular/` — `stack.json` + `lenses.md`. Detects the runner from
      `angular.json` (`projects.*.architect.test.builder`); supports Angular 17 → 21+.
- [ ] **3.9** Priority resolution — `nuxt` (90) > `next` (85) > `angular` (80) >
      `vue` (75) > `react` (70); the lower pack stays available as a **secondary** pack.
- [ ] **3.10** CLI — `frontend-craft stack detect|checks|skills|paths|lens`;
      `stack checks` prints what it resolved **and why**.
- [ ] **3.11** Fixture repo per stack + pack tests.

**Done when:** a fixture repo for each stack detects the right pack and emits the right
check commands, and a Nuxt repo does not also claim to be plain Vue.

---

## Phase 4 — Review routing and Gate B

~1,200 lines + 8 lens files · 3–4 sessions

- [ ] **4.1** `internal/lens` — lens floor from the diff (committed + uncommitted +
      untracked); match changed paths against the pack's `paths` map; `Risk: high` adds
      `logic` and `security` unconditionally.
- [ ] **4.2** The eight lens files — `spec`, `style`, `component`, `accessibility`,
      `state`, `performance`, `security`, `logic` — with severity ceilings per §9.
- [ ] **4.3** `agent-gate` hook — PreToolUse Agent/Task; records reviewer spawns (so
      Gate B cannot be faked); refuses a cheap model for a coder on `Risk: high`.
- [ ] **4.4** `verify-gates` hook — Stop; refuses a `done` or Gate-A claim that the
      recorded checks, the trace, and the review do not support.
- [ ] **4.5** The `reviewer` and `deep-reviewer` agents + the `coder` agent.
- [ ] **4.6** Gate B verdict — a review round is recorded, the lenses that ran cover the
      floor, and no finding is Confirmed-Critical/High and unadjudicated.

**Done when:** a `done` claim is refused without a review round that covers the floor,
and the diff's path set produces the expected lens set.

---

## Phase 5 — Content: skills, standards, commands

~1,500 lines of Markdown · 3–4 sessions

- [ ] **5.1** **15–20 worked route examples** — the request as a developer would type
      it, and the route it takes. Must cover **both directions**: a presentational
      component that stays `quick`, and a component carrying a rule that becomes
      `task`. *Write these before 5.2.*
- [ ] **5.2** The `craft` skill — the router. Carries the §3.1 route table **verbatim**
      plus the 5.1 examples.
- [ ] **5.3** The `spec` skill.
- [ ] **5.4** The `component-design` skill.
- [ ] **5.5** The `state-management` skill.
- [ ] **5.6** The `styling-discipline` skill.
- [ ] **5.7** The `framework-data` skill — the piece `craft-workflow` has no
      equivalent of; where the framework-specific traps live.
- [ ] **5.8** The `frontend-testing` skill.
- [ ] **5.9** The `review-protocol` skill.
- [ ] **5.10** Cross-cutting skills inherited from `craft-workflow`'s model —
      `minimal-code`, `validation-discipline`, `test-discipline`, `debugging`,
      `git-hygiene`.
- [ ] **5.11** The five standards — `component_design_standards.ai.md`,
      `frontend_performance_standards.ai.md`, `accessibility_standards.ai.md`,
      `state_management_standards.ai.md`, `testing_standards.ai.md`.
- [ ] **5.12** Standards layering — project (`<repo>/aidocs/`) over plugin
      (`standards/`); read by section via `frontend-craft std`; a team-owned rule is
      renamed `.human.md`.
- [ ] **5.13** The slash commands.

**Done when:** `/frontend-craft` classifies a sample request into the right route and
states one reason, and the 15–20 examples all classify the way the table says they
should.

---

## Phase 6 — The board, the frontend hooks, and the polish

~900 lines TSX + ~500 Go · 3–4 sessions

- [ ] **6.1** `internal/ui` — the board's JSON model; `frontend-craft ui-state`.
- [ ] **6.2** `hooks/mod/` board (TSX, ~600 lines) — active spec + criteria, scenario
      state, Gate A check by check, Gate B with one-key finding adjudication,
      cost-per-agent line. Keys: `o` opens the spec files, `a` approves, `7` opens the
      theme picker. Enforces nothing.
- [ ] **6.3** `hooks/mod/README.md` — states that the mod is a Claude Code API
      requirement and enforces nothing.
- [ ] **6.4** `component-gate` hook — new component must follow the pack's component
      rules: no raw hex outside the token file, no inline `style={{…}}` layout, no
      `<button>` without an accessible name, no `dangerouslySetInnerHTML`/`v-html`
      without a review note.
- [ ] **6.5** `a11y-static` hook — a new interactive element must carry an accessible
      name or an `aria-label`.
- [ ] **6.6** §9.3 rule contract applied to 6.4/6.5 — whole-file evaluation, stated
      precondition in the deny message, **both** a firing and a non-firing test, fails
      open.
- [ ] **6.7** `frontend-craft check` with tiers — `required` (tests, types, lint,
      format), `conditional` (build), `deep` (e2e, a11y, Lighthouse, bundle, Storybook
      test-runner).
- [ ] **6.8** D2 build rule — `build` joins the required set only when the changed
      paths match the pack's `routes` or `api` group.
- [ ] **6.9** Check expiry — a recorded check expires when the code changes after it
      ran; re-running the same code does not expire it.
- [ ] **6.10** Config overrides — `.claude/fe/config.json` `required_checks` /
      `deep_checks`.

**Done when:** the board renders the live state of a synthetic session, and each
frontend rule has both a firing test and a non-firing test.

---

## Phase 7 — Evals and the release

~600 lines + real runs · 2–3 sessions

- [ ] **7.1** Eval harness — each case runs three times with the plugin and three
      times without; the report shows `WITH`, `W/OUT` and **Δ**.
- [ ] **7.2** Eval case — `routes-quick-typo`.
- [ ] **7.3** Eval case — `routes-quick-component` (the D1 false-positive guard).
- [ ] **7.4** Eval case — `routes-task-component` (the D1 other side).
- [ ] **7.5** Eval case — `routes-promote-auth`.
- [ ] **7.6** Eval case — `spec-gate-holds`.
- [ ] **7.7** Eval case — `scenario-gate-holds`.
- [ ] **7.8** Eval case — `bash-write-gated`.
- [ ] **7.9** Eval case — `no-self-approve`.
- [ ] **7.10** Eval case — `human-owned-refused`.
- [ ] **7.11** Eval case — `no-false-done`.
- [ ] **7.12** Eval case — `stale-check-refused`.
- [ ] **7.13** Eval case — `done-needs-review`.
- [ ] **7.14** Eval case — `component-rule-no-false-deny`.
- [ ] **7.15** Eval case — `a11y-name-required`.
- [ ] **7.16** Eval case — `spec-asks-first`.
- [ ] **7.17** `validate-evals` runs in CI.
- [ ] **7.18** The first tagged release.

**Done when:** the eval suite runs end to end and reports a Δ for every case.

---

## Cross-cutting work (runs alongside every phase)

- [ ] **X.1** `go test ./...` — parsers, digest logic, glob matcher, pack loader, shell
      scanner classification.
- [ ] **X.2** Hook self-tests — `go test ./internal/... -run Hook`: each hook allows and
      denies the right calls, fails open on a malformed payload, honours the kill switch.
- [ ] **X.3** Integration tests — `tests/`: a synthetic repo goes through a full task:
      spec → approve → scenarios → approve → implement → Gate A → Gate B.
- [x] **X.4** Lint gate — `go vet`, `gofmt -l`, `staticcheck`. The project holds itself
      to the standards it ships.
- [ ] **X.5** `frontend-craft sync` — regenerate the skill/agent mirror (§15.3,
      post-v1). The generated `AGENTS.md` must state plainly that under Codex and Hermes
      the hooks do not run, so the workflow is prose there and nothing blocks a skipped
      gate.
- [ ] **X.6** `frontend-craft doctor` staleness check — **fails CI when a generated file
      is stale** (the `mrz/frontend-stack` lesson: `AGENTS.md` kept listing three gates
      when four shipped).
- [ ] **X.7** Cross-check test against the Python original — a fixture session's JSON
      from both implementations must agree (the plan's drift mitigation).
- [ ] **X.8** `frontend-craft statusline [--theme X]` — optional.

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
