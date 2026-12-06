---
name: frontend-testing
description: "Loads when choosing assertions, writing a test, or deciding unit versus e2e coverage. Use it when adding or fixing a test for a frontend component, a state transition, a data request, an accessibility behaviour, an SSR boundary, or a browser flow — and when deciding which layer a behaviour belongs to."
---

# frontend-testing — what to prove, and where

Use this skill when the work **proves that something works**. It decides which
behaviours deserve a test, which layer proves them, what the assertion looks
like, and how the test stays isolated and deterministic.

This skill is about **evidence**. It is not about the component contract, about
where state lives, about how the framework fetches data, or about how the UI is
styled — those live in [`component-design`](../component-design/SKILL.md),
[`state-management`](../state-management/SKILL.md),
[`framework-data`](../framework-data/SKILL.md), and
[`styling-discipline`](../styling-discipline/SKILL.md).

## Load and route boundary

Load [`craft`](../craft/SKILL.md) **first**, so the request is classified before
the testing workflow is selected. Use the route table in `craft`; do not copy
it here.

The route decides what evidence is owed:

- On `quick` there is no spec and no gate. A focused check still runs, and a
  test is written when the change carries behaviour that would otherwise be
  unproven.
- On `task` the criteria are the contract, and **one test per criterion** is
  what Gate A reads.
- On `project` the sessions each carry their own criteria and their own
  evidence.

A test file written before the scenarios are approved is refused by the gate;
that is the rule in `craft`, not a preference of this skill.

## The testing boundary

Five rules. Everything below is an application of them.

### 1. Test observable behaviour and public contracts

A test proves what a **caller or a user can observe**: the rendered output, the
accessible name, the callback that fired with what payload, the request that was
made, the state the UI is now in.

It does not prove the internals: the number of times a private function ran, the
presence of a private field, the shape of a hook's return value, the presence of
a CSS class used as a styling hook. Those break on every refactor and prove
nothing about the contract.

The one exception is a **pure function with no observable surface** — a parser,
a formatter, a money calculation. Test it directly; that is what a unit test is
for.

### 2. Prefer behaviour assertions over implementation details

Assert on the outcome, not on the mechanism. "The list shows three items after
the request resolves" beats "the loader function was called once". "The button
is disabled while the request is in flight" beats "the spinner is rendered".

### 3. When a spec exists, use the criterion IDs

Every test for a criterion names that criterion's ID, and the ID is the first
thing in the test title. `frontend-craft spec trace` reads the title to prove
the mapping, and Gate A refuses a spec whose criteria are not all covered.

### 4. Exactly one test per criterion

One criterion, one test. Two tests naming one criterion is usually two
criteria wearing one name: merge them or split the criterion. A test naming no
criterion is a test the trace reports as extra — scope the diff invented.

The exception is a genuine split — a behaviour that cannot be asserted in one
test — and even then the extra test names the criterion and says which part it
covers.

### 5. No tests written to raise coverage

A test exists because a behaviour matters and would otherwise be unproven. A
test that exists to move a number is a maintenance cost with no evidence
behind it, and it is the first thing a team deletes.

### 6. No snapshot spam, and no unstable snapshots

A snapshot is a tool, not a default:

- **Do not snapshot whole trees.** A snapshot of a rendered component records
  every class, every attribute, and every implementation detail; it fails on
  every unrelated change and nobody reads the diff.
- **Snapshot the narrow thing** when the shape is the contract and the shape is
  stable: a generated markup fragment, a serialised payload, a list of keys.
- **Never snapshot anything unstable**: a date, a timestamp, a random id, a
  hash, a path, an ordering that depends on the network, a rendered number that
  depends on the locale. An unstable snapshot is a flaky test that people learn
  to re-record.
- **Assert on behaviour when the behaviour is what matters.** A snapshot of the
  empty state of a list is worse than an assertion that the empty message is
  rendered.

## Choosing the layer

Each layer proves something the layer below cannot. Choose the **lowest** layer
that proves the behaviour honestly.

| Layer | Proves | Does not prove |
|---|---|---|
| **Unit** | a pure function, a formatter, a reducer, a parser, a validation rule | that the component renders it, or that the user sees it |
| **Component** | one component's contract: its props, its states, its accessible name, its callbacks | that the route wires it correctly, or that the server answers |
| **Integration** | several units together: a component and its data layer, a form and its validation, a page and its store | that a real browser really renders it |
| **Browser / e2e** | the user's path through a running application: routing, real network, real browser | everything — it is slow, and it fails for reasons unrelated to the change |
| **Accessibility** | the machine-checkable accessibility rules on a rendered page or component | the judgement a human makes — focus order that reads badly, a label that describes the wrong thing |
| **SSR / hydration** | that the server render and the first client render agree, and that the server's data is reused | the interactive behaviour after hydration |
| **Storybook** | a component in isolation, in every state, without the application around it | the application's behaviour, the routing, the real data |

