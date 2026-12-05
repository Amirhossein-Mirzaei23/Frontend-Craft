---
name: debugging
description: "Loads when a frontend failure, regression, flaky test, or unexpected state requires diagnosis before a fix."
---

# debugging — follow the evidence to the first wrong transition

Load [`craft`](../craft/SKILL.md) first when route classification matters. Keep the
fix within the approved scope; promote the route if diagnosis reveals a new rule or
boundary.

## Evidence-first workflow

1. Reproduce the reported failure once when its cause is not already visible.
2. State the observed symptom and the expected behaviour.
3. Reduce the failure to the smallest affected path.
4. Inspect the data, state, rendering, server/client, and test boundaries.
5. Find the first incorrect value or transition; do not patch only the final symptom.
6. Compare normal, empty, error, slow, retry, cancellation, and race paths when
   those paths apply.
7. Use logs, focused tests, diffs, and stack-specific diagnostics as evidence.
8. Fix the root cause with the smallest scoped change.
9. Add or update a regression test for a plausible consumer-visible bug.
10. Rerun the focused check and relevant caller checks after the fix.

Never suppress errors, add blanket retries, catch everything, or special-case one
fixture. Report pre-existing failures separately from failures introduced by the
change.

## Related guidance

Use [`frontend-testing`](../frontend-testing/SKILL.md) for observable regression
coverage, [`framework-data`](../framework-data/SKILL.md) for request and SSR races,
and [`state-management`](../state-management/SKILL.md) for state ownership and
transitions. Record rerun evidence with
[`validation-discipline`](../validation-discipline/SKILL.md).
