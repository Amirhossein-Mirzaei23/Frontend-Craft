# The `component` lens

**Severity ceiling:** Critical

**Covers:** Props contract, controlled vs. uncontrolled, key stability, composition, render cost.

The component lens looks at the reusable unit: what it promises, what it
makes the caller promise, and what it costs to render.

## What to check

- **The props contract.** Every prop is documented by its type. A prop whose
  type is `any`, or a props type with twenty optional fields, is a contract
  nobody can hold. A boolean prop that flips behaviour (`isOpen`,
  `disabled`, `loading`) is usually two components.
- **Controlled vs. uncontrolled.** A component that takes a `value` and an
  `onChange` is controlled, and the caller owns the state. A component that
  owns its own state is uncontrolled. A component that does both — an
  optional `value` that falls back to internal state — is a component whose
  behaviour depends on whether the caller passed a prop. That is the bug
  factory: the component works in the storybook and not in the app.
- **Key stability.** A list renders with a key that identifies the item, not
  its position. The index as a key means a reordered list reuses the wrong
  state: the input keeps the wrong value, the checkbox stays checked.
- **Composition.** A component that renders its children through a `children`
  prop, a slot or a render prop composes. A component that takes a `renderX`
  boolean prop does not — it is two components wearing one name.
- **Render cost.** A component that renders on every parent render, without
  a reason, is a cost the whole tree pays. A heavy computation in the render
  body is a cost every render pays. `performance` says more about this; the
  component lens catches the design that makes it unavoidable.

## What a finding looks like

A finding here is a contract that can be broken (a required prop that is
sometimes missing, a value that is sometimes controlled and sometimes not), a
key that identifies a position instead of an item, or a component that has
grown a mode it should have been split into.

## How to record it

```
frontend-craft review record --lenses component \
  --finding '{"id":"F-3","lens":"component","severity":"critical","status":"confirmed","title":"the input is controlled when a value is passed and uncontrolled otherwise","path":"components/ui/Input.tsx"}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack: the React
state colocation rules, the Vue `defineProps` defaults, the Angular signal
inputs, the Next.js server/client boundary.