Rules:

- **Do not reach for the browser when a component test proves the behaviour.**
  An e2e test is the most expensive evidence in the product and the least
  specific: it fails when the network is slow, when a fixture is stale, when a
  browser updates. Use it for the paths that only exist in a browser.
- **Do not reach for a component test when a unit test proves the behaviour.**
  The same rule, one level down.
- **Accessibility checks are not a substitute for thinking.** An automated rule
  catches a missing name and a low contrast ratio; it does not catch a control
  that is reachable but meaningless.
- **Storybook is where the states are shown.** A component's loading, empty,
  error, and disabled states are cheap to render in a story and expensive to
  reproduce in an e2e run.

## Frontend behaviours that need coverage

These are the behaviours that a backend test suite has no equivalent of, and
they are where frontend bugs live.

### The data states

Every request has states, and each is a different render. Cover them
separately:

- **loading** — the in-flight render, and that no stale success content is
  shown as if it were fresh;
- **empty** — the request succeeded and there was nothing; the empty render
  differs from the loading render and from the error render;
- **success** — the data renders;
- **error** — the failed operation is named and the user has a way forward;
- **retry** — after the error, the retry goes back to loading and then to the
  new outcome;
- **cancellation** — the abandoned request's answer lands nowhere and does not
  enter the cache;
- **stale response** — the older of two answers does not overwrite the newer;
- **invalidation** — after a mutation, the named key is refetched and shows the
  new value.

### Keyboard and focus

- The control is reachable with `Tab` and operable with the keyboard alone.
- `focus-visible` produces a **visible** indicator — assert that the focusable
  element receives focus, and that the indicator is not removed.
- The focus order follows the reading order.
- A dialog or menu moves focus in, traps it while open, and **returns it** to
  the element that opened it.
- `Escape` closes what `Escape` should close.

### Accessible names, labels, roles, and announcements

- Every interactive element has an accessible name — an icon-only control has
  an `aria-label` or visually hidden text.
- Every field has a label, associated by `for`/`id` or by wrapping; a
  placeholder is not a label.
- The role is the right one: a `<div onClick>` is not a button.
- A dynamic update — a result count, an error that appears, a save confirmation
  — is announced through a live region.
- Text that is visible is also available to assistive technology, and text that
  is available to assistive technology that only matters to it is marked as
  such.

### Controlled and uncontrolled contracts

A component that takes a `value` and an `onChange` is controlled; one that owns
its own value is uncontrolled. Cover:

- the controlled path — the caller changes the value and the component shows the
  new one;
- the uncontrolled path — the component changes its own value and the caller
  hears about it;
- the transition — what happens when a controlled value becomes `undefined`, and
  when the component switches between the two modes.

A component that behaves differently depending on whether a prop was passed is
the bug factory; the test that would catch it is the one that exercises both
paths.

### The server/client and SSR boundary

- The server's data is reused by the first client render — **one** request, not
  two.
- The first client render equals the server render: no mismatch warning, no
  content that appears only after hydration.
- Only serialisable values cross the boundary — a payload that carries a
  function or a class instance is a defect, not a limitation of the framework.
- No request-specific data leaks into another user's render.

### Authenticated and unauthenticated paths

- The unauthenticated path: the redirect, the challenge, or the restricted
  render.
- The authenticated path: the session is used, the data is fetched, the UI
  reflects the signed-in state.
- The **server** refuses the mutation without a valid session. The refusal is
  the server's decision; a client-side test that hides a button does not prove
  it.

### Mutations

- **Success** — what changed, and what is now stale.
- **Failure** — the error is shown where the failure happened, and the input is
  not cleared.
- **Duplicate submission** — a second press while the first is in flight does
  not send a second request. Assert the *number of requests*, not the disabled
  attribute alone.
- **Rollback** — a refused optimistic update restores the previous value
  exactly.
- **Invalidation** — after the mutation, the named keys are refetched.

### Responsive behaviour, when it is contractual

A layout rule that is a documented contract — "the marketing footer stacks
vertically below 640px" — is testable: assert the layout at the width where the
rule applies and at the width where it does not. A layout that is not
contractual is not a test target; asserting on it produces a test that breaks
on every device change and proves nothing.

## Isolation rules

A test that passes alone and fails in a suite is worse than no test.

- **No shared mutable state between tests.** A module-level store, a singleton
  client, a shared mock, a cached server response: each test gets a fresh one.
  This is the rule that makes order-dependent failures disappear.
- **Reset the mocks and the stores between tests.** A mock that keeps its call
  history makes the next test's assertions wrong. Clear the history, the
  implementations, and the queued responses.
- **Clean up what the test mounted.** Unmount the component, cancel the
  request, unsubscribe, clear the timer, remove the listener. A test that
  leaves a subscription behind leaks into every test after it.
