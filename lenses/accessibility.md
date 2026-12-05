# The `accessibility` lens

**Severity ceiling:** Critical

**Covers:** Roles and names, focus order, keyboard reachability, contrast, form labels, live regions.

The accessibility lens is the one where a shortcut is a defect. An interface
that only works with a mouse is broken for a keyboard user, and a broken
interface for a keyboard user is a broken interface.

## What to check

- **Roles and names.** Every interactive element has a role and an accessible
  name. A `<div onClick>` is not a button: it has no role, no name, no
  keyboard reachability and no focus ring. An icon-only button needs an
  `aria-label` or a visually hidden text.
- **Focus order.** The focus order follows the reading order. A positive
  `tabindex` breaks it. A modal that traps focus must return the focus to
  the element that opened it.
- **Keyboard reachability.** Everything that can be clicked can be operated
  from the keyboard, in a sensible order, with `Escape` closing what
  `Escape` should close.
- **Contrast.** Text meets 4.5:1, large text and UI borders meet 3:1. A
  colour that only differs from its background by a shade is not a colour
  difference.
- **Form labels.** Every field has a label, associated by `for`/`id` or by
  wrapping. A placeholder is not a label: it disappears when the field is
  filled in.
- **Live regions.** A region that updates without the user acting (a search
  result count, an error that appears, a save confirmation) announces
  itself, politely or assertively as the case demands. A silent update is
  invisible to a screen reader user.

## What a finding looks like

A finding here is an element a keyboard cannot reach, a control with no
accessible name, a label that is not associated with its field, a contrast
below the ratio, or a live update nothing announces.

## How to record it

```
frontend-craft review record --lenses accessibility \
  --finding '{"id":"F-4","lens":"accessibility","severity":"critical","status":"confirmed","title":"the icon button has no accessible name","path":"components/ui/IconButton.tsx","line":24}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack.
