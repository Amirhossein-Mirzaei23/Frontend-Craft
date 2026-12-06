package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGeneratedMirrorStalenessIsDetected(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "skills", "craft"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "skills", "craft", "SKILL.md"), []byte("source\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runSync([]string{"--root", root}, discardWriter{}, discardWriter{}); code != 0 {
		t.Fatal(code)
	}
	if checks := checkGeneratedMirrors(root); len(checks) != 1 || checks[0].Status != StatusPass {
		t.Fatalf("fresh mirror not accepted: %#v", checks)
	}
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if checks := checkGeneratedMirrors(root); len(checks) != 1 || checks[0].Status != StatusFail {
		t.Fatalf("stale mirror not rejected: %#v", checks)
	}
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }
