// Package spec parses the spec files and proves the criterion-to-test mapping.
//
// The file format is craft-workflow's, unchanged: a developer reads one spec
// and knows the other. The rules the parser enforces come from PLAN.md §7.1:
//
//   - Criterion IDs match ^[A-Z][A-Z0-9]*-\d+$ (e.g. CUI-1, PAY-12).
//   - Every criterion needs exactly one test naming that ID.
//   - Risk: high when the change touches auth, payments, routing, SSR/CSR
//     boundaries, i18n, SEO metadata, API contracts, or a11y-critical flows.
//   - A spec with an unanswered question is refused by approve.
//
// The parser never returns an error for a malformed document. It returns what
// it can and lists what it found wrong, because the caller needs to report
// the problem, not crash on it.
package spec

import (
	"fmt"
	"regexp"
	"strings"
)

// Criterion is one row of the Acceptance criteria table.
type Criterion struct {
	// ID is the criterion identifier, e.g. CUI-1.
	ID string `json:"id"`
	// Text is the criterion itself, in EARS form.
	Text string `json:"text"`
	// Class is the criterion class, e.g. BUSINESS RULE.
	Class string `json:"class"`
	// Failure is the realistic bug this criterion catches.
	Failure string `json:"failure"`
}

// Question is one row of the Open questions table.
type Question struct {
	Question string `json:"question"`
	Options  string `json:"options"`
	Decision string `json:"decision"`
	// Answered is true when the Decision column carries a developer answer.
	Answered bool `json:"answered"`
}

// Spec is a parsed spec.md.
type Spec struct {
	// Title is the text after "# SPEC: ".
	Title string `json:"title"`
	// Key is the criterion prefix, e.g. CUI.
	Key string `json:"key"`
	// Route is quick, task or project.
	Route string `json:"route"`
	// Risk is low or high.
	Risk string `json:"risk"`
	// Created is the date line, as written.
	Created string `json:"created"`
	// Criteria are the acceptance criteria, in file order.
	Criteria []Criterion `json:"criteria"`
	// NotTested lists the behaviours that are deliberately not tested.
	NotTested []string `json:"not_tested"`
	// Invariants are the statements that must stay true.
	Invariants []string `json:"invariants"`
	// Contracts is the Contracts section, as written.
	Contracts string `json:"contracts"`
	// Questions are the open questions, in file order.
	Questions []Question `json:"questions"`
	// DuplicateIDs lists criterion IDs that appear more than once.
	DuplicateIDs []string `json:"duplicate_ids"`
	// InvalidIDs lists table rows whose ID does not match the ID rule.
	InvalidIDs []string `json:"invalid_ids"`
}

// The parsers of the format. Kept close to craft-workflow's so the two
// implementations agree on the same document.
var (
	specTitle = regexp.MustCompile(`(?m)^#\s+SPEC:\s*(.+?)\s*$`)
	metaKey   = regexp.MustCompile(`(?i)\bKey:\s*([A-Za-z0-9_-]+)`)
	metaRoute = regexp.MustCompile(`(?i)\bRoute:\s*([A-Za-z0-9_-]+)`)
	metaRisk  = regexp.MustCompile("(?i)\\bRisk:\\s*[*_`]*(low|high)\\b")
	created   = regexp.MustCompile(`(?im)^Created:\s*(.+?)\s*$`)

	sectionHeading = regexp.MustCompile(`^##\s+(.+?)\s*$`)
	criterionID    = regexp.MustCompile(`^[A-Z][A-Z0-9]*-\d+$`)
	listItem       = regexp.MustCompile(`^-\s+(\S.*?)\s*$`)
)

// section is one "## Heading" block of the document.
type section struct {
	heading string
	lines   []string
}

