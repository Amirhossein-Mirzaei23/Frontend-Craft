---
name: framework-data
description: "Loads when the work reads or writes data through the framework — a server component, a server action, a route handler, a loader, a composable, an HTTP client, a query cache, or a server route. Use it when adding or changing a fetch, a cache key, a revalidation rule, a mutation, an authentication check on the server, or anything that crosses the server/client boundary."
---

# framework-data — where the data comes from

Use this skill when the work **moves data between the browser and something that
holds data**: a server, an API, a database, an upstream service, a file. It
decides who owns the data, where the request is made, what the cache key is, and
what happens when the request fails, is slow, or returns out of order.

This skill is about **the data boundary**. It is not about the component
contract, about where the client's own state lives, about styling, or about the
choice between a unit test and an e2e test — those live in
[`component-design`](../component-design/SKILL.md),
[`state-management`](../state-management/SKILL.md),
[`styling-discipline`](../styling-discipline/SKILL.md), and
[`frontend-testing`](../frontend-testing/SKILL.md).

## Load and route boundary

Load [`craft`](../craft/SKILL.md) **first**, so the request is classified before
the data workflow is selected. Use the route table in `craft`; do not copy it
here.

Data work is promoted by that table more often than anything else, because the
data layer is where the boundaries are:

- An **API contract** the frontend consumes, a **route, middleware, proxy or
  redirect rule**, an **authentication, authorization, session or token path**, a
  **payment or checkout path**, an **SSR/CSR boundary** — a server component, a
  server action, a server route, or data that crosses the boundary — and a **form
  that mutates data** are all `task` triggers.
- A **change to the rendering model** (SPA to SSR, SSR to static, adding
  streaming) and a **state-management migration** — including adopting a query
  cache as the application's server-state layer — are `project` triggers.

The route decides whether a spec is required. This skill decides what the
spec's data criteria have to name.

## The data boundary

Four questions. Answer them before writing a request.

### 1. Server-owned data, or client-owned state?

**The server owns the truth. The client holds a cache of it, with a lifetime.**

- Data that lives behind an API, a database, or a service belongs to the server.
  The client's copy is a cache entry with a key, a timestamp, and an
  invalidation rule — not a second source of truth.
- Data that only the user just produced — a draft, a selected tab, a collapsed
  panel — is client state, and it never needed a request.
- A value copied into a store to "keep it in sync" with the server is two
  sources of truth. The client reads the server's answer or a derived value
  from it; it does not keep a parallel copy.

When the ownership of a value is the hard question, load
[`state-management`](../state-management/SKILL.md) — it owns that question and
this skill defers to it. What this skill adds is the *server* half: what the
server owns, and what may cross the boundary.

### 2. Server rendering, or client rendering?

Decide **where the request is made**, because the answer changes the security
posture, the payload, and the failure behaviour.

- **Server-side** — the request happens during the server render or inside a
  server route. The secret stays on the server, the user sees the data without
  waiting for a second round trip, and the payload is a curated slice of the
  response.
- **Client-side** — the request happens in the browser after hydration. The
  browser is the requester, so it carries whatever the browser may carry: a
  session cookie, and nothing else.
- **Both** — the server fetches and the client reuses it (a payload, a cache, a
  dehydrated query). This is the normal case for a server-rendered app, and it
  is the case where a duplicate request is easiest to introduce by accident.

A client-side request is not a "smaller" server-side request. It is a request
made by a party the user controls.

### 3. Request scope, or application scope?

On the server, state that lives for the life of the **request** is safe to keep
in a module or a closure for that request. State that lives for the life of the
**process** is shared by every request the process serves.

- A module-level store, a cache, or a mutable variable holding one user's data
  leaks into the next user's request. This is the single most damaging bug in a
  server data layer, and it is invisible in development with one user.
- A cache keyed only by the URL is shared across users unless the key carries
  the identity — or unless the cached value is public by construction.
- Anything that holds request-specific data must be created per request, or
  explicitly keyed per request.

### 4. Public data, or a secret?

**Everything the browser can see is public.** That includes:

- a value in a `NEXT_PUBLIC_`, `VITE_`, `NUXT_PUBLIC_`, or equivalent
  environment variable — the prefix is a promise that the value ships to the
  browser;
- a value in a config module the client bundle imports;
- a value in a prop, a query parameter, a cookie the client reads, or a
  server-to-client payload;
- a value in a server-rendered page's markup.

