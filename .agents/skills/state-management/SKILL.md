---
name: state-management
description: "Adding state, a store, a cache, or a form. Load it when the work introduces or changes where state lives: component state, a shared or client store, server and query cache state, URL state, form state, or persisted state — including optimistic updates, rollback, invalidation, and hydration-safe initialisation."
---

# state-management — where the truth lives

Use this skill when the work **adds state or moves state**. It decides who owns each
piece of state, what a transition looks like, and what happens when the request
fails, is cancelled, or arrives late.

This skill is about **ownership and transitions**. It is not about styling, component
structure, or how a framework fetches data — those live in
[`component-design`](../component-design/SKILL.md) and
[`framework-data`](../framework-data/SKILL.md).

## Load and route boundary

Load [`craft`](../craft/SKILL.md) first so the request is classified before this
guidance is applied. Use the route table in `craft`; do not copy it here.

Own state is one of the rules that promotes a component from `quick` to `task`, and a
state-management **migration** — moving where the app's state lives — is a `project`
trigger. The route decides whether a spec is required, and this skill decides what the
spec's state criteria have to name.

## The ownership question, answered first

Before writing state, answer one question for every value the UI holds: **who owns
it?** A value with no owner is a value with two owners by the second commit.

There are six kinds. Name the kind before naming the mechanism.

| Kind | What it is | Where it usually lives | The rule that decides it |
|---|---|---|---|
| **Local component state** | The state of one component instance: the open menu, the typed text, the selected tab | The component | If only this component reads it, it stays here. |
| **Shared / client state** | State more than one component reads, or state that must survive navigation | A store, a context, a provider | Promote when a second reader appears **and** the value has one meaning across readers. |
| **Server / cache state** | What the server said: a list, a record, a session | A query cache, a resource, a server-owned store | The server owns the truth. The client holds a **cache of it**, with a lifetime. |
| **URL state** | The part of the state the user should be able to link to, bookmark, reload, or share: the tab, the filter, the page, the query | The URL | If losing it on reload would surprise the user, it belongs in the URL. |
| **Form state** | The values of a form, its validation, and its submission state | The form, or a form library | The form owns its fields until submission; the server owns them after. |
| **Persistence state** | State that survives the session: preferences, drafts, an onboarding step | `localStorage`, `sessionStorage`, IndexedDB, a cookie, or the server | Persist only what the user would miss, and only after a version and a fallback exist. |

Two decisions follow from the table, and they are the ones reviewers check first:

- **Local state stays local until a second reader appears.** Two components that both
  need a value is not automatically a store; it is often a lifted owner — a parent, a
  provider, a shared composable — with one copy of the value.
- **Server state is not client state.** A cached list is not "the truth" the client
  owns; it is the last answer the server gave, with a timestamp and an invalidation
  rule.

## One source of truth

**Every value has exactly one owner.** The other places that show it are readers of
that owner, or a derived value computed from it.

Write the ownership down before implementing it — one row per value:

| Value | Kind | Owner (the single writer) | Readers | Persistence | Restored from |
|---|---|---|---|---|---|
| `selectedTab` | URL state | the route | `Tabs` | none | — |
| `cartItems` | server/cache state | the cart cache | `CartBadge`, `CartPage` | none | server |
| `email` | form state | `SignupForm` | `SignupForm` | none | — |

Rules that follow from the table:

- A value with two writers is a defect, even when the two writers agree today.
- A value that is **derived** from other state is not a column in that table. It is
  computed at read time.
- A value copied into a second store to "keep it in sync" is two sources of truth. Fix
  the copy by reading the owner, or by making the copy the owner and the original a
  projection.

## Derived state versus stored state

**If a value can be computed from state that already exists, it is derived. Do not
store it.**

- Store: `items`, `filter`, `user`, `isSubmitting`.
- Derive: `visibleItems = items.filter(matches(filter))`, `itemCount`,
  `isEmpty = visibleItems.length === 0`, `canSubmit = isValid && !isSubmitting`.

Two copies of a truth drift, and the drift is invisible until somebody compares them.

- **Derive during render** where the framework makes that cheap and obvious — a
  computed value, a selector, an inline expression.
- **Store it** only when the derivation is genuinely expensive **and** you have
  measured that it is on a hot path, or when the derivation has side effects (it does
  not — a derivation with side effects is a bug).
- **Watch for the inverse**: a value that is stored and *also* written by an effect
  from another value is derived state wearing a disguise. Delete the effect.

## State transitions

