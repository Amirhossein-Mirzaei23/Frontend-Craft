package spec

import (
	"strings"
	"testing"
)

// aSpec is a spec.md with one criterion and one open question.
const aSpec = `# SPEC: Add a health check page

Key: HCP · Route: task · Risk: low
Created: 2026-11-23

## Problem

The app has no page that says whether it is alive.

## Non-goals
- No dashboards.

## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| HCP-1 | WHEN the app is healthy, THE HealthPage SHALL render "ok". | BUSINESS RULE | A blank page on a healthy service. |
| HCP-2 | WHEN the app is unhealthy, THE HealthPage SHALL render the failing check. | BUSINESS RULE | A green page on a broken service. |

Not tested, and why:
- The refresh button — FRAMEWORK BEHAVIOR

## Invariants
- INV-1 — The page never talks to the database — owned by the route — enforced by a fetch call

## Contracts
None.

## Open questions

| Question | Options | Decision |
|---|---|---|
| Which checks does the page show? | all, or one |  |
`

// answeredSpec is the same spec with the question answered.
const answeredSpec = `# SPEC: Add a health check page

Key: HCP · Route: task · Risk: low
Created: 2026-11-23

## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| HCP-1 | WHEN the app is healthy, THE HealthPage SHALL render "ok". | BUSINESS RULE | A blank page. |

## Open questions

| Question | Options | Decision |
|---|---|---|
| Which checks does the page show? | all, or one | All of them (developer, 2026-11-23) |
`

func TestParseReadsTheHeader(t *testing.T) {
	s := Parse(aSpec)

	if s.Title != "Add a health check page" {
		t.Errorf("title is %q", s.Title)
	}
	if s.Key != "HCP" {
		t.Errorf("key is %q", s.Key)
	}
	if s.Route != "task" {
		t.Errorf("route is %q", s.Route)
	}
	if s.Risk != "low" {
		t.Errorf("risk is %q", s.Risk)
	}
	if s.Created != "2026-11-23" {
		t.Errorf("created is %q", s.Created)
	}
}

func TestParseReadsTheCriteria(t *testing.T) {
	s := Parse(aSpec)

	if len(s.Criteria) != 2 {
		t.Fatalf("got %d criteria, want 2", len(s.Criteria))
	}
	first := s.Criteria[0]
	if first.ID != "HCP-1" {
		t.Errorf("the first criterion is %q", first.ID)
	}
	if !strings.Contains(first.Text, "SHALL render") {
		t.Errorf("the criterion text is %q", first.Text)
	}
	if first.Class != "BUSINESS RULE" {
		t.Errorf("the class is %q", first.Class)
	}
	if first.Failure == "" {
		t.Error("the failure column was lost")
	}
	if ids := CriterionIDs(s); len(ids) != 2 || ids[0] != "HCP-1" || ids[1] != "HCP-2" {
		t.Errorf("the criterion IDs are %v", ids)
	}
}

func TestParseReadsTheNotTestedBlock(t *testing.T) {
	s := Parse(aSpec)

	if len(s.NotTested) != 1 {
		t.Fatalf("got %d not-tested entries, want 1", len(s.NotTested))
	}
	if !strings.Contains(s.NotTested[0], "FRAMEWORK BEHAVIOR") {
		t.Errorf("the not-tested entry is %q", s.NotTested[0])
	}
}

func TestParseReadsTheInvariants(t *testing.T) {
	s := Parse(aSpec)

	if len(s.Invariants) != 1 {
		t.Fatalf("got %d invariants, want 1", len(s.Invariants))
	}
	if !strings.Contains(s.Invariants[0], "INV-1") {
		t.Errorf("the invariant is %q", s.Invariants[0])
	}
}

func TestParseFindsTheOpenQuestion(t *testing.T) {
	s := Parse(aSpec)

	if len(s.Questions) != 1 {
		t.Fatalf("got %d questions, want 1", len(s.Questions))
	}
	if s.Questions[0].Question != "Which checks does the page show?" {
		t.Errorf("the question is %q", s.Questions[0].Question)
	}
	if s.Questions[0].Options != "all, or one" {
		t.Errorf("the options are %q", s.Questions[0].Options)
	}
	if s.Questions[0].Answered {
		t.Error("a question with an empty decision must not count as answered")
	}
	if len(UnansweredQuestions(s)) != 1 {
		t.Errorf("got %d unanswered questions, want 1", len(UnansweredQuestions(s)))
	}
}

func TestParseFindsTheAnsweredQuestion(t *testing.T) {
	s := Parse(answeredSpec)

	if len(s.Questions) != 1 {
		t.Fatalf("got %d questions, want 1", len(s.Questions))
	}
	if !s.Questions[0].Answered {
		t.Error("a decision carrying (developer, date) must count as answered")
	}
	if len(UnansweredQuestions(s)) != 0 {
		t.Errorf("got %d unanswered questions, want 0", len(UnansweredQuestions(s)))
	}
}