An API key, a database password, a signing secret, a service-account token, and
a private upstream response are **server-only**. The prefix decides where the
value may be read; a secret behind a public prefix is a leaked secret with extra
steps.

## The data lifecycle

Every request has a lifecycle, and every state in it is a **render**, not a
boolean. The states below are the ones the spec has to name.

| State | What it means | What the UI does |
|---|---|---|
| **initial loading** | the first request for this key is in flight | renders the loading state; no stale data shown as if it were fresh |
| **cached / reused** | an answer for this key already exists | renders the cached value; may show a background refresh, and says so if it does |
| **empty** | the request succeeded and there is nothing to show | renders the empty state — **not** the loading state, and **not** an error |
| **success** | the request returned usable data | renders the data |
| **error** | the request failed or returned something unusable | renders the error, with the failed operation named and a way forward |
| **retry** | the user asked for the same request again | returns to loading; the previous error is cleared |
| **cancelled** | the request was abandoned before it returned | renders nothing that implies failure; the answer is discarded |
| **stale** | a newer answer arrived while an older one was in flight | the newer answer is the one shown |
| **invalidated** | a mutation made the cached answer wrong | the cache entry is dropped or refetched, by a rule |

Rules that follow:

- **Loading, empty, success and error are four different renders.** The most
  common data bug is an empty result that renders the loading spinner forever,
  because empty and loading share a branch.
- **Empty is a success.** The request worked; there was nothing there. Treating
  it as an error puts a red banner over a normal situation.
- **An error names the failed operation and what the user can do** — retry, go
  back, sign in. "Something went wrong" is not a state description.
- **Cancellation is not an error** and must not write its answer into the cache.
- **A stale answer never wins.** The newest answer for a key is the one shown.
- **Invalidation is a written rule**, not a habit: after this mutation, these
  cache entries are invalidated, and the invalidation names them. "Refresh
  everything" is not a rule; it is a performance bug with extra steps.

## SSR and hydration

- **Do not fetch twice.** When the server already fetched the data, the client's
  first render must reuse it rather than issuing the same request again. Two
  copies of the same truth, produced by two requests, disagree — and the
  disagreement shows up as a flash, a mismatch, or a request the server did not
  expect.
- **The first client render must match the server render.** The first render
  uses the server's data — from the payload, the cache, or the dehydrated
  query. It does not start from an empty state and fill in later, and it does
  not read `Date.now()`, `Math.random()`, `window`, or a locale-dependent
  formatter. A mismatch is a broken page and a console full of warnings.
- **Only supported values cross the boundary.** A payload carries plain data:
  primitives, arrays, plain objects, and dates as strings or timestamps. A
  function, a class instance, a `Map`, a `Set`, a `Date` that is not
  serialised, or a subscription cannot cross it. If a value cannot be
  serialised, it does not cross — it is re-derived on the other side.
- **Do not leak request-specific data across users.** The payload is built per
  request, from the request's own identity. It is not assembled from a
  module-level object that the previous request also touched.
- **Server code never reads browser-only APIs.** `window`, `document`,
  `localStorage`, `sessionStorage` and `IndexedDB` do not exist during SSR. A
  guard that assumes it ran is a bug that only shows on the server.
- **Send the fields the UI needs, not the record the server has.** The payload
  crosses the boundary with everything in it. The whole user record, the
  internal flags, the private fields — all of it becomes public to whoever can
  read the response.

## Request correctness

- **The cache key is stable and complete.** The key carries everything that
  changes the answer: the resource, the identity, the parameters, the locale,
  the filters. Two requests with the same key must have the same answer; two
  requests with different answers must not share a key.
- **Deduplicate.** Two components asking for the same key at the same time get
  one request, not two. The framework's data primitive usually does this; a
  hand-rolled `useEffect` fetch usually does not.
- **Abort and clean up.** A request that is no longer needed is aborted and its
  subscription, timer, and listener are torn down. A response that arrives after
  the component unmounted writes into nothing.
- **Handle the race.** Two requests for the same resource can come back in the
  wrong order; the older one must not overwrite the newer one. Use an abort
  signal, a request id, or a generation counter — pick one and apply it
  consistently. Also handle the **mutation-then-refetch** race: a refetch
  started before the mutation landed can carry the old value back over the new
  one.
- **The cache lifetime is explicit.** "Cached until the page reloads" is not a
  policy; a stale time, a revalidation window, or "not cached" is. A value
  cached forever is a value that is eventually wrong.
