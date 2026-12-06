# standards

The plugin defaults for implementers and reviewers. The five files are focused,
operational rules and link to the detailed skills and lenses:

- [`component_design_standards.ai.md`](./component_design_standards.ai.md) — component contracts, composition, ownership, accessibility, and focused behaviour evidence.
- [`frontend_performance_standards.ai.md`](./frontend_performance_standards.ai.md) — budgets, render and bundle cost, media loading, layout stability, and performance evidence.
- [`accessibility_standards.ai.md`](./accessibility_standards.ai.md) — semantic controls, names, keyboard and focus, contrast, responsive modes, and accessibility checks.
- [`state_management_standards.ai.md`](./state_management_standards.ai.md) — ownership, async transitions, mutations, persistence, hydration, and server boundaries.
- [`testing_standards.ai.md`](./testing_standards.ai.md) — test-layer selection, criterion traceability, observable behaviour, isolation, and deterministic async tests.

## Layering and the `std` command

`frontend-craft std` reads the effective standards without changing repository state.
Plugin defaults come from this directory; project files come from `<repo>/aidocs/`.
The repository defaults to the current working directory (or its existing `--cwd`
root convention), and the plugin root can be supplied with `--plugin-root`.

Files use the logical names above with either `.ai.md` or `.human.md`:

```text
frontend-craft std
frontend-craft std component_design_standards
```

A project file with the same logical name replaces the plugin default. Project-only
files are included, and output is sorted by logical name. `.human.md` files are
reported as `project, human-owned`; they are readable but are never written or
renamed by the agent. An unknown name exits non-zero. A missing `aidocs/` directory
simply means that the plugin defaults remain effective.

See [PLAN.md](../PLAN.md) for the design.
