# skills

The skills the workflow loads. `craft` is the router and carries the route table
verbatim; the rest are loaded when the work calls for them.

Each skill is a directory with a `SKILL.md` whose frontmatter `description` states
when to load it.

```
skills/
  craft/              the router — classifies the request, then runs the route   [shipped]
  spec/               writing, changing, approving, or tracing a spec           [shipped]
  component-design/   creating or changing a frontend component                 [shipped]
  state-management/   adding state, a store, a cache, or a form                 [shipped]
  styling-discipline/   touching CSS, Tailwind, or a design-system primitive [shipped]
  framework-data/        framework data layer — server, client, cache, mutations [shipped]
  frontend-testing/   choosing assertions, writing a test, unit vs. e2e [shipped]
  review-protocol/    reviewing diffs and producing Gate B evidence [shipped]
  minimal-code/       keeping implementation within the approved contract [shipped]
  validation-discipline/ selecting and recording meaningful checks [shipped]
  test-discipline/    keeping frontend tests contractual and isolated [shipped]
  debugging/          diagnosing failures from evidence to root cause [shipped]
  git-hygiene/        preserving repository state and scoped diffs [shipped]
```

`craft/SKILL.md` carries PLAN.md §3.1's route classification table **verbatim** and
the twenty worked route examples from `docs/route-examples.md`. A test
(`tests/route_examples_test.go`) fails when either drifts.

`spec/SKILL.md` loads when the work needs a spec: a new `task` or `project`
request that carries a rule, an edit to an existing spec, the scenarios that go
with it, or a question about where the spec stands and which test proves which
criterion. It documents the commands the binary actually implements and the
approval boundary: the agent writes the draft, the developer approves it.

`component-design/SKILL.md` loads when creating or changing a frontend component. It
covers the component contract, state ownership, composition, accessibility, rendering
cost, framework boundaries, focused tests, and review checklist. Load `craft` first so
component work is classified before this guidance is applied.

`state-management/SKILL.md` loads when the work adds state, a store, a cache, or a
form. It covers the six kinds of state and who owns each one, the single source of
truth rule, derived versus stored state, the async state machine (`loading`, `empty`,
`success`, `error`, `retry`, `cancelled`, `reset`), mutations with rollback and
invalidation, stale responses, persistence and SSR/hydration risks, form ownership
and validation, when a store is and is not the right answer, and the `project`
trigger for a state-management migration. Load `craft` first so the work is classified
before this guidance is applied.

`styling-discipline/SKILL.md` loads when the work touches CSS, Tailwind, or a
design-system primitive. It covers the styling contract — semantic tokens over raw
values, one source per kind of value, intentional naming, component and page
boundaries, global versus local rules, and cascade, specificity, and layering
discipline — plus responsive behaviour, themes and modes (light/dark, RTL, high
contrast, reduced motion), the interactive states, typography and layout, motion,
and the discipline for extending a design system rather than inventing a
one-off. It states the raw-value and inline-style rules plainly; the shipped
`component-gate` enforces these rules for newly created owned components. Load `craft` first so the work is
classified before this guidance is applied.

`framework-data/SKILL.md` loads when the work reads or writes data through the
framework — a server component, a server action, a route handler, a loader, a
composable, an HTTP client, a query cache, or a server route. It covers the data
boundary (server-owned data versus client state, server versus client rendering,
request scope versus application scope, public data versus secrets), the data
lifecycle (loading, cached, empty, success, error, retry, cancellation, stale,
invalidated), SSR and hydration, request correctness (stable keys, deduplication,
abort and cleanup, races, explicit cache lifetime and invalidation),
authentication and the server-side mutation boundary, and mutations with their
invalidation rules. It states when a framework data primitive is the right tool
and when a direct request is, and when the request belongs in a server boundary
at all. Load `craft` first so the work is classified before this guidance is
applied.

`frontend-testing/SKILL.md` loads when the work chooses assertions, writes a
test, or decides between unit, component, integration, and browser coverage. It
covers the testing boundary — observable behaviour and public contracts,
behaviour over implementation details, one test per criterion ID, no
coverage-driven tests, and no snapshot spam — the layer each behaviour belongs
in, the frontend-specific behaviours that need coverage (the data states,
keyboard and focus, accessible names and announcements, the controlled and
uncontrolled contracts, the SSR and hydration boundary, the authenticated and
unauthenticated paths, the mutation paths, and contractual responsive
behaviour), the isolation rules that keep a suite deterministic, and concise
guidance for React/Next.js, Vue/Nuxt, Angular, and browser tests. It keeps the
decided choices intact: Storybook's test-runner is v1's only visual and
component-testing tool, Q2 is not resolved, the shipped `testing_standards.ai.md`
provides plugin defaults, and the Phase 6 frontend hooks and tiered check command
are implemented. Deep checks are recorded separately from the required Gate A set
unless the project's configuration promotes them. Load `craft` first so the work is
classified before this guidance is applied.

`review-protocol/SKILL.md` loads when acting as a reviewer or adjudicating review
findings. It requires the complete lens floor, records the review round, and
defines Gate B evidence, finding severity and status, reviewer boundaries, and
developer-only adjudication. Load `craft` first; the protocol links to the
lenses, stack addenda, and reviewer agents rather than duplicating them.

The cross-cutting skills load alongside the domain skills:

- `minimal-code/SKILL.md` loads for any implementation or refactor and keeps the
  change within its approved contract, scope, and non-goals.
- `validation-discipline/SKILL.md` loads when selecting, running, or reporting
  checks; it derives evidence from the criteria, stack, and changed surface.
- `test-discipline/SKILL.md` loads when designing, adding, or reviewing tests;
  it keeps criterion mapping, failure coverage, determinism, and isolation honest.
- `debugging/SKILL.md` loads for failures, regressions, flaky tests, or unexpected
  state; it follows evidence to the first incorrect transition and a regression test.
- `git-hygiene/SKILL.md` loads before editing, reviewing, or reporting changes;
  it preserves existing work and keeps the diff scoped.

These skills link to `craft` where route classification matters and defer to the
frontend-specific testing, review, state, data, and styling skills for detailed
domain guidance. Project standards layering and `frontend-craft std` are shipped; the Phase 6
frontend hooks and tiered checks are implemented.

Phase 5 — `craft`, `spec`, `component-design`, `state-management`,
`styling-discipline`, `framework-data`, `frontend-testing`, `review-protocol`,
`minimal-code`, `validation-discipline`, `test-discipline`, `debugging`, and
`git-hygiene` ship. The five plugin standards, project layering, and slash commands
ship. See `commands/` for the concise command definitions.
