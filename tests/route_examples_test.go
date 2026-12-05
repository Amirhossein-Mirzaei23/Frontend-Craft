// Package tests holds the integration and content checks for frontend-craft.
//
// The route table is the plugin's front door: the `craft` skill must carry
// PLAN.md §3.1 verbatim, and the worked examples must classify the way the
// table says they should. These checks fail when either drifts.
package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoRoot is the repository root, one directory above this package.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("cannot resolve the repository root: %v", err)
	}
	return root
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read %s: %v", path, err)
	}
	return string(data)
}

// planSection31 returns PLAN.md §3.1, from its heading to the next top-level
// heading.
func planSection31(t *testing.T, plan string) string {
	t.Helper()
	const heading = "### 3.1 Route classification for frontend (decided)"
	start := strings.Index(plan, heading)
	if start < 0 {
		t.Fatalf("PLAN.md does not carry the %q heading", heading)
	}
	rest := plan[start:]
	end := strings.Index(rest, "\n## 4. Target architecture")
	if end < 0 {
		t.Fatal("PLAN.md §3.1 has no end: the §4 heading is missing")
	}
	return rest[:end]
}

// TestCraftSkillCarriesPlanRouteTableVerbatim checks that the `craft` skill
// carries every line of PLAN.md §3.1, unchanged. The table is the contract the
// router applies; a paraphrase is a different contract.
func TestCraftSkillCarriesPlanRouteTableVerbatim(t *testing.T) {
	root := repoRoot(t)
	plan := readFile(t, filepath.Join(root, "PLAN.md"))
	skill := readFile(t, filepath.Join(root, "skills", "craft", "SKILL.md"))

	for _, line := range strings.Split(planSection31(t, plan), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.Contains(skill, trimmed) {
			t.Errorf("skills/craft/SKILL.md does not carry the PLAN.md §3.1 line verbatim:\n  %s", trimmed)
		}
	}
}

// The canonical name of every trigger the examples may use. Each name comes
// from one row of the PLAN.md §3.1 component table or from one bullet of its
// promotion list.
var exampleTriggers = []string{
	"Own state",
	"Props contract",
	"Accessibility requirement",
	"Route rule",
	"SSR/CSR boundary",
	"Authentication path",
	"Payment path",
	"API contract",
	"i18n/SEO",
	"Mutation path",
	"Shared component",
	"Shared visual contract",
	"Rendering model",
	"State-management migration",
	"Design-system change",
	"Performance rework",
}

// exampleRow is one worked route example.
type exampleRow struct {
	number  int
	request string
	route   string
	reason  string
	line    string
}

var exampleLine = regexp.MustCompile("^\\|\\s*(\\d+)\\s*\\|\\s*(.+?)\\s*\\|\\s*`(quick|task|project)`\\s*\\|\\s*(.+?)\\s*\\|\\s*$")

// exampleRows reads the worked examples out of a Markdown document.
func exampleRows(t *testing.T, document string) []exampleRow {
	t.Helper()
	var rows []exampleRow
	for _, line := range strings.Split(document, "\n") {
		match := exampleLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		number := 0
		for _, digit := range match[1] {
			number = number*10 + int(digit-'0')
		}
		rows = append(rows, exampleRow{
			number:  number,
			request: match[2],
			route:   match[3],
			reason:  match[4],
			line:    line,
		})
	}
	if len(rows) == 0 {
		t.Fatal("no worked examples found")
	}
	return rows
}

// triggersIn returns the canonical trigger names a reason cell names.
func triggersIn(reason string) []string {
	var found []string
	lower := strings.ToLower(reason)
	for _, trigger := range exampleTriggers {
		if strings.Contains(lower, strings.ToLower(trigger)) {
			found = append(found, trigger)
		}
	}
	return found
}

