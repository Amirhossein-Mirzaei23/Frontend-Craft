---
name: review-protocol
description: "Loads when acting as a reviewer or adjudicating review findings."
---

# review-protocol — review the diff and produce Gate B evidence

Load [`craft`](../craft/SKILL.md) first. It classifies the request and owns the
workflow route; this skill defines the reviewer contract after that route has
selected review. Do not copy the route table here.

## Review workflow

1. Get the lens floor from the complete repository diff:
   ```bash
   frontend-craft lens floor --json
   ```
2. Resolve the detected stack and read its addendum:
   ```bash
   frontend-craft stack lens
   ```
   Use `frontend-craft lens show <name>` to read every lens named by the floor.
   Read every applicable stack addendum, including the framework-specific traps.
3. Read the whole change. Include committed, staged, unstaged, untracked, and
   deleted files; a deleted test is a deleted guarantee. Do not review only the
   convenient patch. Read the active spec, scenarios, task notes, and recorded
   checks where available. `frontend-craft spec status` identifies the active
   spec and its state; `frontend-craft review status` shows recorded review and
   finding evidence.
4. Review observable behaviour and real defects, not style preferences. Check
   each lens's questions and respect its severity ceiling. Compare the result
   with the spec's criteria, non-goals, invariants, and scenarios.
5. Trace the paths the change can affect: normal, empty, error, slow, retry,
   cancellation, duplicate-action, unauthenticated, and stale-response paths
   when applicable. Check boundaries between server and client, components and
   props, state and derived state, and client validation and server enforcement.
6. Record the round, including all lenses actually covered and concrete
   findings:
   ```bash
   frontend-craft review record --agent reviewer --lenses spec,style,component
   ```
   A round is evidence only after it is recorded. Do not invent a green review
   when a lens or a path could not be checked; record the gap in the review
   notes and report the uncertainty honestly.

The `reviewer` agent's contract is in [`agents/reviewer.md`](../../agents/reviewer.md).
The review may use the stack's addendum as well as the generic lenses; link to
[`stacks/next/lenses.md`](../../stacks/next/lenses.md),
[`stacks/nuxt/lenses.md`](../../stacks/nuxt/lenses.md),
[`stacks/react/lenses.md`](../../stacks/react/lenses.md),
[`stacks/vue/lenses.md`](../../stacks/vue/lenses.md), and
[`stacks/angular/lenses.md`](../../stacks/angular/lenses.md) as applicable.

## Gate B

Gate B is complete only when all of these are true:

- A review round is recorded.
- A reviewer subagent actually ran and was recorded by `agent-gate`.
- Recorded lenses cover the complete lens floor.
- No Confirmed-Critical or Confirmed-High finding remains unadjudicated.

Missing review evidence, missing spawn evidence, insufficient lens coverage, or
unresolved blocking findings prevents completion. Check the recorded result with:

```bash
frontend-craft review status
```

This is evidence, not a declaration. A reviewer round that was written without
a reviewer spawn does not satisfy Gate B, and a round that omits one floor lens
does not satisfy it.

The Gate B contract is specified in [`PLAN.md`](../../PLAN.md), §12, and the
review state is represented by [`internal/state/reviews.go`](../../internal/state/reviews.go),
[`internal/state/spawns.go`](../../internal/state/spawns.go), and the stop-gate
implementation in [`internal/cli/hook_verify_gates.go`](../../internal/cli/hook_verify_gates.go).

## Findings

A finding is a defect or contract violation, not a preference. It must state:

- **ID** — stable finding identifier.
- **Lens** — the lens that found it.
- **Severity** — `critical`, `high`, `medium`, or `low`.
- **Status** — `open`, `confirmed`, or `rejected`.
- **Title** — the concrete defect in one line.
- **Path** — the affected file.
- **Line** — the affected line when known.
- **Criterion ID** — the spec criterion it violates, when applicable.

Use the lens severity ceiling. `style` can report at most Medium; `spec` and
`state` can report at most High; `component`, `accessibility`, `security`, and
`logic` can report Critical. Do not move a correctness problem into `style` to
fit a lower ceiling, or inflate a preference into a higher severity.

`open` means the reviewer has identified a possible issue but is not yet sure
it is a defect. `confirmed` means the reviewer has verified that the defect or
contract violation is real. `rejected` means the reviewer determined that it
is not a defect; this is a review status, not a developer adjudication.
Confirmed-Critical and Confirmed-High findings block completion until the
developer adjudicates them.

Record the actual round and its findings with `frontend-craft review record`:

```bash
frontend-craft review record --agent reviewer --lenses spec,component \
  --finding '{"id":"F-1","lens":"component","severity":"high","status":"confirmed","title":"the controlled value is lost after the request resolves","path":"components/Editor.tsx","line":24}'
```

Reviewers do not fix findings automatically. A finding must remain visible until
the developer decides what to do with it.

## Reviewer boundaries

A reviewer:

- does not edit the reviewed code;
- does not approve the spec;
- does not adjudicate or close findings;
- reports uncertainty, inaccessible files, unrun checks, and review gaps honestly.

Only the developer may run `frontend-craft review adjudicate`. The protection
hook refuses adjudication by the reviewer. The reviewer may record a finding as
`open`, `confirmed`, or `rejected`, but may not turn its own finding into a
completed developer decision.

## Reviewer and deep-reviewer

- **`reviewer`** covers the lens floor and reports concrete findings. Read its
  contract in [`agents/reviewer.md`](../../agents/reviewer.md).
- **`deep-reviewer`** is for high-risk changes or follow-up review. It reads
  every applicable lens, checks stack traps, and traces hidden and error paths
  beyond what the floor alone names. Read its contract in
  [`agents/deep-reviewer.md`](../../agents/deep-reviewer.md).

High risk includes auth, payments, routing, SSR/CSR boundaries, API contracts,
i18n, SEO, and accessibility-critical flows. On a high-risk spec, the logic and
security lenses are required in addition to lenses earned by the changed paths.

## Adjudication

The developer may adjudicate a finding as `accepted`, `fixed`, or `rejected`,
with a note explaining the decision:

```bash
frontend-craft review adjudicate F-1 --status fixed --note "covered by the follow-up change"
```

`accepted` records that the developer accepts the remaining risk; `fixed`
records that the defect was corrected; `rejected` records that the developer
ruled the finding out. Only the developer owns this decision. The
`protect-approval` hook refuses adjudication by the reviewer, and reviewers do
not fix findings automatically.

## Related contracts

- [`skills/frontend-testing/SKILL.md`](../frontend-testing/SKILL.md) — observable
  behaviour, test layers, and the paths that need evidence.
- [`lenses/spec.md`](../../lenses/spec.md), [`lenses/style.md`](../../lenses/style.md),
  [`lenses/component.md`](../../lenses/component.md),
  [`lenses/accessibility.md`](../../lenses/accessibility.md),
  [`lenses/state.md`](../../lenses/state.md),
  [`lenses/performance.md`](../../lenses/performance.md),
  [`lenses/security.md`](../../lenses/security.md), and
  [`lenses/logic.md`](../../lenses/logic.md) — the eight generic lenses.
- Gate B sections in [`PLAN.md`](../../PLAN.md), §12 and §13 — the design
  contract and supported review commands.
