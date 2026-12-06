---
name: styling-discipline
description: "Loads when the work touches CSS, Tailwind, or a design-system primitive — a stylesheet, a utility class, a token, a theme, a layout, or a component's visual states. Use it when adding or changing colours, spacing, typography, radii, shadows, motion, breakpoints, dark mode, RTL, focus and hover states, or when a raw value or an inline style would otherwise be written."
---

# styling-discipline — one source for every value

Use this skill when the work changes **how something looks**. It decides where a
value comes from, who owns it, and what happens to it when the theme, the language,
the viewport, or the user's settings change.

This skill is about **values, layers, and states**. It is not about the component
contract, about where state lives, about how the framework fetches data, or about the
choice between a unit test and an e2e test — those live in
[`component-design`](../component-design/SKILL.md),
[`state-management`](../state-management/SKILL.md),
[`framework-data`](../framework-data/SKILL.md), and the
[`frontend-testing`](../frontend-testing/SKILL.md) skill.

## Load and route boundary

Load [`craft`](../craft/SKILL.md) first so the request is classified before this
guidance is applied. Use the route table in `craft`; do not copy it here.

Two styling changes are already promoted by that table and are worth restating,
because styling work is where they hide:

- A **visual contract that other components match** — a shared primitive, a token
  set, a type scale other components sit on — makes the component a `task`, not a
  `quick` one-off.
- A **design-system change that touches more than one application** is a `project`
  trigger.

A local style that only this page shows is `quick` work. The boundary is whether
another component is expected to match what you are writing.

## The styling contract

Six rules. Everything else in this skill is an application of them.

### 1. Semantic tokens, not scattered raw values

A value that is written literally is a value nobody can change. Write the
**role**, not the raw value: `color-text-muted`, not `#6b7280`; `space-section`,
not `32px`; `radius-card`, not `8px`.

The rule is not "never write a number". It is: **a value that appears more than
once, or that a theme, a brand, or a dark mode has to change, comes from the token
layer.** A one-off value that is genuinely one-off — a 1px hairline inside one
component, a decorative offset — may stay literal, and then it is deliberate.

### 2. One source per kind of value

There is exactly one source for each kind of value in the product:

| Kind | The single source | Notes |
|---|---|---|
| **Colour** | the token file — `tokens.css`, the Tailwind `theme` block, the theme provider | semantic roles, not palettes, are the exported names |
| **Spacing** | the spacing scale | one scale, named by step; a component does not invent a new step |
| **Typography** | the type scale — size, line height, weight, letter spacing, family | size and line height travel together |
| **Radii** | the radius scale | including `0` and `full` as real steps |
| **Shadows** | the elevation scale | a shadow carries the elevation it represents, not a blur radius |
| **Motion** | the duration and easing tokens | duration and easing are one decision, not two |

A second source is a defect even when the two agree today: they drift, and the
drift shows up as "why is this card's padding different in this page".

### 3. Intentional naming

A token name says **what the value is for**, so a reader can use it without
knowing the design system.

- `color-text-muted` — good: role and contrast level.
- `color-gray-500` — a raw palette value with no role; it forces every consumer
  to decide the meaning again.
- `blue` — a name that means nothing outside the file it lives in.

The same rule applies to classes, custom properties, mixins, and Tailwind
extensions. A class named `box-2` encodes a number; `card` encodes a role.

### 4. Component and page boundaries

- A **page** composes primitives. It does not re-implement them: a page that
  hand-rolls a button to look like the design system's button is a second button.
- A **primitive** owns one visual contract and the states that go with it. It does
  not know which page it is on, and it does not carry page-specific layout.
- A **layout primitive** (stack, grid, container, section) knows spacing and
  alignment. It knows nothing about the domain.

This is the same separation `component-design` draws between layout primitives and
domain components; the styling side of it is that the layout primitive owns the
spacing tokens and the domain component owns the content.

### 5. Global versus local

Ask, for every rule: *does this belong to one component or to the whole product?*

