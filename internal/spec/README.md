# spec

Parses the spec files and proves the criterion-to-test mapping.

Implemented in Phase 1:

- `Parse` reads `spec.md`: the title, the `Key · Route · Risk` line, the
  acceptance criteria table, the "Not tested, and why" block, the invariants,
  the contracts and the open questions.
- A question is answered when its Decision cell carries `(developer, <date>)`.
  `approve` refuses a spec with an open question: the agent must ask, not
  assume.
- Criterion IDs must match `^[A-Z][A-Z0-9]*-\d+$`. A row that breaks the rule
  is reported, not silently dropped.
- `ParseScenarios` reads `scenarios.md`; `ParseTasks` reads `tasks.md`, the
  sessions, their models and the criteria they cover.
- `TraceCriteria` maps every criterion to the tests that name it, and
  `FindTestFiles` finds the test files.

The format is craft-workflow's, unchanged — a developer reads one spec and
knows the other. See PLAN.md §7.1.

Phase 3 replaces the default test-file patterns with the globs the detected
stack pack declares.
