# Accessibility Standards

Plugin default oriented to WCAG 2.2 AA practice. Apply the rules to the changed
surface and its states; accessibility-critical work follows the higher-risk route.

## Semantics and operation

- The implementation MUST use semantic HTML and the correct native control before
  reaching for ARIA. Every interactive element MUST have an accessible name.
- Every field MUST have an associated label. Placeholder text MUST NOT be the only
  label. Errors, validation messages, and status changes MUST be associated with
  the relevant control or announced through an appropriate live region.
- All operations MUST work with the keyboard in logical reading order. Focus MUST
  remain visible; dialogs and menus MUST define focus entry, focus containment or
  escape behaviour, and focus return.
- Colour MUST NOT be the only signal. Text, controls, focus indicators, and UI
  boundaries SHOULD meet the applicable contrast requirements in every theme and
  state.

## Layout and user settings

- Content MUST remain usable when zoomed or text-resized and at supported narrow
  widths. Responsive layouts MUST not hide required content or create accidental
  horizontal scrolling.
- Forced-colour/high-contrast modes MUST retain meaningful boundaries and focus
  indicators. Motion MUST have a reduced-motion alternative.
- Loading, empty, success, and error states MUST be understandable without relying
  on visual styling alone and MUST expose their status to assistive technology when
  the update is dynamic.
- Applicable changes SHOULD use automated accessibility checks and MUST also use
  manual keyboard checks; screen-reader checks SHOULD be used for complex widgets,
  dialogs, menus, live regions, and critical flows.

The planned Phase 6 `a11y-static` hook does not exist yet. Do not claim that a hook
checked a file; use the applicable checks and review evidence instead.

## Related guidance

- [`component-design`](../skills/component-design/SKILL.md) — accessible component
  contracts and primitives.
- [`styling-discipline`](../skills/styling-discipline/SKILL.md) — focus, contrast,
  modes, responsive layout, and reduced motion.
- [`frontend-testing`](../skills/frontend-testing/SKILL.md) — observable keyboard,
  focus, names, and state coverage.
- [`accessibility` lens](../lenses/accessibility.md) and
  [`component` lens](../lenses/component.md) — review questions.