- **Revalidation or invalidation is explicit.** A read that must not go stale
  says how it is refreshed — on navigation, on an interval, on focus, on a
  mutation. A write says what it invalidates.
- **No accidental "fetch everything".** A page that loads every table, every
  filter, and every recommendation before it can render is a page that is slow
  for everybody and correct for nobody. Fetch what the view needs, lazily,
  where the framework supports it.

## Authentication and security

- **Secrets and privileged credentials stay server-side.** The browser does not
  hold an API key, a service token, or a signing secret — not in a bundle, not
  in a prop, not in a query parameter, not in a client-readable cookie.
- **Authenticate and authorise inside the mutation boundary.** A server action,
  a route handler, and a server route each check the session and the
  permission themselves. The client-side check is a courtesy that the user can
  skip; the server-side check is the control.
- **Never trust client-provided identity or permissions.** A user id, a role, a
  tenant, an owner, a price, and a permission taken from the request body are
  claims, not facts. The server derives them from the authenticated session.
- **Do not expose a private upstream response through a public payload.** A
  proxy that forwards an upstream response verbatim forwards its headers, its
  fields, and its errors — including the ones the client was never meant to
  see. Send a curated shape.
- **Validate external data before rendering or storing it.** An upstream
  response is untrusted input: validate the shape, coerce the types, handle the
  missing field. An unvalidated response that reaches a template is an
  injection point, and one that reaches a store is a poisoned cache entry.
- **A redirect target is checked**, not echoed — a redirect whose target comes
  from the query string is an open redirect.
- **A URL's scheme is fixed.** A URL built by concatenating a user value into
  a scheme can be a `javascript:` URL.

## Mutations

- **A read is not a write.** Reads may be cached, deduplicated, and retried; a
  write may not be retried blindly, and its result is not a cache entry.
- **Duplicate submissions are prevented.** One in-flight guard per mutation: a
  disabled control, a guard flag, or an idempotency key on the server. Two
  payments are two payments.
- **The states are defined:** pending (the UI says so), success (what changed,
  and what is now stale), failure (the error is shown where it happened), and
  cancellation (the request is aborted, not merely hidden).
- **The invalidation rule is written down.** After this mutation, these keys
  are invalidated, and this refetch happens. The rule names the keys.
- **Optimistic updates are coordinated with `state-management`,** not invented
  here: the optimistic write, the rollback, the in-flight guard, and the
  invalidation belong to the state rules, and the request belongs to this skill.
  Load [`state-management`](../state-management/SKILL.md) when the change is
  optimistic.
- **The server revalidates the mutation's input.** A client-side check is a
  courtesy; the server is the rule.

## Framework guidance

Keep it short; each pack's addendum carries the stack's own traps, and this
guidance does not repeat them.

### React and Next.js

- **Server Components vs. Client Components.** A component that only reads
  props and renders markup stays on the server. `'use client'` is added at the
  narrowest possible boundary — and never for a styling reason, because a
  client boundary ships JavaScript to the browser.
- **Server actions** are a mutation surface: they are public endpoints that the
  browser can call. They validate their input, authenticate and authorise
  inside the action, and revalidate or invalidate what they changed.
- **Route handlers** (`app/api/…/route.ts`) are HTTP endpoints: they own the
  method, the status codes, the validation, and the authorisation.
- **Serializable props.** Only plain data crosses the server/client boundary.
- **Request caching and revalidation** are declared, not implicit: the cache
  key, the stale time, and the revalidation trigger are decisions.
- **Authentication inside the server-side mutation boundary** — in the action
  and in the route handler, not only in the client component that calls them.

### Nuxt

- **`useAsyncData`** for a request whose key and payload you control;
  **`useFetch`** for the common case where the URL is enough. Both have a
  **stable key**, and an unstable key re-fetches and duplicates the payload.
- **The SSR payload is reused** on the client, so the first client render does
  not repeat the server's request.
- **`lazy`** defers the request until the component that needs it mounts;
  **`immediate`** controls whether it runs at setup. Both are decisions with
  consequences for the first render.
- **`server/` routes** are a server boundary: they hold the secrets, and their
  runtime-only APIs stay on the server.
- **Runtime configuration and secrets**: the public prefix marks a value as
  public; everything else belongs to the server side.

### Vue

- **Composables are the data boundary.** A composable that fetches owns the
  request, the states, and the cleanup; it returns refs and actions and does
  not leak its internals.
