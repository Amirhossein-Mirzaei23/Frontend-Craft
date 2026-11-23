package state

import (
	"os"
	"path/filepath"
	"strings"
)

// Approval is one approval the developer gave.
//
// The approval is bound to a SHA-256. Change the file after the approval and
// the gate shuts again: the approval covered the bytes that were on disk, not
// the idea behind them.
type Approval struct {
	// SessionID is the session that owned the approval. Null covers whichever
	// session is active.
	SessionID string `json:"session_id"`
	// Kind is "spec" or "scenarios".
	Kind string `json:"kind"`
	// Spec is the spec directory name the approval covers.
	Spec string `json:"spec"`
	// SHA256 is the digest of the approved file: spec.md, or scenarios.md.
	SHA256 string `json:"sha256"`
	// SpecSHA256 is the digest of spec.md at the time of the approval. For a
	// spec approval it equals SHA256. For a scenarios approval it is what
	// makes a later spec edit close the scenarios gate too.
	SpecSHA256 string `json:"spec_sha256"`
	// ApprovedAt is when the developer approved it.
	ApprovedAt string `json:"approved_at"`
	// ApprovedBy is always "developer". Only a human approves; the agent
	// cannot, and the protect-approval hook refuses it trying.
	ApprovedBy string `json:"approved_by"`
	// Note is anything the developer said with the approval.
	Note string `json:"note,omitempty"`
}

// The approval kinds.
const (
	KindSpec      = "spec"
	KindScenarios = "scenarios"
)

// maxApprovals is how many approval records are kept. The oldest fall off
// the end; the newest is the one that counts.
const maxApprovals = 50

// approvalFile is the shape of approval.json.
//
// The same shape craft-workflow writes, so the two implementations can be
// compared against one fixture (TASKS.md X.7).
type approvalFile struct {
	Approvals []Approval `json:"approvals"`
}

// Approvals returns every approval record, oldest first.
func (s *Store) Approvals() []Approval {
	var file approvalFile
	if err := ReadJSON(s.StatePath(ApprovalFile), &file); err != nil {
		return nil
	}
	return file.Approvals
}

// AddApproval appends an approval record.
func (s *Store) AddApproval(approval Approval) error {
	file := approvalFile{}
	_ = ReadJSON(s.StatePath(ApprovalFile), &file)

	if approval.ApprovedAt == "" {
		approval.ApprovedAt = Now()
	}
	if approval.ApprovedBy == "" {
		approval.ApprovedBy = "developer"
	}

	file.Approvals = append(file.Approvals, approval)
	if len(file.Approvals) > maxApprovals {
		file.Approvals = file.Approvals[len(file.Approvals)-maxApprovals:]
	}
	return WriteJSON(s.StatePath(ApprovalFile), file)
}

// SpecApprovals returns the spec approvals of one spec directory, oldest
// first.
func (s *Store) SpecApprovals(specName string) []Approval {
	var found []Approval
	for _, approval := range s.Approvals() {
		if approval.Kind == KindSpec && approval.Spec == specName {
			found = append(found, approval)
		}
	}
	return found
}

// ScenariosApprovals returns the scenarios approvals of one spec directory,
// oldest first.
func (s *Store) ScenariosApprovals(specName string) []Approval {
	var found []Approval
	for _, approval := range s.Approvals() {
		if approval.Kind == KindScenarios && approval.Spec == specName {
			found = append(found, approval)
		}
	}
	return found
}

// ApproveSpec records that the developer approved spec.md at this digest.
func (s *Store) ApproveSpec(specName, digest, note string) error {
	return s.AddApproval(Approval{
		Kind:       KindSpec,
		Spec:       specName,
		SHA256:     digest,
		SpecSHA256: digest,
		Note:       note,
	})
}

// ApproveScenarios records that the developer approved scenarios.md.
//
// The spec digest travels with it: a spec edited after the scenarios approval
// closes the scenarios gate as well, because the scenarios were written
// against that spec.
func (s *Store) ApproveScenarios(specName, scenariosDigest, specDigest, note string) error {
	return s.AddApproval(Approval{
		Kind:       KindScenarios,
		Spec:       specName,
		SHA256:     scenariosDigest,
		SpecSHA256: specDigest,
		Note:       note,
	})
}

