# SPEC: {title}

Key: {key} · Route: {route} · Risk: {risk}
Created: {date}

<!-- spec.md is the WHAT and the WHY. The developer approves it once, and the
     approval is bound to this file's SHA-256. Keep state and progress out of it:
     they go in tasks.md and log.md. A change here closes the gate until the
     developer approves the change. Delete every comment before approval. -->

## Problem

<!-- 2 to 4 sentences. What is wrong or missing, for whom, and how we know. -->

## Non-goals

<!-- What this change will not do. Each line removes a way to overbuild. -->
- 

## Acceptance criteria

<!-- One observable behavior per row, in EARS form. Each row gets exactly one
     test, and that test names the ID in its title. Class comes from
     test-discipline. Keep the list short: MUST and SHOULD classes only. -->

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| {key}-1 | WHEN <trigger>, THE <component> SHALL <observable response>. | BUSINESS RULE | <the realistic bug this catches> |

Not tested, and why:
- <behavior> — FRAMEWORK BEHAVIOR

## Invariants

<!-- State that must stay true after every code path. Name the layer that owns
     it and the mechanism. -->
- INV-1 — <invariant> — owned by <layer> — enforced by <constraint | check>

## Contracts

<!-- Changed props, route payloads, server boundaries, API shapes the frontend
     consumes. Write "None." when nothing external changes. -->
None.

## Validation decisions

<!-- From validation-discipline. Only the meaningful checks. -->
- <invariant> — REQUIRED — enforced in <layer>

## Standards that apply

<!-- The sections the implementer and the reviewer must read. Use the names
     `frontend-craft std` prints. Keep it to what this change touches. -->
- component_design_standards: Props contract, Composition
- accessibility_standards: Names, Keyboard
- Checkpoint: `<the real test command>`

## Open questions

<!-- Only questions that change scope, data, behavior, security, or rollout.
     Ask every question, and write the developer's answer in Decision as
     "<answer> (developer, <date>)". Never write an assumption: approve refuses
     a spec with an open question. -->
| Question | Options | Decision |
|---|---|---|