A piece of async state is not a boolean and an error message. It is a **state machine**,
and the spec has to name the states and the edges between them.

The states that must be named when the work is async:

| State | What it means | What the UI does |
|---|---|---|
| **idle** | nothing requested yet | renders the resting UI |
| **loading** | a request is in flight | renders a loading state; no stale success UI |
| **success** | the request returned usable data | renders the data |
| **empty** | the request succeeded and there is nothing to show | renders the empty state — **not** the loading state, and **not** an error |
| **error** | the request failed or returned an unusable answer | renders the error, with the failed operation named |
| **retry** | the user asked for the same request again | returns to `loading`; the previous error is cleared |
| **cancelled** | the request was abandoned before it returned | renders nothing that implies a failure; the result is discarded |
| **reset** | the owner decided the value returns to its initial state | the initial state is restored and any in-flight request is abandoned |

Rules:

- **Loading, empty, success and error are four different renders.** An empty list
  that renders the loading spinner forever is the most common state bug.
- **`empty` is a success.** The request worked. Treating it as an error produces a
  red banner over a normal situation.
- **`error` names the operation that failed** and what the user can do — retry,
  go back, sign in. "Something went wrong" is not a state description.
- **Reset is explicit.** A reset restores the initial value *and* abandons any
  in-flight request. Resetting the value while the old request is still running lets
  the old response land afterwards and overwrite the reset.
- **Cancellation is not an error.** A cancelled request must not set an error state,
  and must not write its result into the store.

## Async mutations

A read and a mutation are not the same thing, and the mutation is where the damage
happens.

- **A mutation has one in-flight guard.** While it is running, the UI says so, and a
  second submission is refused (or the button is disabled). Two submissions are two
  orders.
- **Server errors from a mutation are shown on the thing that failed.** The form
  that was submitted shows the error, not a global toast that disappears.
- **Optimistic updates** — write the new value before the server answers — are allowed
  when the change is cheap to undo and unlikely to be a financial or permission
  decision. They carry three obligations:
  1. **Rollback.** If the server refuses, the previous value is restored exactly.
  2. **A recorded pending state**, so the UI can show that the change is not settled.
  3. **No optimistic update for money, permissions, or deletions** — those wait for
     the server.
- **Invalidation** is a rule, not a habit: after this mutation succeeds, the caches
  named in the rule are invalidated, and the invalidation is written down. "Refresh
  everything" is not a rule; it is a performance bug with extra steps.
- **Stale responses must not win.** Two requests for the same resource can return in
  the wrong order; the older response must not overwrite the newer one. Handle it with
  an abort signal, a request id, or a generation counter — pick one and apply it
  consistently. Also handle the **mutation-then-refetch** race: a refetch started
  before the mutation landed can carry the old value back over the new one.

## Persistence, SSR, and hydration

Persistence is where the two environments meet, and it is where the bugs live.

- **Browser-only storage is not available during SSR.** `localStorage`,
  `sessionStorage`, `IndexedDB` and `document` do not exist on the server. Reading
  them in shared code that runs on the server throws or returns `undefined` depending
  on the runtime — so guard them, and never assume the guard ran.
- **The first client render must match the server render.** A value read from
  `localStorage`, from `Date.now()`, from `Math.random()`, from `window.matchMedia`,
  or from a locale-dependent formatter is a **hydration mismatch** unless the first
  render uses the same value the server used. The safe pattern is: render the
  server-safe value first, then apply the persisted value after mount — and say in the
  spec that the first render is the server value.
- **Persisted state crosses a version boundary.** Persisted state outlives the code
  that wrote it. Store a **version** with it, validate it on read, and when the
  version does not match, discard it or migrate it — do not hand a half-understood
  object to the application.
- **Restore safely.** A restore must have: a validation step (does this still have the
  shape the code expects?), a fallback (what happens when it is missing or invalid),
  and a rule about **not overwriting fresher server data with older persisted data**.
  A persisted draft does not get to overwrite what the server just said.
- **Only serialisable values cross a server/client boundary.** A store holding a
  function, a class instance, a `Map`, a `Date` object that is not serialised
  explicitly, or a subscription cannot be serialised into an SSR payload. Values that
  cross the boundary are plain data: primitives, arrays, plain objects, and dates
  carried as strings or timestamps.
- **Shared state on the server is shared across requests.** A module-level store
  holding one request's data leaks it into the next request. Request-scoped state
  stays request-scoped.

## When a store is the right answer — and when it is not

**Do not add a store when:**

