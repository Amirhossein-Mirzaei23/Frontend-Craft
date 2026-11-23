package spec

import (
	"regexp"
	"strconv"
	"strings"
)

// Task is one line of a session block: a checkbox and the action it names.
type Task struct {
	// Text is the whole line after the checkbox.
	Text string `json:"text"`
	// ID is the criterion the task serves, when it names one.
	ID string `json:"id"`
	// Done is true when the checkbox is ticked.
	Done bool `json:"done"`
}

// Session is one "## Session N" block of tasks.md.
type Session struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Covers []string
	Model  string `json:"model"`
	Tasks  []Task `json:"tasks"`
}

// Tasks is a parsed tasks.md: the live state of a spec.
type Tasks struct {
	Title      string    `json:"title"`
	Spec       string    `json:"spec"`
	Key        string    `json:"key"`
	Route      string    `json:"route"`
	State      string    `json:"state"`
	Checkpoint string    `json:"checkpoint"`
	Sessions   []Session `json:"sessions"`
}

var (
	sessionHeading = regexp.MustCompile(`(?i)^##\s+Session\s+(\d+)\b(.*)$`)
	tasksTitle     = regexp.MustCompile(`(?m)^#\s+TASKS:\s*(.+?)\s*$`)
	tasksMeta      = regexp.MustCompile(`(?im)^Spec:\s*(.+?)\s*$`)
	tasksKey       = regexp.MustCompile(`(?im)^.*\bKey:\s*([A-Za-z0-9_-]+)`)
	tasksRoute     = regexp.MustCompile(`(?im)^.*\bRoute:\s*([A-Za-z0-9_-]+)`)
	tasksState     = regexp.MustCompile(`(?im)^.*\bState:\s*([A-Za-z0-9_-]+)`)
	checkpointLine = regexp.MustCompile(`(?im)^Checkpoint:\s*` + "`?" + `([^` + "`" + `\n]*)` + "`?")
	modelLine      = regexp.MustCompile(`(?im)^\s*Model:\s*(\S.*?)\s*$`)
	taskLine       = regexp.MustCompile(`^\s*- \[( |x|X)\]\s+(.*)$`)
)

// ParseTasks reads a tasks.md.
//
// It never fails. A session with no Model: line maps to an empty model, which
// is how the agent-gate hook learns it must not guess one.
func ParseTasks(text string) *Tasks {
	t := &Tasks{}

	if m := tasksTitle.FindStringSubmatch(text); m != nil {
		t.Title = m[1]
	}
	if m := tasksMeta.FindStringSubmatch(text); m != nil {
		t.Spec = m[1]
	}
	if m := tasksKey.FindStringSubmatch(text); m != nil {
		t.Key = m[1]
	}
	if m := tasksRoute.FindStringSubmatch(text); m != nil {
		t.Route = m[1]
	}
	if m := tasksState.FindStringSubmatch(text); m != nil {
		t.State = m[1]
	}
	if m := checkpointLine.FindStringSubmatch(text); m != nil {
		t.Checkpoint = strings.TrimSpace(m[1])
	}

	for _, line := range strings.Split(text, "\n") {
		if m := sessionHeading.FindStringSubmatch(line); m != nil {
			number := 0
			for _, r := range m[1] {
				if r >= '0' && r <= '9' {
					number = number*10 + int(r-'0')
					break
				}
			}
			t.Sessions = append(t.Sessions, Session{Number: number, Title: strings.TrimSpace(m[2]), State: "pending"})
		}
	}

	for i := range t.Sessions {
		session := &t.Sessions[i]
		for _, line := range blockOf(text, session.Number) {
			if m := modelLine.FindStringSubmatch(line); m != nil && session.Model == "" {
				if !strings.HasPrefix(m[1], "<") {
					session.Model = m[1]
				}
			}
			if covers := coversOf(line); covers != "" && session.Covers == nil {
				session.Covers = criterionIDsIn(covers)
			}
			if m := taskLine.FindStringSubmatch(line); m != nil {
				body := m[2]
				session.Tasks = append(session.Tasks, Task{
					Text: body,
					ID:   firstCriterionID(body),
					Done: m[1] != " ",
				})
			}
		}
	}

	return t
}

// blockOf returns the lines of one "## Session N" block.
func blockOf(text string, number int) []string {
	var block []string
	inside := false

	for _, line := range strings.Split(text, "\n") {
		if m := sessionHeading.FindStringSubmatch(line); m != nil {
			inside = m[1] == strconv.Itoa(number)
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inside = false
			continue
		}
		if inside {
			block = append(block, line)
		}
	}
	return block
}

// coversOf returns the criteria a "Covers:" line names.
//
// The line reads "State: pending · Covers: HCP-1, HCP-2", so the marker is
// looked for anywhere in the line, not only at its start.
func coversOf(line string) string {
	lower := strings.ToLower(line)
	index := strings.Index(lower, "covers:")
	if index < 0 {
		return ""
	}
	return strings.TrimSpace(line[index+len("covers:"):])
}

// criterionIDsIn returns the criterion IDs named in a line of text.
func criterionIDsIn(text string) []string {
	return findCriterionIDs(text)
}

// firstCriterionID returns the first criterion ID named in a line, or "".
func firstCriterionID(text string) string {
	ids := findCriterionIDs(text)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}
