package state

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Session is the live state of one unit of work.
type Session struct {
	// Route is quick, task or project.
	Route string `json:"route"`
	// SessionID identifies the session.
	SessionID string `json:"session_id"`
	// Spec is the spec directory the session works on.
	Spec string `json:"spec"`
	// Base is the commit the work is measured against.
	Base string `json:"base"`
	// CheckpointCommand is the one command that proves the work.
	CheckpointCommand string `json:"checkpoint_command"`
	// Checks are the recorded check runs.
	Checks []Check `json:"checks"`
	// StartedAt is when the session began.
	StartedAt string `json:"started_at"`
}

// Check is one recorded check run.
//
// A recorded check expires when the code changes after it ran. A green check
// from before the last edit is not evidence.
type Check struct {
	// Command is the command that ran.
	Command string `json:"command"`
	// ExitCode is what it returned.
	ExitCode int `json:"exit_code"`
	// Label names the check, e.g. "trace" or "tests".
	Label string `json:"label"`
	// Tier is required, conditional, or deep. Older state may omit it.
	Tier string `json:"tier,omitempty"`
	// At is when it ran.
	At string `json:"at"`
}

// ReadSession returns the current session.
//
// A missing session file is not an error: it is an empty session.
func (s *Store) ReadSession() Session {
	var session Session
	if err := ReadJSON(s.StatePath(SessionFile), &session); err != nil {
		return Session{}
	}
	return session
}

// WriteSession writes the session state.
func (s *Store) WriteSession(session Session) error {
	return WriteJSON(s.StatePath(SessionFile), session)
}

// RecordCheck appends a check run to the session.
//
// It is how Gate A learns that a check ran: the recorded exit code, not the
// agent's word, is the evidence.
func (s *Store) RecordCheck(command string, exitCode int, label string) error {
	return s.RecordCheckTier(command, exitCode, label, "")
}

// RecordCheckTier records a check while preserving the original recorder API.
func (s *Store) RecordCheckTier(command string, exitCode int, label, tier string) error {
	session := s.ReadSession()
	session.Checks = append(session.Checks, Check{
		Command:  command,
		ExitCode: exitCode,
		Label:    label,
		Tier:     tier,
		At:       Now(),
	})
	return s.WriteSession(session)
}

// CurrentSessionID returns the session id, or "".
func (s *Store) CurrentSessionID() string {
	return s.ReadSession().SessionID
}

// CurrentWorkDigest returns a stable identity for the repository work that a
// review covers. It includes changed paths from the session base, the index,
// the worktree and untracked files, plus the bytes currently on disk.
func CurrentWorkDigest(root, base string) string {
	paths := map[string]bool{}
	gitWorked := false
	collect := func(args ...string) {
		command := exec.Command("git", args...)
		command.Dir = root
		output, err := command.Output()
		if err != nil {
			return
		}
		gitWorked = true
		for _, raw := range bytes.Split(output, []byte{0}) {
			path := filepath.ToSlash(strings.TrimSpace(string(raw)))
			if path == "" || path == ".claude/fe" || strings.HasPrefix(path, ".claude/fe/") {
				continue
			}
			paths[path] = true
		}
	}
	if base != "" {
		collect("diff", "--name-only", "-z", base+"..HEAD")
	}
	collect("diff", "--name-only", "-z", "HEAD")
	collect("ls-files", "--others", "--exclude-standard", "-z")
	if !gitWorked {
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if entry.IsDir() {
				if entry.Name() == ".git" || entry.Name() == ".claude" {
					return filepath.SkipDir
				}
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr == nil {
				paths[filepath.ToSlash(rel)] = true
			}
			return nil
		})
	}

	names := make([]string, 0, len(paths))
	for path := range paths {
		names = append(names, path)
	}
	sort.Strings(names)
	var digestInput strings.Builder
	for _, path := range names {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		digest := "<deleted>"
		if err == nil {
			digest = Digest(data)
		}
		digestInput.WriteString(path)
		digestInput.WriteByte(0)
		digestInput.WriteString(digest)
		digestInput.WriteByte(0)
	}
	return Digest([]byte(digestInput.String()))
}

// Backup stores a file's contents under its digest, and returns the path.
//
// The backup is how a file changed while the gate was shut gets restored.
func (s *Store) Backup(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	digest := Digest(data)
	target := filepath.Join(s.BackupsDir(), digest)
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	if err := WriteFileAtomic(target, data, 0o644); err != nil {
		return "", err
	}
	return target, nil
}

// RestoreBackup writes a backed-up file back to its path.
func (s *Store) RestoreBackup(digest, path string) error {
	data, err := os.ReadFile(filepath.Join(s.BackupsDir(), digest))
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, data, 0o644)
}

// SnapshotPath is the path of the snapshot of one tool call.
//
// The tool-use id comes from the payload, so it is sanitised before it
// becomes a file name: an id that climbs out of the snapshots directory
// would write the plugin's state anywhere on the disk.
func (s *Store) SnapshotPath(toolUseID string) string {
	return filepath.Join(s.SnapshotsDir(), safeName(toolUseID)+".json")
}

// safeName turns an arbitrary identifier into a file name.
//
// Everything outside the letters, the digits, the dash and the underscore
// becomes an underscore, and an empty name becomes "unknown".
func safeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// WriteSnapshot stores the snapshot of a tool call.
//
// The snapshot is what gate-bash-after diffs the repository against, to
// notice a file that changed while the gate was shut.
func (s *Store) WriteSnapshot(toolUseID string, data []byte) error {
	return WriteFileAtomic(s.SnapshotPath(toolUseID), data, 0o644)
}

// ReadSnapshot reads a snapshot. A missing snapshot is not an error.
func (s *Store) ReadSnapshot(toolUseID string) ([]byte, error) {
	data, err := os.ReadFile(s.SnapshotPath(toolUseID))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// TraceSnapshot is the cached criterion-to-test mapping.
type TraceSnapshot struct {
	Spec      string              `json:"spec"`
	Scope     string              `json:"scope"`
	At        string              `json:"at"`
	Criteria  map[string][]string `json:"criteria"`
	Missing   []string            `json:"missing"`
	MoreThan1 []string            `json:"more_than_one"`
	Orphans   []string            `json:"orphans"`
}

// WriteTrace caches the trace.
func (s *Store) WriteTrace(snapshot TraceSnapshot) error {
	return WriteJSON(s.StatePath(TraceFile), snapshot)
}

// ReadTrace reads the cached trace. A missing trace is not an error.
func (s *Store) ReadTrace() (TraceSnapshot, bool) {
	var snapshot TraceSnapshot
	if err := ReadJSON(s.StatePath(TraceFile), &snapshot); err != nil {
		return TraceSnapshot{}, false
	}
	return snapshot, true
}

// EnsureDirs creates the plugin's directories.
func (s *Store) EnsureDirs() error {
	for _, dir := range []string{s.StateDir(), s.SpecsDir(), s.SnapshotsDir(), s.BackupsDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Slug turns a title into a directory-safe name.
func Slug(title string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteRune('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}
