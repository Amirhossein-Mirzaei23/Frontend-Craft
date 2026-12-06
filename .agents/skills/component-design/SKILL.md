---
name: component-design
description: "Loads when creating or changing a frontend component."
---

# component-design — the component contract

Use this skill for a component change after loading `craft`. It keeps the component's
public contract, state ownership, composition, accessibility, and rendering cost
explicit without turning every component into a large abstraction.

## Load and route boundary

Load [`craft`](../craft/SKILL.md) first so the request is classified before choosing a
workflow. A component is not automatically a `task`:

- A purely presentational component may remain `quick`.
- A component carrying a props contract, own state, an accessibility requirement, a
  route/server integration, or a shared visual contract is `task`.

Use the route table in `craft`; do not copy it here. If the component change grows a
new rule, stop and promote the route rather than continuing as `quick`.

## Component contract

Name the public contract callers can rely on before implementation. Define the public
props or input types precisely; prefer a discriminated union or a narrow callback type
to `any`. Keep optional props intentional and document their defaults.

The contract should state, where applicable:

- emitted events or callbacks, including payloads and when they fire;
- slots, children, or render-prop shapes;
- loading, error, disabled, and empty states;
- validation and cancellation behaviour;
- the stable identity and semantics of the component.

Avoid a large bag of optional props. Boolean mode flags that describe several different
components are a signal to split the component or compose smaller parts. Do not make
callers depend on internal DOM structure, private state, or incidental class names.

## State ownership

Choose controlled or uncontrolled ownership deliberately. A controlled component gets
its value and change callback from its caller; an uncontrolled component owns its
initial value and subsequent state. Do not silently switch between the two.

If both modes are genuinely required, define the transition, precedence, default-value,
and callback rules explicitly, including what happens when a controlled value becomes
`undefined`. Keep derived state derived instead of duplicating it. Put state at the
lowest owner that needs it, and promote it when multiple routes depend on it or when it
becomes a shared contract.

Load the [`state-management` skill](../state-management/SKILL.md) when the change adds
state, a store, a cache, or a form. It decides who owns each value, what a transition
looks like, and how the async, persistence and hydration paths behave. Record the
ownership decision here as well, and apply the relevant stack lens.

## Composition

Prefer children, slots, or render props when the framework supports them and that is
what the extension needs. Avoid accumulating unrelated modes in one component. Keep
layout primitives separate from domain components: a stack, panel, or grid should not
know order or payment semantics, and a domain component should not become a general
layout system.

Define extension points in terms of public content and behaviour, not leaked internal
nodes. Preserve the component's accessibility and state invariants when callers
compose it.

## Accessibility

Read the [`accessibility` lens](../../lenses/accessibility.md) and the
[`accessibility standards`](../../standards/accessibility_standards.ai.md) alongside
this skill.

Make these behaviours explicit in the component contract and implementation:

- Every interactive element has an appropriate role and accessible name.
- Keyboard operation, tab order, focus movement, focus return, and Escape behaviour are
  defined for the interaction.
- Labels are associated with fields; a placeholder is not a label.
- Dynamic errors, result counts, and confirmations use an appropriate live region or
  announcement mechanism.
- An icon-only control has an accessible name.
- Do not use a raw clickable `div`, `span`, or other non-interactive element where a
  native control or an equivalent keyboard-accessible pattern is available.

Add accessibility behaviour as part of the component, not as a later patch.

## Rendering and performance

Use stable keys based on item identity, never list position when order can change.
Avoid unnecessary work in render or computed paths, but do not add memoization or
caching without evidence. Consider render cost, list size, image and font loading,
layout shift, bundle boundaries, and server/client boundaries when choosing the
composition.

A component-only change does not automatically require a production build. Follow the
pack checks through `frontend-craft check` and the D2 rule in [`craft`](../craft/SKILL.md):
production build is required when the diff touches a route or server path, not for a
change confined to components, styles, hooks, or stores.

## Framework notes

Resolve the detected stack and read its addendum before implementation. Keep the
framework guidance concise; the full stack notes live in the linked pack files.

- **React/Next.js:** define typed props and callback contracts; choose controlled input
  ownership; keep `use client` boundaries narrow; pass only serializable values across
  server/client boundaries; use stable identity keys. Read the [React addendum](../../stacks/react/lenses.md)
  and, for Next.js, the [Next.js addendum](../../stacks/next/lenses.md).
- **Vue/Nuxt:** use `defineProps` and `defineEmits` with intentional defaults; make
  controlled `v-model` semantics explicit; account for reactivity unwrapping at
  boundaries; render hydration-safe values. Read the [Vue addendum](../../stacks/vue/lenses.md)
  and, for Nuxt, the [Nuxt addendum](../../stacks/nuxt/lenses.md).
- **Angular:** use typed inputs and outputs, or signal inputs where the pack supports
  them; preserve the intended change-detection strategy; use track-by identity for
  lists; make templates keyboard and label accessible. Read the [Angular addendum](../../stacks/angular/lenses.md).

## Implementation workflow

1. Resolve the detected stack and load its skills and lens notes.
2. Write the component contract, including types, defaults, outputs, states, and
   composition points.
3. Decide route and state ownership; promote to `task` if the component carries a
   rule.
4. Implement the smallest composition that satisfies the contract.
5. Add roles, names, keyboard, focus, labels, and announcements as part of the
   component.
6. Add focused tests for observable behaviour when the route or spec requires them.
7. Run the pack's checks through `frontend-craft check`.
8. When the work earns review, read the component and accessibility lenses and review
   the diff against both.

Do not claim a component rule is satisfied without checking the applicable empty,
loading, error, keyboard, and controlled/uncontrolled paths.

## Testing guidance

Prefer behaviour assertions over snapshots. Test public inputs and outputs, accessible
names, keyboard behaviour, state transitions, and composition boundaries. Keep tests
isolated and deterministic, and test observable behaviour rather than private
implementation details.

Do not choose Storybook's Vitest addon by default: Q2 in `TASKS.md` remains open. Use
the repository's established component-testing path and the pack checks; Storybook's
current testing decision is not resolved by this skill. Do not implement the Phase 6
`component-gate` or `a11y-static` hooks here.

## Review checklist

- Contract, precise types, intentional defaults, and public outputs.
- Controlled/uncontrolled behaviour and explicit transitions.
- State ownership and derived-state discipline.
- Composition boundaries and separation of layout from domain concerns.
- Stable keys based on item identity.
- Accessible names, roles, labels, and keyboard reachability.
- Focus order, focus return, live-region, and error behaviour.
- Render cost, loading boundaries, and evidence for optimization.
- Framework server/client, hydration, reactivity, or change-detection boundary.
- Focused test coverage for observable behaviour.
- Route and spec correctness, including required checks and applicable states.

## Related

- [`craft`](../craft/SKILL.md) — route classification and the D2 build rule.
- [`component` lens](../../lenses/component.md) — contract, state mode, keys, composition, and render cost.
- [`accessibility` lens](../../lenses/accessibility.md) — names, focus, keyboard, labels, and live regions.
- [`state-management` skill](../state-management/SKILL.md) — state ownership, transitions, persistence and hydration.
- [`PLAN.md` §10](../../PLAN.md#10-skills) — the skill inventory.
- [`component design standards`](../../standards/component_design_standards.ai.md)
  and [`accessibility standards`](../../standards/accessibility_standards.ai.md) —
  plugin defaults for contracts and accessible components.