// SpecState is the approval state of a spec.
type SpecState string

// The four states a spec can be in.
const (
	// SpecNone means there is no active spec, or its spec.md is missing.
	SpecNone SpecState = "none"
	// SpecNotApproved means spec.md exists and no approval names it.
	SpecNotApproved SpecState = "not approved"
	// SpecStale means the latest approval covers a different digest than
	// spec.md has now.
	SpecStale SpecState = "stale"
	// SpecApproved means the latest approval covers spec.md exactly as it is
	// on disk.
	SpecApproved SpecState = "approved"
)

// SpecDetail describes why a spec is in its state.
type SpecDetail struct {
	Spec           string `json:"spec"`
	Path           string `json:"path"`
	SHA256         string `json:"sha256"`
	ApprovedSHA256 string `json:"approved_sha256"`
	ApprovedAt     string `json:"approved_at"`
}

// SpecStateOf returns the approval state of a spec directory, and the detail
// behind it.
//
// It never fails. A spec that cannot be read is "none".
func (s *Store) SpecStateOf(specName string) (SpecState, SpecDetail) {
	detail := SpecDetail{Spec: specName}
	if specName == "" {
		return SpecNone, detail
	}

	specPath := filepath.Join(s.SpecsDir(), specName, "spec.md")
	detail.Path = specPath

	if st, err := os.Stat(specPath); err != nil || st.IsDir() {
		return SpecNone, detail
	}

	digest := FileDigest(specPath)
	detail.SHA256 = digest

	approvals := s.SpecApprovals(specName)
	if len(approvals) == 0 {
		return SpecNotApproved, detail
	}

	latest := approvals[len(approvals)-1]
	detail.ApprovedSHA256 = latest.SHA256
	detail.ApprovedAt = latest.ApprovedAt

	if digest != "" && latest.SHA256 == digest {
		return SpecApproved, detail
	}
	return SpecStale, detail
}

// ScenariosStateOf returns the approval state of the scenarios of a spec.
//
// The scenarios approval covers two files: scenarios.md and the spec.md it
// was written against. A change to either closes the gate.
func (s *Store) ScenariosStateOf(specName string) (SpecState, SpecDetail) {
	detail := SpecDetail{Spec: specName}
	if specName == "" {
		return SpecNone, detail
	}

	dir := filepath.Join(s.SpecsDir(), specName)
	scenariosPath := filepath.Join(dir, "scenarios.md")
	specPath := filepath.Join(dir, "spec.md")
	detail.Path = scenariosPath

	if st, err := os.Stat(scenariosPath); err != nil || st.IsDir() {
		return SpecNone, detail
	}

	digest := FileDigest(scenariosPath)
	specDigest := FileDigest(specPath)
	detail.SHA256 = digest
	detail.ApprovedSHA256 = specDigest

	approvals := s.ScenariosApprovals(specName)
	if len(approvals) == 0 {
		return SpecNotApproved, detail
	}

	latest := approvals[len(approvals)-1]
	detail.ApprovedAt = latest.ApprovedAt

	if digest != "" && latest.SHA256 == digest && latest.SpecSHA256 == specDigest {
		return SpecApproved, detail
	}
	return SpecStale, detail
}

// ActiveSpecName returns the spec directory named by the ACTIVE file, or "".
//
// A name is one directory, never a path that could climb out.
func (s *Store) ActiveSpecName() string {
	data, err := os.ReadFile(s.ActivePath())
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		return ""
	}
	name := strings.TrimSpace(lines[0])
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return ""
	}
	return name
}

// SetActiveSpec points ACTIVE at a spec directory.
func (s *Store) SetActiveSpec(name string) error {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(s.SpecsDir(), 0o755); err != nil {
		return err
	}
	return WriteFileAtomic(s.ActivePath(), []byte(name+"\n"), 0o644)
}

// ActiveSpecDir returns the active spec's directory, or "".
func (s *Store) ActiveSpecDir() string {
	name := s.ActiveSpecName()
	if name == "" {
		return ""
	}
	dir := filepath.Join(s.SpecsDir(), name)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	return dir
}