// Parse reads a spec.md.
//
// It never fails: a document it cannot make sense of comes back with the
// fields it did find and the problems it did find.
func Parse(text string) *Spec {
	s := &Spec{Risk: "low"}

	if m := specTitle.FindStringSubmatch(text); m != nil {
		s.Title = m[1]
	}
	if m := metaKey.FindStringSubmatch(text); m != nil {
		s.Key = m[1]
	}
	if m := metaRoute.FindStringSubmatch(text); m != nil {
		s.Route = m[1]
	}
	if m := metaRisk.FindStringSubmatch(text); m != nil {
		s.Risk = strings.ToLower(m[1])
	}
	if m := created.FindStringSubmatch(text); m != nil {
		s.Created = m[1]
	}

	seen := map[string]int{}

	for _, sec := range splitSections(text) {
		switch {
		case strings.HasPrefix(sec.heading, "acceptance criteria"):
			s.parseCriteria(sec.lines, seen)
		case strings.HasPrefix(sec.heading, "open questions"):
			s.Questions = parseQuestions(sec.lines)
		case strings.HasPrefix(sec.heading, "invariants"):
			s.Invariants = listItems(sec.lines)
		case strings.HasPrefix(sec.heading, "contracts"):
			s.Contracts = strings.TrimSpace(strings.Join(sec.lines, "\n"))
		}
	}

	for id, count := range seen {
		if count > 1 {
			s.DuplicateIDs = append(s.DuplicateIDs, id)
		}
	}
	return s
}

// splitSections breaks a document into its "## Heading" blocks. The text
// before the first heading is a block with an empty heading.
func splitSections(text string) []section {
	var sections []section
	current := section{}

	for _, line := range strings.Split(text, "\n") {
		if m := sectionHeading.FindStringSubmatch(line); m != nil {
			sections = append(sections, current)
			current = section{heading: strings.ToLower(strings.TrimSpace(m[1]))}
			continue
		}
		current.lines = append(current.lines, line)
	}
	sections = append(sections, current)
	return sections
}

// parseCriteria reads the acceptance criteria table.
//
// The "Not tested, and why:" block sits under the same heading, so it is read
// from the same block of lines.
func (s *Spec) parseCriteria(lines []string, seen map[string]int) {
	notTested := false

	for _, line := range lines {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "not tested") {
			notTested = true
			continue
		}
		if notTested {
			if m := listItem.FindStringSubmatch(line); m != nil {
				s.NotTested = append(s.NotTested, m[1])
			}
			continue
		}

		row := parseCriterionRow(line)
		if row == nil {
			continue
		}
		if !criterionID.MatchString(row.ID) {
			s.InvalidIDs = append(s.InvalidIDs, row.ID)
			continue
		}
		seen[row.ID]++
		if seen[row.ID] == 1 {
			s.Criteria = append(s.Criteria, *row)
		}
	}
}

// parseCriterionRow reads one row of the acceptance criteria table.
//
// The row must start with a pipe and carry an ID cell. Everything else is
// optional, so a half-written table still parses.
func parseCriterionRow(line string) *Criterion {
	text := strings.TrimSpace(line)
	if !strings.HasPrefix(text, "|") {
		return nil
	}
	cells := tableCells(text)
	if len(cells) < 2 {
		return nil
	}
	// The separator row under the header is not a criterion.
	if allSeparator(cells) {
		return nil
	}

	id := cells[0]
	// The ID cell must look like an ID before the row counts as a criterion.
	// A dash is what tells a criterion row from the header row.
	if id == "" || strings.ContainsAny(id, " \t") || !strings.Contains(id, "-") {
		return nil
	}

	c := &Criterion{ID: id}
	if len(cells) > 1 {
		c.Text = cells[1]
	}
	if len(cells) > 2 {
		c.Class = cells[2]
	}
	if len(cells) > 3 {
		c.Failure = cells[3]
	}
	return c
}

