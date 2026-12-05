# The `state` lens

**Severity ceiling:** High

**Covers:** Where state lives, derived vs. duplicated state, stale closures, server/client state split, hydration-safe initialisation.

The state lens asks where the truth lives, and whether the code has more than
one copy of it.

## What to check

- **Where state lives.** State lives as close to where it is used as
  possible, and as high as it has to be. A boolean in three components is
  three states that can disagree. A boolean in a store that only one
  component reads is a store with one reader.
- **Derived vs. duplicated state.** State that can be computed from other
  state must not be stored. Two copies of the truth drift: the filter says
  "3 items" and the list shows 2, and the bug is a week old by the time
  somebody looks at it.
- **Stale closures.** A callback that closes over a value it will not see
  again reads the old value. The dependency array that is missing an entry,
  the effect that reads a prop it did not list, the timeout that captured a
  value at the moment it was created.
- **The server/client split.** The server's data and the client's data are
  two things with two lifetimes. A component that fetches on mount while the
  server already has the data fetches twice, and the two copies can
  disagree.
- **Hydration-safe initialisation.** The first render on the client must
  produce the same output as the server. `Date.now()`, `Math.random()`, a
  `window` read, a locale-dependent format: each of them is a mismatch, and
  a mismatch is a broken page and a console full of warnings.

## What a finding looks like

A finding here is a second copy of a truth, a callback that reads a stale
value, a fetch that duplicates the server's, or a first render that differs
between the server and the client.

## How to record it

```
frontend-craft review record --lenses state \
  --finding '{"id":"F-5","lens":"state","severity":"high","status":"confirmed","title":"the filtered count is stored next to the list it is derived from","path":"stores/cart.ts"}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack: the React
effect dependencies, the Vue `computed` vs. `watch` choice, the Nuxt
`useAsyncData` keys and payload semantics, the Angular signal and `async`
pipe rules.