- **Local** — the rule belongs to one component and dies with it. It lives in the
  component's own stylesheet or its scoped block. This is the default.
- **Global** — the rule is a product-wide fact: the reset, the document
  background, the base font, the focus ring, the theme's own variables, the
  utility layer. Global rules live in one named place — the theme file, the
  global stylesheet, the Tailwind layer — and are read by everyone.

A global rule that only one component needs is a leak: it will be overridden by
the next component that wants the same name. A local rule that three components
need is duplication: it is a shared primitive that has not been named yet.

### 6. Cascade, specificity, and layering

The cascade is not an obstacle to fight; it is a system to use deliberately.

- **Layers first.** When the stack supports them — CSS `@layer`, Tailwind's layer
  order, a SCSS `@use` order — the order of the layers *is* the precedence
  contract: theme → base → layout → components → utilities → overrides. Write
  the layer order down once and keep it.
- **Specificity is a budget.** A selector's specificity is spent; a rule that
  needs `!important` has already lost. Prefer a flat, predictable selector shape
  over a deep descendant chain, and prefer a class over a tag-plus-id chain.
- **Do not fight the cascade with specificity.** If a rule keeps losing, the
  problem is the layer order or the abstraction, not the selector.
- **One owner per property.** Two rules that both set `margin` on the same element
  are two answers to one question. One of them is wrong.
- **Never `!important` to win an argument.** It is acceptable in exactly one
  place: an escape hatch inside a shared primitive for a documented case, and
  even then it belongs to the primitive's owner, not to a consumer.
- **Resets and base styles are global and boring.** The reset, the box model, the
  default focus outline, and the document theming are global. They are not a
  place to add convenience.

## Raw values and inline styles

These two rules come from the plan's §9.2 component rule, and they are the ones a
reviewer checks by hand until the Phase 6 hooks arrive.

- **No raw hex outside the token file.** A colour literal (`#fff`, `rgb(0 0 0 / 50%)`,
  `hsl(210 40% 96%)`) belongs in the token layer and nowhere else. The same is
  true of a raw shadow, and of a raw radius that other components also use. In
  Tailwind, the equivalent is an **arbitrary value** — `bg-[#1f2937]`,
  `p-[13px]` — which is a raw value with an extra step, so it is the same
  finding.
- **No inline layout styles when the stack has a styling primitive or utility.**
  `style={{ display: 'flex' }}`, `:style="{ width: '320px' }"`, `[style.width]`
  bypass the token layer, the layer order, the theme, and the media queries, all
  at once. Use the utility, the class, or the CSS rule. An inline style is
  acceptable only for a value that is genuinely computed at runtime — a measured
  height, a pointer position, a CSS custom property being set — and even then it
  should set a custom property rather than a layout property directly.

**The Phase 6 frontend hooks are implemented.** `component-gate` enforces the raw
hex and inline-layout rules for newly created owned components; `a11y-static`
checks accessible names. Both evaluate complete reconstructable files, skip edits
to existing files, and fail open when ownership or content cannot be evaluated.

## Responsive behaviour

- **Both ends are real.** The mobile layout and the desktop layout are both
  designed; "desktop first and it happens to fit" is not a mobile layout. Say
  what the narrow layout is.
- **Breakpoints follow content.** A breakpoint exists because the content needs a
  different arrangement at that width — two columns become one when the column
  would drop below a readable measure. A breakpoint that matches a device list
  rather than a content need is a guess that will be wrong.
- **Prefer a container boundary to a viewport boundary** when the component's
  available width depends on where it sits, not on how wide the window is: a
  sidebar card cannot use the viewport's breakpoints, because its width changes
  when the sidebar collapses. Use container queries or a layout boundary where the
  stack supports them.
- **No accidental overflow.** Long words, long unbroken strings (a URL, an ID), a
  large number, a translated label, and a user's own content are the causes.
  The layout wraps, truncates deliberately, or scrolls — and never pushes a
  horizontal scrollbar onto the page.
