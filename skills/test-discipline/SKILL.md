---
name: test-discipline
description: "Loads when designing, adding, or reviewing frontend tests and their mapping to acceptance criteria."
---

# test-discipline — tests that prove the contract

Load [`craft`](../craft/SKILL.md) first when route classification matters. Defer to
[`frontend-testing`](../frontend-testing/SKILL.md) for test-layer selection and
observable behaviour; this skill keeps the test contract disciplined.

## Test rules

- Use short, meaningful acceptance criteria with `MUST` or `SHOULD` classes. A
  task requires exactly one test naming each spec criterion ID.
- Distinguish business rules, invariants, external contracts, and framework
  behaviour. Do not test framework behaviour unless project wrappers or
  configuration change it.
- Prefer deterministic behaviour assertions over implementation details. Avoid
  snapshot spam and incidental structure.
- Test realistic failure modes, not only the happy path. When applicable cover
  loading, empty, success, error, retry, cancellation, stale responses, keyboard,
  focus, hydration, auth, and mutations.
- Isolate tests: reset mocks, stores, timers, subscriptions, and mounted
  components; control races and cleanup explicitly.
- Update tests when the contract intentionally changes, without pinning incidental
  implementation details. Record behaviours intentionally not tested and why.

## Related guidance

Use [`state-management`](../state-management/SKILL.md) for state transitions,
[`framework-data`](../framework-data/SKILL.md) for request and SSR boundaries, and
[`component-design`](../component-design/SKILL.md) for component contracts. Record
checks through [`validation-discipline`](../validation-discipline/SKILL.md), and do
not write tests across an unapproved scenarios boundary described by `craft`.
