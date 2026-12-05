# Frontend Performance Standards

Plugin default for changes with a performance contract, budget, or applicable
performance lens. Read the detected stack addendum before choosing a boundary.

## Cost and budgets

- A performance requirement MUST name a measurable budget: for example a Core Web
  Vital such as LCP, CLS, or INP; interaction latency; bundle size; request count;
  or render time.
- Code SHOULD avoid unnecessary renders, repeated computation, duplicate requests,
  and work on paths the user cannot see. State SHOULD be colocated with the
  smallest component that needs it.
- Lists MUST use stable item identity. The implementation SHOULD account for list
  size; it MUST use pagination or virtualization only when the data size and user
  path justify the added complexity.
- Bundle boundaries MUST reflect user-visible routes and server/client ownership.
  Client JavaScript MUST not include server-only code, secrets, or avoidable heavy
  dependencies.
- Memoization, caching, and prefetching SHOULD follow measured evidence and an
  explicit invalidation or lifetime rule; they MUST not be added as guesses.

## Media and rendering

- Images MUST have dimensions or an equivalent reserved space, use responsive
  sources when display size varies, and load at a size appropriate to the slot.
- Fonts MUST define a usable fallback and a loading strategy that does not make
  text invisible or cause avoidable layout shift.
- Loading, empty, and error states MUST reserve or manage space so content does
  not unexpectedly jump. User-visible responsiveness matters more than a green
  micro-benchmark.
- Changes that affect a performance budget MUST run the repository's applicable
  performance evidence and report the command and result. Do not claim a
  performance check was run when it was not.

## Related guidance

- [`framework-data`](../skills/framework-data/SKILL.md) — request, cache, SSR, and
  server/client boundaries.
- [`styling-discipline`](../skills/styling-discipline/SKILL.md) — layout, media,
  loading states, and responsive rules.
- [`performance` lens](../lenses/performance.md) — render cost, lists, bundles,
  images, and layout shift.
- Detected stack addenda: [`Next`](../stacks/next/lenses.md),
  [`Nuxt`](../stacks/nuxt/lenses.md), [`React`](../stacks/react/lenses.md),
  [`Vue`](../stacks/vue/lenses.md), and [`Angular`](../stacks/angular/lenses.md).