- **Do not rely on test order.** No test may depend on a previous test having
  run, or on a test that runs later.
- **Do not rely on the wall clock.** A test that waits 200ms and asserts is
  flaky on a loaded machine; use fake timers or an explicit await on the thing
  you are waiting for. `Date.now()` in a test is a timestamp nobody can predict.
- **Do not rely on random data.** A random fixture that occasionally breaks a
  boundary is a flake that will be blamed on something else. Use a fixed
  fixture; where randomness is the thing under test, seed it.
- **Do not rely on an external service.** The suite must not need the network,
  a third-party API, or a real clock. A test that fails when a vendor is slow
  is not a test of this code.
- **Make retries and races deterministic.** A race is proven by controlling the
  order in which the answers arrive — resolve the older request after the newer
  one, on purpose — not by hoping the timing is right. A retry is proven by
  rejecting the first attempt and asserting the second one happens.

## Framework guidance

Keep it short; each pack's addendum carries the stack's traps.

### React and Next.js

- Render with the testing library's `render`, query by role, label, or text —
  not by test id — so the assertion doubles as an accessibility check.
- Wrap a component in the providers it needs, and reset them between tests;
  a provider that holds state is shared state.
- A Server Component is not rendered in a component test: assert the rendered
  output of the client part, and cover the server boundary with an integration
  or browser test.
- A server action is called with the arguments the UI would pass, and the test
  asserts what it returns and what it invalidates — the action is a public
  endpoint, so it is tested as one.
- `useEffect` cleanup, the dependency array, and the abort of a request are
  part of the contract; a test that unmounts mid-flight and asserts nothing
  landed is worth writing.

### Vue and Nuxt

- Mount with the composables and plugins the component needs, and unmount
  between tests so watchers and subscriptions die with the component.
- Assert on the rendered output and on the emitted events; `wrapper.emitted()`
  is the contract.
- A Nuxt test uses the Nuxt environment (`@nuxt/test-utils`) so that
  `useAsyncData` and `useFetch` behave as they do in the app; a plain unit test
  of a component that calls them proves nothing about the data path.
- The SSR payload reuse is asserted by the number of requests, not by the
  rendered text alone.

### Angular

- Use the TestBed, configure it per test, and reset it afterwards — the
  TestBed is shared configuration, and a provider that holds state leaks.
- Assert on the component's public API and its rendered output; subscribe to
  the observable and assert the emitted values in order.
- `fakeAsync`/`tick` (or the equivalent) makes time deterministic; a test
  that waits on a real timer is a flake.
- `HttpTestingController` verifies the request that was made and controls the
  answer that comes back — including the order in which two answers arrive.
- Every subscription is torn down; `takeUntilDestroyed` and the `async` pipe
  are part of the contract being tested.

### Browser and e2e tests

- An e2e test drives the **user's path**, not the implementation: it finds the
  button by its role and name, the way a user does.
- It waits for a **user-visible condition**, never for a fixed delay.
- Each test owns its data and cleans up after itself, so the suite can run
  repeatedly and in parallel.
- Fixtures are created through the same path the user takes, or through a
  seeded endpoint — never by writing to the database directly.
- It is the right layer for routing, real authentication, redirects, and the
  server/client boundary. It is the wrong layer for "does this helper compute
  the right number".
- A failing e2e test is a signal, not a nuisance: read the trace and the
  screenshot before re-running it. Flaky e2e tests get ignored, and then they
  protect nothing.

## What is decided, and what is not

These decisions are settled for v1 and are not reopened by this skill:

- **Storybook's test-runner is v1's only visual and component-testing tool**
  (D3). No hosted visual-regression service, no vendor, no API token.
- **Q2 is not resolved here.** Storybook's Vitest addon
  (`@storybook/experimental-addon-test`) is still an open question — whether it
  is stable enough to be the default component-test path, or whether
  `test-runner` should be recommended explicitly. The `component-design` skill
  says the same. Do not choose it here, and do not cite it as decided.
- [`testing standards`](../../standards/testing_standards.ai.md) provides the
  plugin defaults for test layers, criterion traceability, and isolation.
- **The Phase 6 frontend hooks are implemented.** `component-gate` and
  `a11y-static` enforce new-component rules with whole-file, fail-open behavior.
  The tiered `frontend-craft check` command and `required_checks` /
  `deep_checks` configuration are implemented. Checks continue to use
  `frontend-craft check --label <name> -- <command>`; required, conditional, and
  deep evidence are recorded with expiry based on repository changes.

### Deep checks and Gate A

The plan's check tiers (§12) exist because a frontend fact the backend does not
have: **accessibility, e2e, performance and Storybook checks need a running
server or a running browser.**

