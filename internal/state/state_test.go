package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newStore returns a store in a temporary host repository.
func newStore(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := New(root)
	if err := store.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	return store
}

// writeSpec writes a spec.md into the store's spec directory.
func writeSpec(t *testing.T, store *Store, name, content string) string {
	t.Helper()
	dir := filepath.Join(store.SpecsDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWriteFileAtomicLeavesNoTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.json")

	if err := WriteFileAtomic(path, []byte("{}"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "session.json" {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("the directory holds %v, want only session.json", names)
	}
}

func TestWriteFileAtomicOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")

	if err := WriteFileAtomic(path, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte(`{"a":2}`), 0o644); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"a":2}` {
		t.Errorf("the file holds %q", string(data))
	}
}

func TestDigestIsStable(t *testing.T) {
	first := Digest([]byte("frontend-craft"))
	second := Digest([]byte("frontend-craft"))

	if first != second {
		t.Error("the same bytes must digest the same")
	}
	if first == Digest([]byte("frontend-craf")) {
		t.Error("different bytes must digest differently")
	}
	if len(first) != 64 {
		t.Errorf("a SHA-256 hex digest is 64 characters, got %d", len(first))
	}
}

func TestSpecStateGoesApprovedThenStale(t *testing.T) {
	store := newStore(t)
	path := writeSpec(t, store, "2026-11-23-health", "# SPEC: Health\n")

	state, detail := store.SpecStateOf("2026-11-23-health")
	if state != SpecNotApproved {
		t.Errorf("a spec with no approval is %q", state)
	}
	if detail.SHA256 == "" {
		t.Error("the digest was not reported")
	}

	digest := FileDigest(path)
	if err := store.ApproveSpec("2026-11-23-health", digest, ""); err != nil {
		t.Fatalf("ApproveSpec: %v", err)
	}

	state, detail = store.SpecStateOf("2026-11-23-health")
	if state != SpecApproved {
		t.Errorf("the approved spec is %q", state)
	}
	if detail.ApprovedAt == "" {
		t.Error("the approval time was not recorded")
	}

	// Change the spec after the approval: the gate must shut again.
	if err := os.WriteFile(path, []byte("# SPEC: Health\n\nmore\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	state, _ = store.SpecStateOf("2026-11-23-health")
	if state != SpecStale {
		t.Errorf("a changed spec is %q, want stale", state)
	}
}

func TestScenariosApprovalCarriesTheSpecDigest(t *testing.T) {
	store := newStore(t)
	name := "2026-11-23-health"
	specPath := writeSpec(t, store, name, "# SPEC: Health\n")
	scenariosPath := filepath.Join(store.SpecsDir(), name, "scenarios.md")
	if err := os.WriteFile(scenariosPath, []byte("## HCP-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	specDigest := FileDigest(specPath)
	scenariosDigest := FileDigest(scenariosPath)

	if err := store.ApproveScenarios(name, scenariosDigest, specDigest, ""); err != nil {
		t.Fatalf("ApproveScenarios: %v", err)
	}

	state, _ := store.ScenariosStateOf(name)
	if state != SpecApproved {
		t.Errorf("the approved scenarios are %q", state)
	}

	// A spec edit closes the scenarios gate too: the scenarios were written
	// against that spec.
	if err := os.WriteFile(specPath, []byte("# SPEC: Health\n\nchanged\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	state, _ = store.ScenariosStateOf(name)
	if state != SpecStale {
		t.Errorf("the scenarios are %q after a spec edit, want stale", state)
	}
}

func TestApprovalRecordsAreTheDevelopers(t *testing.T) {
	store := newStore(t)
	writeSpec(t, store, "spec", "# SPEC: X\n")

	if err := store.ApproveSpec("spec", "abc", ""); err != nil {
		t.Fatal(err)
	}

	approvals := store.Approvals()
	if len(approvals) != 1 {
		t.Fatalf("got %d approvals, want 1", len(approvals))
	}
	if approvals[0].ApprovedBy != "developer" {
		t.Errorf("the approval was made by %q, want developer", approvals[0].ApprovedBy)
	}
	if approvals[0].Kind != KindSpec {
		t.Errorf("the kind is %q", approvals[0].Kind)
	}
	if approvals[0].SpecSHA256 != "abc" {
		t.Errorf("the spec digest is %q", approvals[0].SpecSHA256)
	}
}

func TestActiveSpecRefusesAPathThatClimbsOut(t *testing.T) {
	store := newStore(t)

	for _, name := range []string{"../escape", "sub/dir", "..", "."} {
		if err := store.SetActiveSpec(name); err == nil {
			t.Errorf("%q should be refused", name)
		}
	}

	if err := store.SetActiveSpec("2026-11-23-health"); err != nil {
		t.Fatal(err)
	}
	if store.ActiveSpecName() != "2026-11-23-health" {
		t.Errorf("the active spec is %q", store.ActiveSpecName())
	}
}

func TestTheNamespaceIsClaudeFe(t *testing.T) {
	store := newStore(t)

	if !strings.Contains(store.Dir(), filepath.Join(".claude", "fe")) {
		t.Errorf("the namespace is %q", store.Dir())
	}
	if !strings.Contains(store.SpecsDir(), filepath.Join(".claude", "fe", "specs")) {
		t.Errorf("the specs directory is %q", store.SpecsDir())
	}
}

func TestFindHostRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}

	found := FindHostRoot(deep)
	if found != root {
		t.Errorf("the host root is %q, want %q", found, root)
	}
}

func TestRecordCheck(t *testing.T) {
	store := newStore(t)

	if err := store.RecordCheck("npm test", 0, "tests"); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordCheck("npm run typecheck", 1, "types"); err != nil {
		t.Fatal(err)
	}

	session := store.ReadSession()
	if len(session.Checks) != 2 {
		t.Fatalf("got %d recorded checks, want 2", len(session.Checks))
	}
	if session.Checks[1].ExitCode != 1 {
		t.Errorf("the failed check recorded exit %d", session.Checks[1].ExitCode)
	}
	if session.Checks[0].At == "" {
		t.Error("the check was not timestamped")
	}
}

func TestBackupAndRestore(t *testing.T) {
	store := newStore(t)
	path := filepath.Join(t.TempDir(), "component.tsx")
	original := []byte("export const Button = () => null\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}

	backup, err := store.Backup(path)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	if err := os.WriteFile(path, []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.RestoreBackup(Digest(original), path); err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}

	restored, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != string(original) {
		t.Errorf("the restored file holds %q", string(restored))
	}
	if _, err := os.Stat(backup); err != nil {
		t.Errorf("the backup is missing: %v", err)
	}
}

func TestSlug(t *testing.T) {
	tests := map[string]string{
		"Add a health check page":  "add-a-health-check-page",
		"  spaced  out  ":          "spaced-out",
		"UPPER CASE":               "upper-case",
		"punctuation! everywhere?": "punctuation-everywhere",
	}

	for input, want := range tests {
		if got := Slug(input); got != want {
			t.Errorf("Slug(%q) is %q, want %q", input, got, want)
		}
	}
}

// TestSnapshotPathCannotClimbOut checks that a tool-use id cannot write the
// snapshot outside the snapshots directory.
func TestSnapshotPathCannotClimbOut(t *testing.T) {
	store := newStore(t)

	path := store.SnapshotPath("../../etc/passwd")
	if !strings.HasPrefix(path, store.SnapshotsDir()+string(os.PathSeparator)) {
		t.Errorf("the snapshot path is %q, want it under %q", path, store.SnapshotsDir())
	}
	if strings.Contains(path, "..") {
		t.Errorf("the snapshot path holds a climb: %q", path)
	}
}

func TestSpawnRequiresSuccessfulCompletion(t *testing.T) {
	store := newStore(t)
	if err := store.AddSpawn(Spawn{ID: "call-1", Agent: AgentReviewer, SessionID: "session-1"}); err != nil {
		t.Fatal(err)
	}
	if got := store.Spawns()[0].Completed; got {
		t.Fatal("pre-tool admission must not be completed")
	}
	matched, err := store.CompleteSpawn("call-1", "session-1", "result-1", "", "")
	if err != nil || matched {
		t.Fatalf("completion without receipts matched=%v err=%v", matched, err)
	}
	matched, err = store.CompleteSpawn("call-1", "session-1", "result-1", "transcript-hash", "content-hash")
	if err != nil || !matched {
		t.Fatalf("CompleteSpawn matched=%v err=%v", matched, err)
	}
	spawn := store.Spawns()[0]
	if !spawn.Completed || spawn.ResultID != "result-1" || spawn.TranscriptSHA256 != "transcript-hash" || spawn.ReviewContentSHA256 != "content-hash" || spawn.CompletedAt == "" {
		t.Fatalf("spawn completion not recorded: %+v", spawn)
	}
}

func TestCurrentWorkDigestChangesWithTrackedContent(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "file.ts")
	if err := os.WriteFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := CurrentWorkDigest(root, "")
	if err := os.WriteFile(path, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if after := CurrentWorkDigest(root, ""); after == before {
		t.Fatal("work digest did not change after source mutation")
	}
}