- **Pinia is a client-state boundary, not a server-state one.** Server data
  read through a store is a cache with an invalidation rule; the store is not
  the owner of the truth.
- **Request cleanup** — abort the request and release the subscription when the
  owning scope is disposed.
- **SSR-safe initialisation**: the first render uses the server's data, and
  browser-only APIs are read after mount.
- **Server data stays distinct from client state**: a fetched list and a
  locally-edited draft are two different things, and the composable says which
  is which.

### Angular

- **`HttpClient`** is the HTTP boundary; the interceptor chain is where auth
  headers, error mapping, and the base URL live.
- **Signals and RxJS** are two ways to consume the same stream. A signal holds
  the current value; an observable is the stream. Do not keep both copies of
  the same truth.
- **Cancellation uses the right operator**: `switchMap` for latest-wins (a
  new request cancels the previous one), `concatMap` for order-preserving
  sequences, `exhaustMap` to ignore a new request while one is in flight.
- **Teardown for every subscription** — `takeUntilDestroyed`, or an explicit
  unsubscribe.
- **Interceptors** are the single place for the auth header and for turning an
  error status into a typed error the UI can render.
- **Error and retry boundaries** are explicit: which errors are retryable, what
  the retry does, and where the error surfaces.
- **SSR transfer/hydration**: where the platform transfers server state to the
  browser, the transferred value is serialisable and per-request.

## A framework data primitive, or a direct request?

Use the **framework's data primitive** when it exists and does the job:

- it dedupes by key, handles abort and cleanup, survives re-renders, and
  participates in the framework's SSR payload — a hand-rolled effect fetch
  usually re-implements these badly;
- it gives the cache a key, a lifetime, and an invalidation mechanism;
- it keeps the loading, empty, error, and stale states consistent across the
  app.

Use a **direct request** (`fetch`, `HttpClient`) when:

- the request is a one-off that nothing else will need — a form submit, a
  download, a health check, a beacon;
- the framework offers no primitive for this shape and the request is genuinely
  single-use;
- the request is inside a server boundary anyway — a route handler, a server
  action, a server route — where the browser is not the requester.

The choice is not ideological: a direct request that ignores the cache rules
above is a bug waiting for a second consumer.

## When the request belongs in a server boundary

Move the request to the server when:

- it needs a secret, an internal network, or a privileged credential;
- the response contains anything the user must not see — other users' data,
  internal fields, an upstream error body;
- it should not run for every visitor — it is expensive, rate-limited, or
  billed per call;
- the answer must be the same for every user — a public, cacheable read that
  belongs in a CDN or a server cache;
- it is a mutation that must be authorised and audited on the server.

Keep it in the client when the request needs the user's session, the request is
per-user and cheap, and nothing secret is involved.

## Reference material

- [`state-management`](../state-management/SKILL.md) — who owns a value, the
  async state machine, mutations with rollback and invalidation, and
  persistence.
- [`component-design`](../component-design/SKILL.md) — the component contract
  the data renders into.
- [`state` lens](../../lenses/state.md) — the server/client split, duplicated
  truth, hydration-safe initialisation.
- [`logic` lens](../../lenses/logic.md) — transitions, error and empty paths,
  races in async UI.
- [`security` lens](../../lenses/security.md) — client-exposed secrets, the
  `NEXT_PUBLIC_` rule, SSR data leakage, unsafe URLs, open redirects.
- [`performance` lens](../../lenses/performance.md) — bundle cost of a client
  data layer, layout shift, lazy boundaries.
- The stack addenda — [`react`](../../stacks/react/lenses.md),
  [`next`](../../stacks/next/lenses.md), [`vue`](../../stacks/vue/lenses.md),
  [`nuxt`](../../stacks/nuxt/lenses.md), [`angular`](../../stacks/angular/lenses.md) —
  each states what the lenses above mean for that stack.
- [`state management standards`](../../standards/state_management_standards.ai.md)
  and [`frontend performance standards`](../../standards/frontend_performance_standards.ai.md)
  — plugin defaults for state boundaries, caching, SSR, and performance cost.

## Implementation workflow

1. **Classify the route.** Load `craft`. An API contract, an SSR/CSR boundary,
   an auth path, or a mutation is `task`; a rendering-model change or a
   query-cache migration is `project`.
2. **Identify the data owner and the trust boundary.** Who holds the truth,
   where the request is made, what is request-scoped, and what may not leave
   the server.
