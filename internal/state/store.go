// Package state owns everything the plugin writes into a host repository.
//
// The namespace is .claude/fe/. craft-workflow owns .claude/craft/ and
// .claude/specs/; the two plugins never share a path, so they never fight
// over one active spec (PLAN.md §4.1).
//
// The contract is craft-workflow's, with the namespace changed. A developer
// who knows one plugin knows the other's state files.
//
//	.claude/fe/
//	├── state/
//	│   ├── session.json   {route, session_id, spec, base, checkpoint_command, checks[], started_at}
//	│   ├── approval.json  {approvals: [{kind, spec, sha256, spec_sha256, approved_at, approved_by}]}
//	│   ├── reviews.json   [{session_id, lenses[], findings[], at}]
//	│   ├── findings.json  [{id, lens, severity, status, ...}]
//	│   └── trace.json     the cached criterion-to-test mapping
//	├── specs/
//	│   ├── ACTIVE            one line: the active spec directory name
//	│   └── <YYYY-MM-DD>-<slug>/
//	│       ├── spec.md       WHAT and WHY. Approved once, bound to SHA-256.
//	│       ├── scenarios.md  Given/When/Then per criterion. Approved second.
//	│       ├── design.md     HOW. project route only.
//	│       ├── tasks.md      Sessions, models, the checkpoint.
//	│       └── log.md        Append-only: gates, reviews, spec deltas.
//	├── snapshots/<tool-use-id>.json
//	└── backups/<sha256>
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// The files inside the state directory.
const (
	SessionFile  = "session.json"
	ApprovalFile = "approval.json"
	ReviewsFile  = "reviews.json"
	FindingsFile = "findings.json"
	TraceFile    = "trace.json"
)

// Store owns the .claude/fe/ namespace of one host repository.
type Store struct {
	// Root is the host repository root.
	Root string
}

// New returns a store rooted at a host repository.
func New(root string) *Store { return &Store{Root: root} }

// Dir is the plugin's namespace in the host repository.
func (s *Store) Dir() string { return filepath.Join(s.Root, ".claude", "fe") }

// StateDir holds the JSON state files.
func (s *Store) StateDir() string { return filepath.Join(s.Dir(), "state") }

// SpecsDir holds the spec directories and the ACTIVE pointer.
func (s *Store) SpecsDir() string { return filepath.Join(s.Dir(), "specs") }

// SnapshotsDir holds the pre-tool-call snapshots.
func (s *Store) SnapshotsDir() string { return filepath.Join(s.Dir(), "snapshots") }

// BackupsDir holds the backed-up files, by digest.
func (s *Store) BackupsDir() string { return filepath.Join(s.Dir(), "backups") }

// StatePath is the path of one state file.
func (s *Store) StatePath(name string) string {
	return filepath.Join(s.StateDir(), name)
}

// ActivePath is the file that names the active spec.
func (s *Store) ActivePath() string { return filepath.Join(s.SpecsDir(), "ACTIVE") }

// Now is the timestamp written into the state. It is a variable so a test
// can pin it.
var Now = func() string { return time.Now().UTC().Format(time.RFC3339) }

// Digest returns the SHA-256 of some bytes, hex encoded.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// FileDigest returns the SHA-256 of a file's bytes, or "" when the file
// cannot be read.
func FileDigest(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return Digest(data)
}

// WriteFileAtomic writes a file so a reader never sees half of it.
//
// The write goes to a temporary file in the same directory, is flushed to
// disk, and is then renamed over the target. A hook that dies mid-write must
// not leave a truncated session.json that breaks every later hook.
func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()

	// Any failure past this point must not leave the temporary file behind.
	defer func() {
		if err != nil {
			os.Remove(tmpName)
		}
	}()

	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmpName, mode); err != nil {
		return err
	}
	if err = os.Rename(tmpName, path); err != nil {
		return err
	}

	// Flush the directory entry, so the rename itself survives a crash.
	if handle, err := os.Open(dir); err == nil {
		handle.Sync()
		handle.Close()
	}
	return nil
}

// ReadJSON reads a JSON file into v.
//
// It returns os.ErrNotExist when the file is not there, and the caller
// decides whether that is a problem.
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("%s is empty", path)
	}
	return json.Unmarshal(data, v)
}

// WriteJSON writes a JSON file atomically.
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(data, '\n'), 0o644)
}

// FindHostRoot returns the closest directory at or above start that holds a
// .git entry.
//
// That is where the plugin's state lives. A worktree, a submodule and a
// plain clone all answer the same way.
func FindHostRoot(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		dir = start
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