| Tier | Checks | In Gate A? |
|---|---|---|
| `required` | tests, types, lint, format | yes |
| `conditional` | build | yes, only when the diff touches routes or server code (D2) |
| `deep` | e2e, a11y (axe), Lighthouse CI, bundle analysis, Storybook test-runner | no — recorded; required when the diff earns the lens |

So a deep check is **real evidence, recorded separately** from the required
Gate A set — recorded by the same command, expiring the same way when the code
changes — but it does not join Gate A unless the project's configuration
promotes it. A component change does not start a browser; a route or server
change does pay for the build (D2), and a change that earns the accessibility
lens owes an accessibility check as deep evidence.

## Implementation workflow

1. **Classify the route.** Load `craft`. On `task` the criteria are the
   contract; on `project` each session carries its own.
2. **List the behaviours the change introduces.** Not the lines — the
   behaviours: the states, the callbacks, the boundaries, the failures.
3. **Choose the layer per behaviour**, lowest first. A pure rule is a unit test;
   a component contract is a component test; a user path across a running app is
   a browser test.
4. **Name the criterion.** On `task`, one test per criterion, the ID first in
   the title. On `quick`, name the behaviour the test proves.
5. **Write the assertion on the observable outcome** — the rendered output, the
   accessible name, the callback payload, the request count, the state that is
   now visible.
6. **Make it deterministic.** Fake the clock, control the answer order, seed
   the fixture, stub the network. A test that depends on timing is a test that
   will be re-run.
7. **Make it isolated.** Fresh state, cleared mocks, cleanup of every mount,
   subscription, and timer.
8. **Cover the failure paths the change introduces** — the empty result, the
   error, the cancellation, the duplicate submission, the rollback — and not
   only the happy path.
9. **Run the pack's checks** through `frontend-craft check --label <name> --
   <command>`, and record the deep checks separately when the change earns
   them.
10. **Trace the spec**: `frontend-craft spec trace` must show exactly one test
    per criterion and no test without one.

## Review checklist

- Every test asserts observable behaviour or a public contract, not internals.
- The unit under test is a pure function; a component's internals are not
  asserted.
- Each criterion has exactly one test, and the ID is in the title.
- No test exists only to raise coverage.
- No whole-tree snapshots; any snapshot is narrow and stable.
- No snapshot of a date, a random id, a path, or a locale-dependent value.
- The loading, empty, success, error, retry, and cancellation renders are
  separate assertions, and empty differs from loading and from error.
- The stale-response edge is proven by controlling the answer order.
- Keyboard reachability, focus visibility, focus return, and `Escape` are
  covered where the component owns them.
- The accessible name, the label association, the role, and the live-region
  announcement are asserted.
- The controlled and the uncontrolled paths are both exercised, including the
  transition between them.
- The server/client boundary is proven by the number of requests and by the
  first render matching the server render.
- The unauthenticated and the authenticated paths are both covered, and the
  server's refusal is asserted on the server side.
- A mutation's success, failure, duplicate submission, rollback, and
  invalidation are covered.
- A viewport-dependent behaviour is tested only when it is contractual.
- No shared mutable state; mocks and stores are reset; mounts, subscriptions,
  and timers are cleaned up.
- No test depends on the order of the suite, the wall clock, random data, or
  an external service.
- Retries and races are deterministic.
- The pack's checks ran through `frontend-craft check`, and the deep checks are
  recorded separately unless the project's configuration promotes them.
- `frontend-craft spec trace` is green, on a `task` route.

## Related

- [`craft`](../craft/SKILL.md) — the route table, the scenarios approval, Gate A,
  and the D2 build rule.
- [`spec`](../spec/SKILL.md) — the criteria, the IDs, and the trace.
- [`component-design`](../component-design/SKILL.md) — the contract the
  component test proves.
- [`state-management`](../state-management/SKILL.md) — the states and
  transitions the test asserts.
- [`framework-data`](../framework-data/SKILL.md) — the request lifecycle the
  data tests cover.
- [`styling-discipline`](../styling-discipline/SKILL.md) — the visual states a
  story renders.
- [`spec` lens](../../lenses/spec.md) — criterion coverage and the one-test
  rule.
- [`component` lens](../../lenses/component.md) — the props contract and the
  controlled/uncontrolled rule.
- [`accessibility` lens](../../lenses/accessibility.md) — names, focus, contrast,
  labels, live regions.
- [`state` lens](../../lenses/state.md) — the server/client split and
  hydration.
- [`logic` lens](../../lenses/logic.md) — transitions, error and empty paths,
  races.
- The stack addenda — [`react`](../../stacks/react/lenses.md),
  [`next`](../../stacks/next/lenses.md), [`vue`](../../stacks/vue/lenses.md),
  [`nuxt`](../../stacks/nuxt/lenses.md), [`angular`](../../stacks/angular/lenses.md) —
  each states what the lenses above mean for that stack.