- one component owns the value and reads it;
- the value is derivable from props or from other state;
- the value is the server's, and the framework already has a cache for it;
- the "shared" value has two readers that want **different** values — that is two
  values, not one shared one;
- the only reason is that the file is getting long. Length is not ownership.

**Add a store when:**

- two or more distant components read and write **the same** value;
- the value must survive a route change or a component unmount;
- the value has a lifecycle — it is loaded, invalidated, refreshed, and cleared;
- the value is written in one place and read in many, and the write is a contract
  other code depends on.

A store is a contract with an API. Give it: a typed shape, a name for each action,
a rule for who may write, and a rule for what invalidates it.

**A migration is a `project`.** Moving where the app's state lives — Redux to Zustand,
Pinia to something else, adding a query cache as the application's server-state layer
— is one of the `project` triggers in `craft`'s route table. A cache scoped to one
feature is not that migration; adopting a cache as the application's server-state layer
is. When the reading is not obvious, say which one you took and let the developer
rule; `craft` promotes, it never demotes.

## Forms

A form is a state machine with a field owner, a validator, and a submission.

- **Field ownership is explicit.** Either the form owns every field and the caller
  passes the values on submit, or the caller owns the fields and the form owns only
  the submission state. Do not mix the two in one form: a field that sometimes writes
  up and sometimes writes down is a field whose value depends on timing.
- **Validation has a moment.** State which of the three applies: on blur, on change,
  or on submit. Say whether validation is client-side only, or whether the server
  validates too (it does — client validation is a courtesy, not a control).
- **Submission state is separate from field state.** The fields keep their values
  while the request runs; the submit control reflects `isSubmitting`; a second submit
  is refused.
- **Server errors are field errors when they are field errors.** A validation error
  from the server is attached to the field it belongs to and is announced; a failure
  of the request as a whole is shown at the form. Neither is swallowed, and neither
  clears the user's input.
- **Reset is explicit** and it restores the initial values, clears the errors, and
  abandons an in-flight submission. A reset that leaves a request running lets the
  response land on the reset form.
- **Cancellation** is a user-visible affordance on a long submission, and it aborts
  the request rather than merely hiding the spinner.

## Framework guidance

Keep it short; the pack's own addendum has the detail. Read the addendum for the
detected stack before implementing.

- **React / Next.js.** `useState` for one value, `useReducer` when the state has
  several interdependent fields or named transitions. Derived values are computed in
  the render body, not in an effect and not in a second `useState`. Context is a
  store with a narrower scope — give the provider a value that changes only when the
  shared part changes, or every consumer re-renders. External stores read through
  `useSyncExternalStore`. Keep `use client` as narrow as the boundary allows: a store
  imported into a server component must hold only serialisable data. Read the
  [React addendum](../../stacks/react/lenses.md) and the
  [Next.js addendum](../../stacks/next/lenses.md).
- **Vue / Nuxt / Pinia.** `ref` for primitives and for values that must be
  replaceable wholesale; `reactive` for a group of fields. `computed` for derived
  state, always — a `watch` that writes back into state is derived state with extra
  steps. A Pinia store is a module-level object, so on the server it must be
  request-scoped or hold nothing request-specific. `useState` values must be
  serialisable. Read the [Vue addendum](../../stacks/vue/lenses.md) and the
  [Nuxt addendum](../../stacks/nuxt/lenses.md).
- **Angular.** Signals for state (`signal`, `computed`, `effect`); `computed` for
  derived values; `effect` for effects, with cleanup, and never for a value that
  writes back into its own source signal. RxJS for streams: `switchMap` when only the
  latest request matters, and it cancels the previous one. Use `takeUntilDestroyed`
  and verify teardown for every subscription. Read the
  [Angular addendum](../../stacks/angular/lenses.md).
- **Generic Vue composables.** A composable that owns state returns it as refs and
  exposes actions; it does not leak its internals. It returns `readonly` views for
  state it does not want mutated from outside. It cleans up on scope disposal, and it
  says whether it is safe to call more than once.

## Reference material

- [`state` lens](../../lenses/state.md) — where state lives, derived vs. duplicated
  state, stale closures, the server/client split, hydration-safe initialisation.
- [`component` lens](../../lenses/component.md) — controlled vs. uncontrolled
  ownership, key stability, render cost.
- [`logic` lens](../../lenses/logic.md) — transitions, validation, error and empty
  paths, race conditions.
- [`security` lens](../../lenses/security.md) — client-exposed secrets, unsafe URL
  construction, SSR data leakage.
