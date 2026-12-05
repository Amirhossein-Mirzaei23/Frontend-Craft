# Component Design Standards

Plugin default for component implementers and reviewers. Apply the rules to the
changed component and its public consumers; use the route in `skills/craft` when
scope is unclear.

## Contract

- Components MUST define precise input, output, children/slot, and state
  contracts. Types MUST be narrow; defaults MUST be intentional and documented.
- A controlled component MUST have caller-owned value and change semantics. An
  uncontrolled component MUST own its initial and subsequent value. A component
  supporting both MUST define precedence and transition behaviour.
- Public identity MUST be stable. Callers MUST NOT depend on incidental DOM
  structure, private state, CSS class names, or selector shape.
- Components MUST expose composition points deliberately and SHOULD avoid bags of
  boolean modes. Layout primitives MUST stay separate from domain components.
- A component MUST own one clear responsibility and live in the repository's
  established component organization. It SHOULD not become a general framework
  for one consumer.

## Interaction and evidence

- Interactive components MUST use accessible primitives or provide equivalent
  semantics, names, keyboard operation, visible focus, focus movement, and focus
  return where applicable.
- Component changes MUST include focused behaviour tests for public contracts when
  the behaviour would otherwise be unproven.
- A presentational change with no rule MAY remain small and quick. A change that
  adds a contract, state, accessibility requirement, route/server integration, or
  shared visual contract MUST follow the task route; a rendering-model,
  state-management, cross-application design-system, or budgeted performance
  change MUST be considered a project route.

## Related guidance

- [`component-design`](../skills/component-design/SKILL.md) — contract, composition,
  accessibility, and focused workflow.
- [`state-management`](../skills/state-management/SKILL.md) — ownership and
  controlled/uncontrolled state transitions.
- [`component` lens](../lenses/component.md) and
  [`accessibility` lens](../lenses/accessibility.md) — review questions.