// parseQuestions reads the open questions table.
//
// The Decision column is the one whose header cell reads "decision". A row is
// answered when that cell carries a developer answer, which the format writes
// as "<answer> (developer, <date>)". A row with no decision is a question the
// agent must ask rather than assume.
func parseQuestions(lines []string) []Question {
	var questions []Question
	column := -1
	headerSeen := false

	for _, line := range lines {
		text := strings.TrimSpace(line)
		if !strings.HasPrefix(text, "|") {
			// A non-table line ends the table, so a second table gets its own
			// header.
			if text != "" {
				column = -1
				headerSeen = false
			}
			continue
		}

		cells := tableCells(text)
		if len(cells) == 0 {
			continue
		}

		if !headerSeen {
			headerSeen = true
			for i, cell := range cells {
				if strings.ToLower(strings.Trim(cell, "*_` ")) == "decision" {
					column = i
					break
				}
			}
			continue
		}

		if allSeparator(cells) {
			continue
		}

		q := &Question{}
		if len(cells) > 0 {
			q.Question = cells[0]
		}
		if len(cells) > 1 {
			q.Options = cells[1]
		}
		if column >= 0 && column < len(cells) {
			q.Decision = cells[column]
		}
		plain := strings.NewReplacer("*", "", "_", "", "`", "").Replace(q.Decision)
		q.Answered = strings.Contains(strings.ToLower(plain), "(developer")
		questions = append(questions, *q)
	}

	return questions
}

// listItems returns the "- item" lines of a block.
func listItems(lines []string) []string {
	var items []string
	for _, line := range lines {
		if m := listItem.FindStringSubmatch(line); m != nil {
			items = append(items, m[1])
		}
	}
	return items
}

// tableCells splits one Markdown table row on unescaped pipes.
//
// The split is written out rather than done with a regex: craft-workflow uses
// `(?<!\\)\|`, and Go's regexp engine has no lookbehind.
func tableCells(line string) []string {
	text := strings.TrimSpace(line)
	if !strings.HasPrefix(text, "|") {
		return nil
	}
	text = text[1:]
	if strings.HasSuffix(text, "|") && !strings.HasSuffix(text, `\|`) {
		text = text[:len(text)-1]
	}

	var cells []string
	var current strings.Builder
	escaped := false

	for _, r := range text {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			current.WriteRune(r)
			escaped = true
		case r == '|':
			cells = append(cells, strings.TrimSpace(current.String()))
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}
	cells = append(cells, strings.TrimSpace(current.String()))

	for i, cell := range cells {
		cells[i] = strings.ReplaceAll(cell, `\|`, "|")
	}
	return cells
}

// allSeparator reports whether every cell is a table separator.
func allSeparator(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		if strings.Trim(cell, "-: ") != "" {
			return false
		}
	}
	return true
}

// CriterionIDs returns the criterion IDs of the spec, in order.
func CriterionIDs(s *Spec) []string {
	if s == nil {
		return nil
	}
	ids := make([]string, 0, len(s.Criteria))
	for _, c := range s.Criteria {
		ids = append(ids, c.ID)
	}
	return ids
}

// ValidCriterionID reports whether an ID matches the rule: an uppercase
// prefix and a number, e.g. CUI-1 or PAY-12.
func ValidCriterionID(id string) bool { return criterionID.MatchString(id) }

// UnansweredQuestions returns the questions with no developer decision.
//
// The agent must ask these, not assume them. approve refuses a spec that has
// any.
func UnansweredQuestions(s *Spec) []Question {
	if s == nil {
		return nil
	}
	var open []Question
	for _, q := range s.Questions {
		if !q.Answered {
			open = append(open, q)
		}
	}
	return open
}

// Problems lists what is wrong with the spec, in the order a developer should
// fix it.
func (s *Spec) Problems() []string {
	if s == nil {
		return []string{"no spec"}
	}
	var problems []string
	if s.Title == "" {
		problems = append(problems, `the spec has no "# SPEC: <title>" heading`)
	}
	if len(s.Criteria) == 0 {
		problems = append(problems, "the Acceptance criteria table has no criterion rows")
	}
	for _, id := range s.InvalidIDs {
		problems = append(problems, fmt.Sprintf("criterion ID %q does not match the rule ^[A-Z][A-Z0-9]*-\\d+$", id))
	}
	for _, id := range s.DuplicateIDs {
		problems = append(problems, fmt.Sprintf("criterion ID %q appears more than once", id))
	}
	if s.Risk != "low" && s.Risk != "high" {
		problems = append(problems, fmt.Sprintf("Risk is %q, want low or high", s.Risk))
	}
	return problems
}
