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
  styling-discipline/
  framework-data/
  frontend-testing/
  review-protocol/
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

Phase 5 — `craft`, `spec`, `component-design`, and `state-management` ship; the rest
follow.
