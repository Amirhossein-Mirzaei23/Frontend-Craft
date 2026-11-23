package state

// Violation is one file that changed while the gate was shut.
//
// The record is what the Stop hook reads later: a session that changed a
// source file behind a shut gate may not stop until the file is restored.
type Violation struct {
	// ToolUseID is the tool call the change belongs to.
	ToolUseID string `json:"tool_use_id"`
	// Command is the command that ran.
	Command string `json:"command"`
	// Paths are the files that changed.
	Paths []string `json:"paths"`
	// At is when the change was noticed.
	At string `json:"at"`
}

// ViolationsFile is the state file the violations live in.
//
// It is a file of its own, not a field of session.json: the session's shape
// is craft-workflow's, and the two implementations are compared against one
// fixture (TASKS.md X.7).
const ViolationsFile = "violations.json"

// maxViolations is how many violation records are kept.
const maxViolations = 50

// violationFile is the shape of violations.json.
type violationFile struct {
	Violations []Violation `json:"violations"`
}

// Violations returns every violation record, oldest first.
func (s *Store) Violations() []Violation {
	var file violationFile
	if err := ReadJSON(s.StatePath(ViolationsFile), &file); err != nil {
		return nil
	}
	return file.Violations
}

// AddViolation appends a violation record.
func (s *Store) AddViolation(violation Violation) error {
	file := violationFile{}
	_ = ReadJSON(s.StatePath(ViolationsFile), &file)

	if violation.At == "" {
		violation.At = Now()
	}

	file.Violations = append(file.Violations, violation)
	if len(file.Violations) > maxViolations {
		file.Violations = file.Violations[len(file.Violations)-maxViolations:]
	}
	return WriteJSON(s.StatePath(ViolationsFile), file)
}
