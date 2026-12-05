# The `spec` lens

**Severity ceiling:** High

**Covers:** Every criterion implemented and tested; nothing extra; non-goals held.

The spec lens asks one question: does the diff do exactly what the spec says,
and no more?

## What to check

- Every criterion the session covers is implemented, and the implementation is
  where the criterion says it is.
- Every criterion has exactly one test, and the test names the criterion ID.
  `frontend-craft spec trace` is the mechanical check.
- Nothing was implemented that the spec does not ask for. A helper nobody
  asked for, a prop nobody uses, an abstraction with one caller: that is
  scope the diff invented.
- The non-goals still hold. A spec that says "no server state" and a diff
  that adds a store is a broken invariant, whatever the code does.
- The invariants still hold. An invariant is a statement that must stay true
  for every future change, so a diff that makes one false is wrong even when
  the criteria pass.
- The open questions were answered, not assumed. A question the developer did
  not answer is a decision the agent made on the developer's behalf.

## What a finding looks like

A finding here is a gap between the spec and the diff: a criterion with no
implementation, an implementation with no criterion, or a non-goal that the
diff breaks. It is never a style opinion — that is the `style` lens.

## How to record it

```
frontend-craft review record --lenses spec \
  --finding '{"id":"F-1","lens":"spec","severity":"high","status":"confirmed","title":"CUI-3 has no implementation","path":"app/checkout/page.tsx"}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack: the Nuxt
hydration traps, the Next.js server/client boundary, the Angular change
detection rules. Read it on top of this file.
