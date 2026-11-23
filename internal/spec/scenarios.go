package spec

import (
	"regexp"
	"strings"
)

// Scenarios is a parsed scenarios.md.
//
// The format is craft-workflow's: one "## <criterion ID>" section per
// criterion of spec.md, one "- Given ..., when ..., then ..." line per
// scenario, and a "## Retired" section holding the scenarios of criteria that
// left the spec.
type Scenarios struct {
	// Preamble holds the lines before the first heading.
	Preamble []string
	// Sections holds the body of each "## <ID>" section, keyed by ID.
	Sections map[string][]string
	// Order lists the section IDs in file order.
	Order []string
	// Retired holds the body of each "### <ID>" section under "## Retired".
	Retired map[string][]string
}

// scenarioLine matches one scenario: "- Given ..., when ..., then ...".
var scenarioLine = regexp.MustCompile(`^-\s+(\S.*?)\s*$`)

// ParseScenarios reads a scenarios.md.
//
// It never fails. Body lines are kept as written, so a comment survives a
// draft.
func ParseScenarios(text string) *Scenarios {
	s := &Scenarios{Sections: map[string][]string{}, Retired: map[string][]string{}}

	currentKey := ""
	inRetired := false
	preamble := true

	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "### ") && inRetired {
			currentKey = strings.TrimSpace(line[4:])
			preamble = false
			continue
		}
		if m := sectionHeading.FindStringSubmatch(line); m != nil {
			name := strings.TrimSpace(m[1])
			inRetired = name == "Retired"
			preamble = false
			currentKey = name
			if inRetired {
				s.Retired[""] = nil
			} else {
				if _, seen := s.Sections[name]; !seen {
					s.Order = append(s.Order, name)
				}
				s.Sections[name] = nil
			}
			continue
		}
		if preamble {
			s.Preamble = append(s.Preamble, line)
			continue
		}
		if inRetired {
			s.Retired[currentKey] = append(s.Retired[currentKey], line)
			continue
		}
		if currentKey != "" {
			s.Sections[currentKey] = append(s.Sections[currentKey], line)
		}
	}

	for _, body := range append([][]string{s.Preamble}, s.bodies()...) {
		for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
			body = body[:len(body)-1]
		}
	}
	if len(s.Retired[""]) == 0 {
		delete(s.Retired, "")
	}

	return s
}

// bodies returns every body in the document, for the trailing-blank trim.
func (s *Scenarios) bodies() [][]string {
	var out [][]string
	for _, id := range s.Order {
		out = append(out, s.Sections[id])
	}
	for _, body := range s.Retired {
		out = append(out, body)
	}
	return out
}

// ScenarioLines returns the scenario texts of one section: its "- ..." lines.
func (s *Scenarios) ScenarioLines(id string) []string {
	if s == nil {
		return nil
	}
	var texts []string
	for _, line := range s.Sections[id] {
		if m := scenarioLine.FindStringSubmatch(line); m != nil {
			texts = append(texts, m[1])
		}
	}
	return texts
}

// Covered returns the criterion IDs this scenarios file has a section for.
func (s *Scenarios) Covered() []string {
	if s == nil {
		return nil
	}
	var ids []string
	for _, id := range s.Order {
		if ValidCriterionID(id) {
			ids = append(ids, id)
		}
	}
	return ids
}
