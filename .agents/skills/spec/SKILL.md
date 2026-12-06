---
name: spec
description: "Writing, changing, approving, or tracing a frontend spec. Load it when the work needs a spec.md — a new task or project request that carries a rule, an edit to an existing spec, the scenarios that go with it, or a question about where the spec stands and which test proves which criterion."
---

# spec — the specification contract

The spec is what the code is checked against. This skill writes it, keeps it
honest, and hands it to the developer for approval. It does not approve it.

Load `craft` first if the request has not been classified yet — the route decides
whether a spec is needed at all. A `quick` request has none.

## When this skill loads

- Writing a new spec for a `task` or `project` request.
- Changing a spec that exists, before or after it was approved.
- Writing the scenarios that go with a spec.
- Checking where the spec stands, or proving that every criterion has its test.

## The contract

`spec.md` follows the format in `PLAN.md` §7.1 and the template the binary
writes (`internal/cli/templates/spec.md`). The rules the parser enforces:

- **Criterion IDs** match `^[A-Z][A-Z0-9]*-\d+$` — `CUI-1`, `PAY-12`. The prefix
  comes from the spec's key, which `spec new` derives from the slug; `--key`
  overrides it.
- **Each criterion has exactly one test**, and that test names the criterion's ID.
  Two tests for one criterion is a warning the trace prints: it is usually two
  criteria, so merge the tests or split the criterion.
- **`Risk: high`** when the change touches auth, payments, routing or
  middleware, an SSR/CSR boundary, i18n, SEO metadata, an API contract, or an
  accessibility-critical flow. It adds the `logic` and `security` lenses to the
  review floor whatever the diff touches.
- **Open questions are the developer's.** A question is answered when its
  Decision cell reads `"<answer> (developer, <date>)"`. `approve` refuses a spec
  with an open question, so the agent asks — it never writes an assumption.
- **Non-goals and invariants are explicit.** Each non-goal removes a way to
  overbuild; each invariant names the layer that owns it and the mechanism that
  enforces it.
- The "Not tested, and why" block names the behaviours deliberately left
  untested, and why.

## Where the files live

```
.claude/fe/specs/<date>-<slug>/
  spec.md       WHAT and WHY — approved once, bound to its SHA-256
  scenarios.md  one "## <criterion ID>" section per criterion — approved second
  tasks.md      the live state: sessions, checklist, checkpoint
  log.md        append-only
  design.md     the project route only — the binary does not create it
.claude/fe/specs/ACTIVE          one line: the active spec directory
.claude/fe/state/approval.json   the developer's approvals — never touch it
```

Everything lives under `.claude/fe/`. **Never** write under `.claude/craft/` or
`.claude/specs/` — `craft-workflow` owns those, and two plugins sharing one
path fight over one active spec.

## The task route

1. **Create the spec.**
   ```bash
   frontend-craft spec new <slug> --route task --title "<title>" --risk <low|high>
   ```
   It writes `spec.md`, `scenarios.md`, `tasks.md` and `log.md`, and points
   `ACTIVE` at the new directory. `--key` sets the criterion prefix — it
   defaults to the slug's first three letters — and `--checkpoint` the real test
   command, which the template leaves as a placeholder you must replace.
2. **Write `spec.md`.** Problem, Non-goals, the Acceptance criteria table, the
   "Not tested, and why" block, the Invariants, the Contracts ("None." when
   nothing external changes), the standards that apply, and the Open questions.
   Delete the template comments — the template says so, and a comment left in a
   criterion row is noise in the trace.
3. **Present the spec and stop.** The developer approves it:
   ```bash
   ! "<plugin root>/bin/frontend-craft approve"
   ```
   The approval is refused if the spec has an open question, if a criterion ID
   breaks the rule, if an ID appears twice, or if the criteria table is empty.
   `frontend-craft spec status` reports where the spec stands: `none`,
   `not approved`, `stale` or `approved`.
