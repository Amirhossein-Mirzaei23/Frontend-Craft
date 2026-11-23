package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// file builds a TestFile from text.
func file(path, text string) TestFile {
	return TestFile{Path: path, Lines: splitLines(text)}
}

func splitLines(text string) []string {
	lines := []string{}
	current := ""
	for _, r := range text {
		if r == '\n' {
			lines = append(lines, current)
			current = ""
			continue
		}
		current += string(r)
	}
	return append(lines, current)
}

func TestTraceFindsTheOneTestThatNamesTheCriterion(t *testing.T) {
	files := []TestFile{
		file("e2e/health.spec.ts", `import { describe, it, expect } from "vitest"

describe("HealthPage", () => {
  it("HCP-1: renders ok when the service is healthy", async () => {
    expect(1).toBe(1)
  })
})
`),
	}

	trace := TraceCriteria(files, []string{"HCP-1"})

	if len(trace.Missing) != 0 {
		t.Errorf("HCP-1 is missing: %v", trace.Missing)
	}
	if len(trace.Criteria["HCP-1"]) != 1 {
		t.Fatalf("HCP-1 has %d tests, want 1", len(trace.Criteria["HCP-1"]))
	}
	where := trace.Criteria["HCP-1"][0]
	// The test title is kept whole, criterion ID included, exactly as
	// craft-workflow reports it.
	if where != "e2e/health.spec.ts::HCP-1: renders ok when the service is healthy" {
		t.Errorf("the test is reported as %q", where)
	}
	if !trace.OK() {
		t.Error("the trace should be green")
	}
}

func TestTraceReportsAMissingCriterion(t *testing.T) {
	files := []TestFile{
		file("e2e/health.spec.ts", `it("HCP-1: renders ok", () => {})`),
	}

	trace := TraceCriteria(files, []string{"HCP-1", "HCP-2"})

	if len(trace.Missing) != 1 || trace.Missing[0] != "HCP-2" {
		t.Errorf("the missing criteria are %v", trace.Missing)
	}
	if trace.OK() {
		t.Error("a missing criterion must fail the trace")
	}
}

func TestTraceReportsACriterionWithTwoTests(t *testing.T) {
	files := []TestFile{
		file("a.test.ts", `it("HCP-1: first", () => {})`),
		file("b.test.ts", `it("HCP-1: second", () => {})`),
	}

	trace := TraceCriteria(files, []string{"HCP-1"})

	if len(trace.Doubled) != 1 || trace.Doubled[0] != "HCP-1" {
		t.Errorf("the doubled criteria are %v", trace.Doubled)
	}
	if len(trace.Missing) != 0 {
		t.Errorf("a doubled criterion is not missing: %v", trace.Missing)
	}
}

func TestTraceReportsAnOrphan(t *testing.T) {
	files := []TestFile{
		file("a.test.ts", `it("HCP-9: a criterion that left the spec", () => {})`),
	}

	trace := TraceCriteria(files, []string{"HCP-1"})

	if len(trace.Orphans) != 1 {
		t.Fatalf("the orphans are %v", trace.Orphans)
	}
	if !strings.Contains(trace.Orphans[0], "HCP-9") {
		t.Errorf("the orphan is %q", trace.Orphans[0])
	}
}

func TestTraceIgnoresAnIDWithAnotherPrefix(t *testing.T) {
	files := []TestFile{
		file("a.test.ts", `it("PAY-1: another spec's criterion", () => {})`),
	}

	trace := TraceCriteria(files, []string{"HCP-1"})

	if len(trace.Orphans) != 0 {
		t.Errorf("PAY-1 is not this spec's prefix, so it is not an orphan: %v", trace.Orphans)
	}
}

func TestTraceIgnoresAnIDInsideALongerWord(t *testing.T) {
	files := []TestFile{
		file("a.test.ts", `it("XCUI-12: not a reference", () => {})`),
	}

	trace := TraceCriteria(files, []string{"CUI-1"})

	if len(trace.Criteria["CUI-1"]) != 0 {
		t.Errorf("XCUI-12 must not count as CUI-1: %v", trace.Criteria["CUI-1"])
	}
}

func TestTraceAttributesACommentToTheTestBelowIt(t *testing.T) {
	files := []TestFile{
		file("a.test.ts", `// HCP-1: the criterion this test proves
it("renders ok", () => {})
`),
	}

	trace := TraceCriteria(files, []string{"HCP-1"})

	if len(trace.Criteria["HCP-1"]) != 1 {
		t.Fatalf("the criterion was not found: %v", trace.Criteria)
	}
	if trace.Criteria["HCP-1"][0] != "a.test.ts::renders ok" {
		t.Errorf("the reference was attributed to %q", trace.Criteria["HCP-1"][0])
	}
}

func TestTraceFindsATestInAPythonFile(t *testing.T) {
	files := []TestFile{
		file("tests/test_health.py", `def test_health_page_renders_ok():
    """HCP-1: the criterion this test proves"""
    assert True
`),
	}

	trace := TraceCriteria(files, []string{"HCP-1"})

	if len(trace.Criteria["HCP-1"]) != 1 {
		t.Fatalf("the criterion was not found: %v", trace.Criteria)
	}
	if trace.Criteria["HCP-1"][0] != "tests/test_health.py::test_health_page_renders_ok" {
		t.Errorf("the test is reported as %q", trace.Criteria["HCP-1"][0])
	}
}

func TestFindTestFiles(t *testing.T) {
	root := t.TempDir()

	write := func(rel, text string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("e2e/health.spec.ts", `it("HCP-1: ok", () => {})`)
	write("src/components/Button.tsx", `export const Button = () => null`)
	write("node_modules/pkg/index.test.js", `it("HCP-2: skipped", () => {})`)
	write("tests/helpers/util.py", `x = 1`)

	files, err := FindTestFiles(root)
	if err != nil {
		t.Fatalf("FindTestFiles: %v", err)
	}

	var found []string
	for _, f := range files {
		found = append(found, f.Path)
	}

	if len(found) != 2 {
		t.Fatalf("the test files are %v, want e2e/health.spec.ts and tests/helpers/util.py", found)
	}
	if found[0] != "e2e/health.spec.ts" {
		t.Errorf("the first test file is %q", found[0])
	}
}
