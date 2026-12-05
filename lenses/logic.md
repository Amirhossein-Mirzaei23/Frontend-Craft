# The `logic` lens

**Severity ceiling:** Critical

**Covers:** State transitions, form validation, money maths, error and empty paths, race conditions in async UI.

The logic lens is the one that finds the bug that costs money. It reads the
code as a machine: what happens, in what order, on which inputs.

## What to check

- **State transitions.** Every state change is legal and reachable. A state
  that can be entered but never left, a transition that is missing, a
  transition that happens twice: the state machine has a hole. A button
  that can be pressed in a state where the action is invalid is a hole
  too.
- **Form validation.** The validation runs on the client and on the server,
  because the client is a convenience and the server is the rule. The two
  rules have to be the same rule; a client-only validation is a suggestion.
- **Money maths.** No float. Amounts are integers of the smallest unit, or
  a decimal type with a fixed scale. Rounding happens once, at the end, in
  one place — and in the same place on the client and the server. A total
  that the client and the server compute differently is a refund.
- **Error and empty paths.** Every call that can fail has a path for the
  failure: the error is shown, the state is restored, the retry is
  possible. Every list has an empty state, and it is not a blank page.
- **Race conditions in async UI.** Two requests in flight, the second one
  answering first: the answer that lands last is not the answer that is
  shown. A request whose answer arrives after the user navigated away does
  not write into a component that is gone. A submit button that can be
  pressed twice sends the payment twice.

## What a finding looks like

A finding here is an illegal state transition, a validation the server does
not repeat, a float in a money calculation, a failure with no path, an empty
state that renders nothing, or an async answer that can overwrite a newer
one.

## How to record it

```
frontend-craft review record --lenses logic \
  --finding '{"id":"F-8","lens":"logic","severity":"critical","status":"confirmed","title":"the total is computed in float and rounded twice","path":"app/checkout/total.ts"}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack: the Nuxt
`useAsyncData` key and error handling, the Next.js server action's own
validation, the Angular `effect()` cleanup, the React effect cleanup.
