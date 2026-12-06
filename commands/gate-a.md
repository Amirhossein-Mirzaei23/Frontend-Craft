---
description: Check the current Gate A evidence for frontend work
argument-hint: [status or optional check context]
---

Load the `craft` skill and the `validation-discipline` skill first. Inspect the
active spec with `frontend-craft spec status`, then run `frontend-craft spec trace`
and `frontend-craft stack checks`.

Run each applicable resolved check through `frontend-craft check --label <name> --
<command>`, including only checks that actually apply to the current diff. Record
real exit codes and report missing or stale evidence as blocked. Do not implement
check tiers, `ui-state`, or other Phase 6 behavior, and do not approve the spec.
