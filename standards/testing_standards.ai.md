# Testing Standards

Plugin default for frontend test design and review. Use the lowest layer that
proves the observable behaviour honestly.

## What to test

- Unit tests SHOULD prove pure functions, parsers, formatters, reducers, and
  validation rules. Component or integration tests SHOULD prove public inputs,
  outputs, rendered states, callbacks, and data wiring. Accessibility tests MUST
  prove machine-checkable names, roles, focus, and keyboard behaviour where it is
  part of the contract.
- SSR/hydration tests MUST cover server/client agreement and payload reuse when
  those boundaries change. E2E tests SHOULD be reserved for browser-only paths,
  routing, real integration, and flows lower layers cannot prove.
- When a spec exists, exactly one test MUST name each criterion ID, with the ID in
  the test title. Tests MUST prove observable behaviour, realistic business rules,
  invariants, and public contracts rather than incidental implementation details.
- Tests SHOULD cover applicable loading, empty, success, error, retry,
  cancellation, stale-response, keyboard/focus, authentication, mutation-race,
  and hydration paths. Intentional non-coverage and framework behaviour MUST be
  documented with the reason.

## Determinism

- Tests MUST be isolated and deterministic. Reset mocks, stores, timers,
  subscriptions, and mounted components; clean up listeners and requests.
- Tests MUST NOT depend on test order, random data, wall-clock timing, external
  services, or an uncontrolled network. Async races MUST control the order of
  responses explicitly.
- Tests MUST NOT use snapshot spam or unstable snapshots. Prefer focused behaviour
  assertions; snapshot only a stable shape that is itself the contract.
- Implementers MUST run the repository's established test path and report the
  exact command and result.

## Repository decisions

- Storybook's test-runner remains the only visual/component-testing tool selected
  for v1. Q2 about the Storybook Vitest addon remains unresolved; do not choose or
  claim a resolution for it.
- Phase 6 tiered checks are not implemented. Do not claim a tiered check command
  or a deep-check gate exists.

## Related guidance

- [`frontend-testing`](../skills/frontend-testing/SKILL.md) — layer selection,
  observable behaviour, states, and isolation.
- [`review-protocol`](../skills/review-protocol/SKILL.md) — review evidence and
  applicable lenses.
- [`spec`](../skills/spec/SKILL.md) — criterion IDs, traceability, and approvals.
- [`spec`](../lenses/spec.md), [`component`](../lenses/component.md),
  [`accessibility`](../lenses/accessibility.md), [`state`](../lenses/state.md), and
  [`logic`](../lenses/logic.md) lenses — review questions.
