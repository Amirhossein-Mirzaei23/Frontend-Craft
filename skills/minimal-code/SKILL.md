---
name: minimal-code
description: "Loads for any frontend implementation or refactor to keep the change within its approved contract and route scope."
---

# minimal-code — change only what the contract requires

Load [`craft`](../craft/SKILL.md) first when route classification matters. Use its
route and approval boundaries; do not copy the route table here.

## Operating rules

- Implement the smallest change that satisfies the approved contract.
- Keep non-goals explicit. Distinguish required behaviour from optional polish.
- Avoid speculative abstractions, future-proofing, unrelated cleanup, and clever
  generalisation. Prefer boring, readable code.
- Do not add duplicate state, duplicate sources of truth, or unnecessary wrappers.
- Preserve existing public contracts unless the approved scope changes them.
- Remove dead code made obsolete by the change, but do not broaden cleanup beyond
  that consequence.
- Avoid dependencies unless there is a concrete need that the repository cannot
  meet with its existing tools.
- When the scope grows beyond the original request, stop and promote the route
  rather than silently expanding the implementation.

## Related guidance

Use [`component-design`](../component-design/SKILL.md) for component contracts and
composition, [`state-management`](../state-management/SKILL.md) for ownership and
sources of truth, [`framework-data`](../framework-data/SKILL.md) for data boundaries,
and [`styling-discipline`](../styling-discipline/SKILL.md) for styling scope.