// TestWorkedExamplesCarryExactlyOneReason checks the property the examples
// exist to teach: one route decision, one reason. A row that names two
// triggers hides the boundary it was written to show.
func TestWorkedExamplesCarryExactlyOneReason(t *testing.T) {
	root := repoRoot(t)
	document := readFile(t, filepath.Join(root, "docs", "route-examples.md"))

	for _, row := range exampleRows(t, document) {
		triggers := triggersIn(row.reason)
		switch row.route {
		case "quick":
			if len(triggers) != 0 {
				t.Errorf("example %d stays quick but names a trigger: %v", row.number, triggers)
			}
			if !strings.Contains(row.reason, "No rule carried") {
				t.Errorf("example %d stays quick but does not say that it carries no rule: %s", row.number, row.reason)
			}
		case "task", "project":
			if len(triggers) != 1 {
				t.Errorf("example %d names %d reasons (%v); it must name exactly one", row.number, len(triggers), triggers)
			}
		default:
			t.Errorf("example %d has the route %q; it must be quick, task or project", row.number, row.route)
		}
	}
}

// TestWorkedExamplesCoverEveryTrigger checks that no trigger in PLAN.md §3.1
// is left without an example.
func TestWorkedExamplesCoverEveryTrigger(t *testing.T) {
	root := repoRoot(t)
	document := readFile(t, filepath.Join(root, "docs", "route-examples.md"))
	rows := exampleRows(t, document)

	covered := map[string]bool{}
	for _, row := range rows {
		for _, trigger := range triggersIn(row.reason) {
			covered[trigger] = true
		}
	}
	for _, trigger := range exampleTriggers {
		if !covered[trigger] {
			t.Errorf("no worked example covers the trigger %q", trigger)
		}
	}
}

// TestWorkedExamplesCoverEveryRoute checks that all three routes are
// exercised, and that the quick side is not a single example.
func TestWorkedExamplesCoverEveryRoute(t *testing.T) {
	root := repoRoot(t)
	document := readFile(t, filepath.Join(root, "docs", "route-examples.md"))
	rows := exampleRows(t, document)

	if len(rows) < 15 || len(rows) > 20 {
		t.Errorf("there are %d worked examples; the plan asks for 15 to 20", len(rows))
	}

	counts := map[string]int{}
	for _, row := range rows {
		counts[row.route]++
	}
	for _, route := range []string{"quick", "task", "project"} {
		if counts[route] == 0 {
			t.Errorf("no worked example takes the %s route", route)
		}
	}
	if counts["quick"] < 2 {
		t.Errorf("only %d worked examples stay quick; the quick side needs more than one", counts["quick"])
	}
}

// TestWorkedExamplesAreIdenticalInTheSkill checks that the docs and the
// `craft` skill carry the same rows. The skill is what the model reads, so the
// docs must not be able to drift away from it.
func TestWorkedExamplesAreIdenticalInTheSkill(t *testing.T) {
	root := repoRoot(t)
	document := readFile(t, filepath.Join(root, "docs", "route-examples.md"))
	skill := readFile(t, filepath.Join(root, "skills", "craft", "SKILL.md"))

	rows := exampleRows(t, document)
	skillRows := exampleRows(t, skill)
	if len(skillRows) != len(rows) {
		t.Fatalf("the skill carries %d worked examples and the docs carry %d", len(skillRows), len(rows))
	}
	for index, row := range rows {
		if skillRows[index].line != row.line {
			t.Errorf("worked example %d differs:\n  docs:  %s\n  skill: %s", row.number, row.line, skillRows[index].line)
		}
		if !strings.Contains(skill, row.line) {
			t.Errorf("the skill does not carry worked example %d verbatim:\n  %s", row.number, row.line)
		}
	}
}

// TestCraftSkillStatesTheClassificationOrder checks the two statements the
// router is built on: it classifies before it selects the workflow, and a
// component does not need a spec by default.
func TestCraftSkillStatesTheClassificationOrder(t *testing.T) {
	root := repoRoot(t)
	skill := readFile(t, filepath.Join(root, "skills", "craft", "SKILL.md"))

	required := []string{
		"Classify before you select the workflow.",
		"A component does not need a spec by default.",
		"Promote, never demote.",
	}
	for _, phrase := range required {
		if !strings.Contains(skill, phrase) {
			t.Errorf("skills/craft/SKILL.md does not state %q", phrase)
		}
	}
}