4. **Write `scenarios.md`.** One `## <criterion ID>` section per criterion, and
   one line per scenario: `- Given ..., when ..., then ...`. A criterion that
   left the spec keeps its scenarios under `## Retired`. The `frontend-craft
   scenarios …` subcommand is planned in `PLAN.md` §13 and is **not implemented
   yet** — write the file directly.
5. **Present the scenarios and stop.** The developer approves them:
   ```bash
   ! "<plugin root>/bin/frontend-craft approve" --scenarios
   ```
   This refuses until the spec itself is approved, and it carries the spec's
   digest: a spec edited afterwards closes this gate too.
6. **Implement — only after both approvals.** The gate refuses source writes
   while the spec is unapproved, and test writes while the scenarios are
   unapproved.
7. **One test per criterion**, with the ID first in the title:
   `it('CUI-1: given …, when …, then …')`.
8. **Trace it.**
   ```bash
   frontend-craft spec trace
   ```
   `OK` means exactly one test names the criterion, `MISSING` means none does,
   `WARN` means more than one does, and an orphan is a test naming an ID with
   this spec's key prefix that the spec does not define. The command exits 1
   while a criterion is `MISSING` — that is what Gate A reads — and it records
   itself as a check.
9. **Record the checks.**
   ```bash
   frontend-craft check --label tests -- <the real test command>
   ```
   The recorded exit code is the evidence Gate A reads. A check nobody ran is
   not a passing check.
10. **Close the work** through Gate A and Gate B as `skills/craft/SKILL.md`
    describes.

## The project route

Everything above, and:

- **Write `design.md`.** `spec new` does not create it. It records the rendering
  model, where state lives, the component contracts (the props, the events, the
  accessibility contract), and the measurable budgets — performance, bundle,
  accessibility — the work is held to. A budget without a number is a wish.
- **Split the work into sessions in `tasks.md`**, one `## Session N` block per
  session, each with its `State:`, its `Covers:` criterion IDs, and a `Model:`
  line. `frontend-craft spec trace --session N` then traces only the criteria
  that session covers.
- **Close each session through Gate A and Gate B before starting the next.** A
  session is not closed because its code compiles.

## Approval boundaries

- **The agent writes the draft. The developer approves it.** `frontend-craft
  approve` and `frontend-craft approve --scenarios` are the developer's
  commands — the `protect-approval` hook refuses the agent running them, and
  refuses the agent writing `.claude/fe/state/approval.json`, editing the
  allowlist, or setting `CRAFT_FRONTEND_HOOKS=off`.
- **Stop and present.** When the spec needs approval, present it and stop. Do
  not continue into the code "while the developer reads".
- **Do not edit the state.** Nothing under `.claude/fe/state/` is the agent's to
  write, and an approval the agent recorded is not an approval.

## Staleness

Editing `spec.md` after it was approved makes the approval **stale**: the
approval is bound to the file's SHA-256, so `frontend-craft spec status` reports
`stale` and the gate shuts again. The scenarios approval carries the spec's
digest too, so one edit closes both gates.

When that happens, present the changed spec again and let the developer
re-approve. Do not re-approve it yourself, and do not quietly work around the
shut gate.

## Failure and safety rules

- No source file before the spec approval. No test file before the scenarios
  approval.
- Never approve your own work.
- Never report a trace, a check or a gate as green when it did not run. If a
  check cannot run, the state is `blocked` and you name the command.
- When the spec carries an open question, ask the developer. Do not resolve it
  yourself and do not write the assumption into the Decision column.
- Keep the criteria list short and observable. If a row cannot be tested, it
  belongs in "Not tested, and why", not in the table.

## Related

- `skills/craft/SKILL.md` — the router: the route table, the worked examples,
  and what each route runs.
- `PLAN.md` §7.1 — the spec format and the rules the parser enforces.
- `PLAN.md` §13 — the command surface, and what is planned but not implemented.
- `internal/cli/templates/spec.md` — the template `spec new` writes.