- **No fixed dimensions that break real content.** A fixed height on something
  that holds text breaks the moment the text is longer, the font is larger, or the
  locale changes. Fix the *space reserved* when the content is known to be a
  fixed shape (an image, an avatar); let content-driven elements size themselves,
  with a `min-` rather than a hard `height`.
- **Test the edges, not the middle:** the narrowest supported width, the widest
  supported width, and one width in between where the layout is at its tightest.

## Themes and modes

- **Light and dark are the same design in two palettes.** Both are produced from
  the same semantic roles; neither is derived from the other by inverting
  lightness. A token that only exists in one theme is a token that does not have
  a role.
- **Every colour token has a value in every theme.** A missing value falls back
  to the light theme's colour, and the result is unreadable — a token without a
  complete set is an incomplete theme.
- **No theme-specific hard-coded values outside the token layer.** If a rule
  needs to differ between themes, it reads a different **role**, not a different
  raw value. A theme block inside a component stylesheet is a token layer that
  has escaped its file.
- **RTL is a layout requirement, not a mirror.** Use logical properties
  (`margin-inline-start`, `padding-inline`, `inset-inline-start`, `border-start-start-radius`)
  so the same rule serves both directions. Icons that carry a direction (a back
  arrow, a chevron) mirror deliberately; icons that do not (a clock, a logo) do
  not. Test the RTL layout, because a physical `left: 12px` does not fail in
  LTR — it just fails in the other direction.
- **High contrast.** The product must remain usable when the user forces high
  contrast: borders that carry meaning get a visible border, not a subtle
  shadow; focus indicators stay visible; nothing relies on a background colour
  alone. A design that only works with its own palette is a design that fails
  forced colours.
- **Reduced motion.** The user may have asked the operating system to reduce
  motion; the product honours that (`prefers-reduced-motion`), and the CSS that
  does it is a global rule, not a per-component patch.

## Interactive states

Every interactive element has states, and the states are part of its contract, not
an afterthought.

| State | What it must do |
|---|---|
| **rest** | the resting appearance |
| **hover** | a pointer is over it — only on devices with a pointer |
| **focus-visible** | keyboard focus — the indicator must be **visible** |
| **active** | the press is happening |
| **disabled** | not available — and *why* is discoverable |
| **loading** | the work is in flight — the control says so and cannot be re-submitted |
| **error** | the attempt failed — the message is visible and attached to the thing that failed |
| **empty** | there is nothing to show — a different render from loading and from error |

Rules:

- **Focus is visible.** Removing the outline without replacing it makes the
  element unreachable by keyboard. `:focus-visible` is the preferred trigger;
  `:focus` with a `:focus:not(:focus-visible)` reset is the careful form. Never
  `outline: none` alone.
- **The focus indicator has enough contrast** against both the component and its
  background — 3:1 for a UI boundary — and it is not only a change of colour:
  a ring, an outline, or a border shift.
- **Colour is never the only signal.** A red border alone does not say "error" to
  a colour-blind user; the message, the icon, or the text does. The same applies
  to the disabled state, the selected state, and the required field.
- **Contrast is checked, not assumed.** Body text 4.5:1, large text and UI
  boundaries 3:1 — in **both** themes, and in every state, including hover and
  disabled.
- **Disabled is not the same as hidden, and not the same as `aria-disabled`.** A
  disabled control is removed from the tab order and is not submitted; an
  `aria-disabled` control stays focusable so a screen reader can explain why it
  cannot be used. Pick one and be consistent.
- **Hover styles never carry the only affordance.** On a touch device there is
  no hover, so anything reachable only by hover is unreachable.
- **The loading state preserves the layout.** A spinner replacing a wide button
  makes the page jump — the button keeps its size.

## Typography and layout

- **A readable type scale.** Sizes come from the scale, they increase with
  importance, and the ratio is a decision rather than a coincidence. A scale
  with a 13px step and a 14px step two tokens apart is not a scale.
- **Line height travels with the size.** A heading and body text do not share a
  line height.