- The stack addenda — [`react`](../../stacks/react/lenses.md),
  [`next`](../../stacks/next/lenses.md), [`vue`](../../stacks/vue/lenses.md),
  [`nuxt`](../../stacks/nuxt/lenses.md), [`angular`](../../stacks/angular/lenses.md) —
  each states what the lenses above mean for that stack.
- [`state management standards`](../../standards/state_management_standards.ai.md)
  — the plugin defaults for ownership, transitions, mutations, persistence, and
  hydration.

## Implementation workflow

1. Load `craft`; classify the route. Own state promotes to `task`; a state
   migration is `project`.
2. List every value the change introduces or moves, and give each one its kind
   (local, shared, server/cache, URL, form, persistence).
3. Name the **single owner** of each value, and write the ownership table. If a value
   has two owners, fix that before writing code.
4. Mark every value as stored or derived. Delete the derivation from stored state.
5. For async state, name the states (`idle`, `loading`, `success`, `empty`, `error`,
   `retry`, `cancelled`, `reset`) and the edges between them. Put them in the spec's
   criteria — they are observable behaviour.
6. For mutations, decide: in-flight guard, optimistic or not, rollback, what
   invalidates, and how a stale response is prevented from winning.
7. For persistence, decide: where it is stored, how it is versioned, how it is
   validated, what the fallback is, and which side wins when persisted and server
   data disagree.
8. For SSR: decide what the server renders, what the first client render uses, and
   what crosses the boundary — and keep the boundary values serialisable.
9. Implement the smallest mechanism that satisfies the ownership table. A store is
   the last choice, not the first.
10. Write the tests for the observable transitions, and run the pack's checks through
    `frontend-craft check`.
11. Review the diff against the `state` lens, and against `logic` when the change has
    transitions or races.

## Testing guidance

Test **observable transitions**, not internal state:

- one test per state in the machine — `loading`, `empty`, `error` and `success` are
  four different assertions, and `empty` is asserted separately from `error`;
- the retry edge: after an error, the retry goes back to `loading` and then to the
  new outcome;
- the reset edge: reset restores the initial value, clears the error, and the late
  response of an abandoned request does not land;
- the rollback edge: a refused optimistic update restores the previous value;
- the stale-response edge: the older of two responses does not overwrite the newer;
- the ownership edge: a derived value is not independently writable, and a second
  writer of a stored value does not exist;
- the hydration edge: the first render equals the server render, and the persisted
  value is applied afterwards.

Name the criterion ID first in the test title, so `frontend-craft spec trace` can
prove the mapping. Assert on what a user can observe — rendered output, callbacks,
network calls — not on the internals of the store.

The [`frontend-testing`](../frontend-testing/SKILL.md) skill now covers which
layer proves a state transition and what its assertion looks like. This section
does not duplicate it: it covers the state transitions to assert, not the
choice of unit versus e2e, the assertion library, or the runner. Those follow
the pack's checks and the repository's established test path.

## Review checklist

- Every value has one kind and one owner; the ownership table has no row with two
  writers.
- Derived values are computed, not stored; no effect writes back into its own source.
- The async states are named, and `empty` is distinct from `loading` and from
  `error`.
- `error` names the failed operation and what the user can do; cancellation is not
  reported as an error.
- Reset restores the initial value and abandons the in-flight request.
- A mutation has one in-flight guard; optimistic updates have a rollback, and money,
  permissions and deletions are not optimistic.
- Invalidation is written as a rule naming the caches it touches.
- A late response cannot overwrite a newer one.
- Browser-only storage is guarded and never read during SSR.
- The first client render matches the server render; persisted state is applied after
  mount.
- Persisted state carries a version, is validated on read, and has a fallback.
- Persisted state does not overwrite fresher server data.
- Values crossing the server/client boundary are serialisable; no request-scoped
  state leaks between requests on the server.
- Form field ownership, validation moment, submission state, server-error placement,
  reset and cancellation are all explicit.
- A store exists only because a rule above requires one, not for convenience.
- Tests assert the observable transitions and name their criterion IDs.

## Related

- [`craft`](../craft/SKILL.md) — the route table, the worked examples, and the
  `project` trigger for a state-management migration.
- [`component-design`](../component-design/SKILL.md) — controlled vs. uncontrolled
  ownership, the component contract, composition.
- [`spec`](../spec/SKILL.md) — writing the criteria that name the transitions.
- [`state` lens](../../lenses/state.md) — the review lens this skill answers.
- [`logic` lens](../../lenses/logic.md) — transitions, races, and the error paths.
