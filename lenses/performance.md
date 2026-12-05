# The `performance` lens

**Severity ceiling:** High

**Covers:** Re-render breadth, list virtualisation, bundle growth, lazy boundaries, image sizing, layout shift.

The performance lens looks at what the change costs the user: how much of the
page re-renders, how much of the bundle grows, how long the page waits.

## What to check

- **Re-render breadth.** A change that re-renders a whole tree costs every
  node in it. The state that changes often belongs as close to the leaves as
  it can, and the context value that changes has to be split so the
  consumers of the stable half do not re-render with it.
- **List virtualisation.** A list of hundreds of rows is a list that has to
  be virtualised or paginated. A list of ten is not, and virtualising it is
  a cost with no return.
- **Bundle growth.** A new dependency is a decision with a price: the size,
  the maintenance, and the licences. A heavy library imported into a route
  that is loaded on every page load is a decision nobody made on purpose.
- **Lazy boundaries.** A route, a heavy widget, a chart: the boundary that
  keeps it out of the first bundle is the boundary that keeps the first
  paint fast. The boundary has to be at a real seam, not inside a component
  that everything imports.
- **Image sizing.** An image without dimensions reserves no space, so the
  page shifts when it arrives. An image served at four times the size it is
  displayed at is bandwidth nobody asked for.
- **Layout shift.** Anything that appears after the first paint and pushes
  the content around is a shift. Reserve the space.

## What a finding looks like

A finding here is a re-render that reaches the whole tree, a list that will
not survive ten thousand rows, a dependency that lands in the first bundle,
a lazy boundary in the wrong place, or an image that moves the page when it
arrives.

## How to record it

```
frontend-craft review record --lenses performance \
  --finding '{"id":"F-6","lens":"performance","severity":"high","status":"confirmed","title":"the whole table re-renders on every keystroke in the filter","path":"components/ResultsTable.tsx"}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack.