- **Line length is bounded.** 45–75 characters for body text. A full-width
  paragraph on a 1600px screen is a defect even when the type is correct; the
  container is what fixes it.
- **Spacing is intentional.** The spacing scale is used as a scale. Two
  components that meet should meet on a scale step, and the rhythm of a page is
  visible when the steps are consistent.
- **The layout is stable while loading.** Space is reserved for what will arrive
  — the image's aspect ratio, the text lines, the card's height — so the content
  does not shift when the data lands. Layout shift is a performance defect
  (`lenses/performance.md`), and it is also a visual one.
- **Sizing is localisation-safe.** A label that fits in English may not fit in
  German, Finnish, or Arabic; a fixed width that fits the English string
  truncates the translated one. Prefer wrapping, `min-width` with a sensible
  `max-width`, and flexible sizing over fixed sizes.
- **Text wraps, and long words break.** `overflow-wrap: break-word` (or the
  stack's equivalent) on content that holds user or generated strings.
- **No layout hack hides content.** A negative margin that pulls an element over
  another, an `overflow: hidden` that clips the focus ring, or a fixed height
  that clips the third line of a message, is a defect: the content is still
  there, and it is now unreachable.
- **The focus ring is never clipped.** An `overflow: hidden` ancestor of a
  focusable element is a keyboard defect.

## Motion

- **Motion has a purpose.** It shows where something came from, it confirms an
  action, or it draws attention to a change. Motion that only moves is a cost
  paid by every user for nothing.
- **Duration is short and uniform.** 120–200ms for state changes, longer only
  when the motion carries meaning. The duration comes from the motion token.
- **Motion never blocks interaction.** The control is usable during the
  animation; the button is not covered by a spinner that intercepts clicks.
- **Motion never causes layout instability.** Animate `transform` and `opacity`;
  animating `width`, `height`, `top`, or `margin` moves layout on every frame.
  If a size must change, animate it deliberately and accept the cost, or use a
  transform that fakes it without moving the layout.
- **The reduced-motion fallback is real.** Under `prefers-reduced-motion:
  reduce`, the transition is removed or reduced to an opacity change, and the
  state change still happens — instantly, but completely. Nothing is left
  half-transitioned.
- **No motion is load-bearing.** If an animation is the only way a user learns
  something changed, the interface has a bug.

## Design-system primitives

- **Extend before you add.** Before introducing a new token, a new variant, or a
  new primitive, look for one that already covers the need. A second
  `--color-brand` next to `--color-accent` is a new token that must be
  maintained forever.
- **A variant needs a real contract.** A `size="xl"` variant is a contract: it
  has a name, a defined appearance, and a meaning that holds for every
  consumer. A one-off variant created for a single page is a local style wearing
  a shared name — it will be used by a second page, and then the name means
  whatever the second page needed.
- **Tokens have an owner.** Say who may add a token, who may change one, and
  what a change affects. A token set with no owner accumulates until changing a
  colour means finding every file that used it.
- **A shared change is a shared change.** Adding a token that other components
  will use, changing a primitive's appearance, or changing the scale is a
  design-system change: it is `task` at least, `project` when it spans
  applications, and it needs the criteria that name the affected components.
- **A local style stays local.** A one-off adjustment inside one component is
  fine and is not a primitive change. The distinction matters: the first is
  maintenance, the second is a contract with every other consumer.

## Framework guidance

Keep it short; each pack's addendum carries the stack's own traps.

- **React / Next.js.** Utility classes compose at the call site; a long list of
  utilities in a component is a component that has outgrown its abstraction —
  extract it into a primitive with a variant rather than repeating the list.
  `style={{}}` for layout is a finding. Keep `'use client'` as narrow as the
  boundary allows: a client boundary added for a style reason is a boundary that
  ships JavaScript to the client. Read the [React addendum](../../stacks/react/lenses.md)
  and the [Next.js addendum](../../stacks/next/lenses.md).
- **Vue / Nuxt.** `<style scoped>` keeps a component's rules local — the
  default, and the reason a rule does not need a global name. `:style` for
  layout is a finding. In Nuxt, the app's global stylesheet and the theme
  provider are global layers; a component rule that overrides them by
  specificity is fighting the layer order. Read the
  [Vue addendum](../../stacks/vue/lenses.md) and the
  [Nuxt addendum](../../stacks/nuxt/lenses.md).
- **Angular.** Component styles are encapsulated by default — that is the local
  boundary, and `::ng-deep` reaches past it into a child's DOM, which couples
  the parent to the child's internals. Host bindings (`[style.--x]`) are the
  sanctioned way to pass a value to a child, and they set a custom property
  rather than a layout property. Read the
  [Angular addendum](../../stacks/angular/lenses.md).
- **CSS modules.** A CSS module is the local boundary with hashed names: the
  class name is private to the component, so it cannot collide with another
  component's. The token layer still sits outside it — a module references
  `var(--space-4)`, it does not redefine the scale. A module's `composes:` of a
  shared class is the mechanism for reusing a variant without copying it.
- **Utility CSS (Tailwind and similar).** The utility layer is the local
  boundary; the **theme** block is the token layer, and the two are separated
  deliberately so a utility name means a token, not a literal. Extend the theme
  to add a token; do not reach for an arbitrary value. Configure the scale once
  (spacing, colours, radii, shadows, durations, easings) and take it from there.
  Long class strings that repeat across components are the signal to extract a
  primitive — the same signal a long prop list gives in `component-design`.
- **Shared and global styles.** The global stylesheet holds the reset, the
  document theming, the base typography, the focus-ring definition, the
  reduced-motion rule, and the theme variables — and nothing else. A global
  utility class (`sr-only`, `visually-hidden`) is a global rule with a single
  owner. Everything else belongs in a component.

## Reference material

- [`style` lens](../../lenses/style.md) — naming, props shape, developer English,
  and the idiom of the stack.
- [`performance` lens](../../lenses/performance.md) — layout shift, image sizing,
  bundle cost of a global stylesheet.
- [`accessibility` lens](../../lenses/accessibility.md) — contrast, focus, names,
  keyboard reachability.
- The stack addenda — [`react`](../../stacks/react/lenses.md),
  [`next`](../../stacks/next/lenses.md), [`vue`](../../stacks/vue/lenses.md),
  [`nuxt`](../../stacks/nuxt/lenses.md), [`angular`](../../stacks/angular/lenses.md) —
  each states what the lenses above mean for that stack.
- [`component-design`](../component-design/SKILL.md) — the component contract a
  primitive's props and states belong to.
- [`state-management`](../state-management/SKILL.md) — when the style depends on
  who owns a value: a loading, empty, error, or disabled appearance is a state
  decision before it is a style decision.
- [`frontend performance standards`](../../standards/frontend_performance_standards.ai.md)
  — the plugin defaults for render cost, media loading, layout stability, and
  performance evidence.

## Implementation workflow

1. Load `craft`; classify the route. A shared visual contract makes the work a
   `task`; a design-system change across applications is a `project`.
2. Resolve the stack and read its addendum, so the styling mechanism is the one
   the project already uses.
3. Find the token layer. Before writing any value, find the file that owns
   colours, spacing, typography, radii, shadows, and motion — and read what is
   already there.
4. Decide, per value: existing token, new token in the shared layer, or a
   deliberate one-off. Write down the choice; "there was no token" is the
   common answer and it is the one that needs a reason.
5. Decide the boundary: component-local, shared primitive, or global. Prefer
   local. Promote only when a second consumer exists.
6. Write the states: rest, hover, focus-visible, active, disabled, loading,
   error, empty. Focus visible, colour never the only signal, contrast checked
   in both themes.
7. Write the responsive behaviour: the narrow layout, the wide layout, the
   breakpoint and the content reason for it, and the overflow rule for long
   content.
8. Write the modes: light, dark, RTL, high contrast, reduced motion. Each is a
   rule over the same roles, not a second set of raw values.
9. Implement in the project's mechanism — utility, module, scoped block, or
   component styles — with no raw hex outside the token layer and no inline
   layout styles.
10. Reserve space for what loads later, so the layout does not shift.
11. Run the pack's checks through `frontend-craft check`.
12. Review the diff against the `style` lens, and against `accessibility` and
    `performance` when the change touches states, contrast, or the global
    stylesheet.

## Testing guidance

Test the **states and the modes**, not the CSS text:

- the states are distinguishable — the loading render differs from the empty
  render, and both differ from the error render;
- the error render names what failed and what the user can do;
- the disabled control cannot be re-submitted while the work is in flight;
- the keyboard focus indicator exists and is visible — assert the focusable
  element receives focus, and that the indicator rule applies;
- the accessible name is present on an icon-only control;
- the layout does not shift when the content arrives — assert the reserved
  dimensions, not the pixel screenshot;
- the token reference resolves — a rule that reads a custom property resolves to
  a real value, in both themes;
- the reduced-motion path applies — under the reduced-motion setting, the state
  change still happens.

Prefer assertions on rendered output, roles, names, and applied classes over
snapshot comparisons of styled markup; a snapshot of a class list changes with
every refactor and proves nothing about what a user sees.

The [`frontend-testing`](../frontend-testing/SKILL.md) skill now covers which
layer proves a visual state and what its assertion looks like. This section does
not duplicate it: it covers the styling states to assert, not the choice of unit
versus e2e, the assertion library, the runner, or the visual-regression
workflow. Those follow the pack's checks and the repository's established test
path.

## Review checklist

- Every colour, spacing, typography, radius, shadow, and duration value comes from
  the token layer; a literal appears only where it is genuinely one-off.
- No raw hex and no utility arbitrary value outside the token file.
- No inline layout style where the stack has a utility or a class.
- Token names describe a role, not a palette or a number.
- Each kind of value has exactly one source.
- Component-local by default; global only for a product-wide fact; the global
  stylesheet holds the reset, the theme, the base typography, and the focus ring.
- Layer order is defined once; specificity is not fought with `!important`.
- One owner per property: no two rules set the same property on the same element.
- The mobile and desktop layouts are both designed; the breakpoint has a content
  reason; container boundaries are used where the available width is not the
  viewport's.
- No accidental overflow: long words, long strings, and large numbers wrap or
  truncate deliberately.
- No fixed dimension that real content can break; space is reserved for what
  loads, and the layout does not shift.
- The theme is complete in both modes; no theme-specific literal outside the
  token layer.
- RTL uses logical properties; directional icons mirror deliberately.
- The layout survives forced colours; meaning never rests on a background colour
  alone.
- Every interactive element has a visible focus indicator with sufficient
  contrast, and focus is never clipped by an ancestor.
- Hover, focus-visible, active, disabled, loading, error, and empty states exist
  and are distinguishable; colour is never the only state signal.
- The type scale is coherent, line length is bounded, and spacing comes from the
  scale.
- Sizing is localisation-safe and text wraps.
- Motion is purposeful, short, non-blocking, and does not animate layout; the
  reduced-motion fallback still performs the state change.
- An existing token or primitive was extended before a new one was added; a new
  variant has a real contract; token ownership is recorded.
- A local style was not promoted to a shared change without the route to match.

## Related

- [`craft`](../craft/SKILL.md) — the route table, the worked examples, and the
  `project` trigger for a design-system change.
- [`component-design`](../component-design/SKILL.md) — the props and state
  contract a primitive's appearance belongs to.
- [`state-management`](../state-management/SKILL.md) — who owns the value whose
  appearance changes.
- [`style` lens](../../lenses/style.md) — the review lens this skill answers.
- [`accessibility` lens](../../lenses/accessibility.md) — contrast, focus, and
  names.
- [`performance` lens](../../lenses/performance.md) — layout shift and the cost of
  a global stylesheet.