func TestParseRejectsAnInvalidCriterionID(t *testing.T) {
	bad := `# SPEC: Bad

Key: BAD · Route: task · Risk: low

## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| lower-1 | WHEN x, THE y SHALL z. | BUSINESS RULE | nothing |
| BAD-2 | WHEN x, THE y SHALL z. | BUSINESS RULE | nothing |
`
	s := Parse(bad)

	if len(s.Criteria) != 1 || s.Criteria[0].ID != "BAD-2" {
		t.Errorf("the valid criterion was not kept: %v", CriterionIDs(s))
	}
	if len(s.InvalidIDs) != 1 || s.InvalidIDs[0] != "lower-1" {
		t.Errorf("the invalid ID was not reported: %v", s.InvalidIDs)
	}
	problems := s.Problems()
	if len(problems) == 0 {
		t.Error("a spec with an invalid ID must report a problem")
	}
}

func TestParseReportsADuplicateCriterion(t *testing.T) {
	dup := `# SPEC: Dup

Key: DUP · Route: task · Risk: low

## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| DUP-1 | WHEN x, THE y SHALL z. | BUSINESS RULE | nothing |
| DUP-1 | WHEN a, THE b SHALL c. | BUSINESS RULE | nothing |
`
	s := Parse(dup)

	if len(s.DuplicateIDs) != 1 || s.DuplicateIDs[0] != "DUP-1" {
		t.Errorf("the duplicate was not reported: %v", s.DuplicateIDs)
	}
	if len(s.Criteria) != 1 {
		t.Errorf("a duplicated criterion must appear once, got %d", len(s.Criteria))
	}
}

func TestParseToleratesAnEmptyDocument(t *testing.T) {
	s := Parse("")

	if s == nil {
		t.Fatal("Parse returned nil")
	}
	if len(s.Criteria) != 0 {
		t.Error("an empty document has no criteria")
	}
	if len(s.Problems()) == 0 {
		t.Error("an empty document must report problems")
	}
}

func TestValidCriterionID(t *testing.T) {
	valid := []string{"CUI-1", "PAY-12", "A1-2", "X-999"}
	invalid := []string{"cui-1", "CUI_1", "CUI-", "-1", "CUI1", "CUI-1a", ""}

	for _, id := range valid {
		if !ValidCriterionID(id) {
			t.Errorf("%q should be valid", id)
		}
	}
	for _, id := range invalid {
		if ValidCriterionID(id) {
			t.Errorf("%q should be invalid", id)
		}
	}
}

func TestParseScenarios(t *testing.T) {
	text := `<!-- preamble -->

## HCP-1

- Given the service is healthy, when the page loads, then it renders "ok".
- Given the service is healthy, when the page reloads, then it renders "ok".

## HCP-2

- Given the service is down, when the page loads, then it renders the failure.

## Retired

### HCP-9

- Given a retired criterion, when nothing happens, then nothing happens.
`
	s := ParseScenarios(text)

	if len(s.Sections) != 2 {
		t.Fatalf("got %d sections, want 2", len(s.Sections))
	}
	if len(s.ScenarioLines("HCP-1")) != 2 {
		t.Errorf("HCP-1 has %d scenarios, want 2", len(s.ScenarioLines("HCP-1")))
	}
	if len(s.ScenarioLines("HCP-2")) != 1 {
		t.Errorf("HCP-2 has %d scenarios, want 1", len(s.ScenarioLines("HCP-2")))
	}
	if len(s.Retired["HCP-9"]) == 0 {
		t.Error("the retired section was lost")
	}
	if covered := s.Covered(); len(covered) != 2 {
		t.Errorf("the covered criteria are %v", covered)
	}
}

func TestParseTasks(t *testing.T) {
	text := `# TASKS: Add a health check page

Spec: spec.md · Key: HCP · Route: task · State: pending
Checkpoint: ` + "`npm test`" + `

## Session 1 — Add the route

State: pending · Covers: HCP-1, HCP-2
Model: sonnet — a normal frontend change

- [ ] T1 — add the route in ` + "`app/health/page.tsx`" + ` — HCP-1
- [x] T2 — test HCP-2 in ` + "`e2e/health.spec.ts`" + `

## Session 2 — Polish

State: pending · Covers: HCP-1
Model: haiku — mechanical
`
	tasks := ParseTasks(text)

	if tasks.Title != "Add a health check page" {
		t.Errorf("the title is %q", tasks.Title)
	}
	if tasks.Key != "HCP" || tasks.Route != "task" {
		t.Errorf("the metadata is %q / %q", tasks.Key, tasks.Route)
	}
	if tasks.Checkpoint != "npm test" {
		t.Errorf("the checkpoint is %q", tasks.Checkpoint)
	}
	if len(tasks.Sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(tasks.Sessions))
	}

	first := tasks.Sessions[0]
	if first.Number != 1 {
		t.Errorf("the first session is %d", first.Number)
	}
	if len(first.Covers) != 2 {
		t.Errorf("session 1 covers %v", first.Covers)
	}
	if first.Model != "sonnet — a normal frontend change" {
		t.Errorf("the model is %q", first.Model)
	}
	if len(first.Tasks) != 2 {
		t.Fatalf("session 1 has %d tasks, want 2", len(first.Tasks))
	}
	if first.Tasks[0].ID != "HCP-1" {
		t.Errorf("the first task serves %q", first.Tasks[0].ID)
	}
	if !first.Tasks[1].Done {
		t.Error("a ticked box must be reported as done")
	}
}
