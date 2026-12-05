---
name: validation-discipline
description: "Loads when selecting, running, or reporting checks for a frontend change, especially before Gate A or after a fix."
---

# validation-discipline — evidence for the changed behaviour

Load [`craft`](../craft/SKILL.md) first when route classification matters. Preserve
its approval and gate boundaries, and use [`spec`](../spec/SKILL.md) for criteria and
traceability.

## Choose checks

- Derive validation from the acceptance criteria, invariants, contracts, and the
  detected stack. Choose the smallest meaningful set that proves the change.
- Separate checks into required, conditional, and deep checks. Include format,
  lint, type, test, build, accessibility, e2e, and performance checks only when
  the changed surface requires them.
- Apply D2: build is required for route or server changes, not for changes limited
  to components, styles, hooks, or stores.
- Use real repository commands only. Record applicable checks with:
  `frontend-craft check --label <name> -- <command>`.
- Never claim a check passed if it was not run. Stale output is not current evidence.
  Rerun checks after code changes.
- Report blocked, skipped, unavailable, and failed checks honestly, including the
  command and why it could not provide evidence.

## Boundaries

Do not bypass developer approval, scenarios approval, or Gate A/Gate B requirements
from [`craft`](../craft/SKILL.md). A check record is evidence of the command that ran,
not permission to change the scope or close an approval boundary.

For test-layer choices, defer to [`frontend-testing`](../frontend-testing/SKILL.md);
for review evidence, use [`review-protocol`](../review-protocol/SKILL.md). Do not claim
commands or check tiers that the repository does not implement.
