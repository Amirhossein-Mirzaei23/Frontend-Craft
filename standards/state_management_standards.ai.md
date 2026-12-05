# State Management Standards

Plugin default for local, shared, server/cache, URL, form, and persisted state.
Use the detected stack addendum for framework-specific ownership and lifecycle
rules.

## Ownership and shape

- Every value MUST have one owner and one source of truth. Readers MAY derive
  projections, but MUST NOT create a second writable copy.
- Local state SHOULD remain local. Shared/client state belongs in a store or
  provider only when the same value has multiple readers or a lifecycle that
  requires it. A store MUST have a typed API and explicit writers.
- Server/cache state MUST remain distinguishable from client state, with a stable
  key, lifetime, and invalidation rule. URL state belongs in the URL when users
  need to link, reload, or share it. Forms MUST own their fields and submission
  state deliberately.
- Derived values MUST be computed from source state rather than stored. A store is
  not a solution for a long file, a single reader, or a value already managed by
  the framework cache.

## Transitions and mutations

- Async state MUST distinguish idle, loading, success, empty, error, retry,
  cancellation, reset, and invalidation when those states apply. Empty MUST NOT
  be treated as error or loading.
- Mutations MUST define pending, success, failure, and cancellation behaviour and
  MUST prevent duplicate submission. Optimistic updates MUST have an exact
  rollback; money, permissions, and destructive operations SHOULD wait for server
  confirmation.
- Every mutation MUST state what it invalidates or revalidates. Older responses
  MUST NOT overwrite newer responses, including mutation/refetch races.

## Persistence and boundaries

- Persisted state MUST carry a version, be validated on restore, and have a safe
  fallback. It MUST NOT overwrite fresher server data without an explicit rule.
- Browser-only storage MUST be guarded from server execution. The first client
  render MUST match the server render, and server/client payloads MUST contain only
  serialisable values.
- Request-scoped state MUST be created per request. It MUST NOT live in shared
  server module state where it can leak between users.

## Related guidance

- [`state-management`](../skills/state-management/SKILL.md) — ownership, transitions,
  forms, persistence, rollback, and hydration.
- [`framework-data`](../skills/framework-data/SKILL.md) — server data, cache keys,
  requests, authentication, and SSR boundaries.
- [`state` lens](../lenses/state.md), [`logic` lens](../lenses/logic.md), and
  [`security` lens](../lenses/security.md) — review questions.
- Detected stack addenda: [`Next`](../stacks/next/lenses.md),
  [`Nuxt`](../stacks/nuxt/lenses.md), [`React`](../stacks/react/lenses.md),
  [`Vue`](../stacks/vue/lenses.md), and [`Angular`](../stacks/angular/lenses.md).