3. **Define the request key and the cache lifetime.** Everything that changes
   the answer is in the key; the stale time or the revalidation trigger is
   written down.
4. **Define the behaviour of every state** — loading, empty, success, error,
   retry, cancellation — and what invalidates the entry.
5. **Define the auth and the serialisation rules.** What the server checks,
   what crosses the boundary, and what the payload contains.
6. **Define the mutation's invalidation rule**, and its duplicate-submission
   guard. Coordinate optimistic behaviour with `state-management`.
7. **Implement the smallest framework-native data flow** that satisfies the
   above: the framework's primitive where it fits, a direct request where it
   genuinely does not.
8. **Verify the SSR, hydration, race, and failure paths** — no duplicate
   request, a matching first client render, a stale answer that cannot win, and
   an error that has a path.

## Testing guidance

Test the **observable data behaviour**, not the request plumbing:

- the states are distinguishable — the loading render differs from the empty
  render, and both differ from the error render;
- the empty result is a success, not an error;
- the error names the operation and the retry works: after an error, the retry
  goes back to loading and then to the new outcome;
- the stale-response edge: the older of two answers does not overwrite the
  newer;
- the cancellation edge: the answer of an abandoned request lands nowhere, and
  does not enter the cache;
- the dedup edge: two consumers of one key cause one request;
- the invalidation edge: after the mutation, the named key is refetched and
  shows the new value;
- the authorisation edge: the server refuses the mutation without a valid
  session, and the refusal is the server's, not the client's;
- the payload edge: the serialised payload contains the fields the UI needs and
  not the ones it does not;
- the hydration edge: the first render equals the server render.

Name the criterion ID in the test title so `frontend-craft spec trace` can prove
the mapping. Assert on what a user can observe — rendered output, the number of
requests, the error that is shown — not on the internals of the data primitive.

The [`frontend-testing`](../frontend-testing/SKILL.md) skill now covers which
layer proves the data behaviour and what the assertion looks like. This section
does not duplicate it: it covers the data behaviour to assert, not the choice of
unit versus e2e, the mocking strategy, the assertion library, or the runner.

## Review checklist

- The route was classified before the data flow was chosen.
- The owner of the data is named: the server owns the truth, the client holds a
  cache with a lifetime.
- The request's location is decided: server, client, or server-then-reuse.
- Request-scoped data is not held in module scope; the cache key carries the
  identity when the data is per-user.
- No secret, API key, or privileged credential is reachable from the browser;
  no public-prefixed variable holds one.
- The cache key is stable and complete; identical keys mean identical answers.
- Duplicate requests for one key are deduplicated.
- Every request is aborted and cleaned up when it is no longer needed.
- The race is handled: a stale answer cannot overwrite a newer one, including
  after a mutation-then-refetch.
- The cache lifetime and the revalidation or invalidation trigger are explicit.
- No page fetches everything it does not need.
- The server renders and the first client render match; the server's data is
  reused rather than re-fetched.
- The payload carries only serialisable values, and only the fields the UI
  needs.
- No request-specific data leaks into another user's request.
- No browser-only API is read in server code.
- Server actions and server routes authenticate and authorise **inside** the
  server boundary, and re-validate their input.
- Client-provided identity, role, ownership, and price are never trusted.
- External responses are validated before being rendered or stored.
- A read is not treated as a write: no blind retry of a mutation, no mutation
  result cached as if it were a read.
- The duplicate-submission guard exists; pending, success, failure, and
  cancellation are defined.
- The invalidation rule after a mutation names the keys it invalidates.
- Optimistic updates follow the `state-management` rules, including the
  rollback.
- The tests assert the observable states, the race, the cancellation, the
  authorisation refusal, and the payload shape, and they name their criterion
  IDs.

## Related

- [`craft`](../craft/SKILL.md) — the route table, the worked examples, and the
  D2 build rule.
- [`state-management`](../state-management/SKILL.md) — who owns a value, the
  async state machine, mutations and rollback.
- [`component-design`](../component-design/SKILL.md) — the component contract
  the data renders into.
- [`styling-discipline`](../styling-discipline/SKILL.md) — the states a data
  result renders as, and their appearance.
- [`state` lens](../../lenses/state.md) — the server/client split and hydration.
- [`logic` lens](../../lenses/logic.md) — transitions, error paths, and races.
- [`security` lens](../../lenses/security.md) — secrets, the SSR boundary, and
  unsafe data.
