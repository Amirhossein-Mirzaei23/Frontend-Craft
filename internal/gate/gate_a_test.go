package gate

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/stack"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

func TestTierForGroup(t *testing.T) {
	cases := map[string]string{"tests": TierRequired, "build": TierConditional, "e2e": TierDeep, "Lighthouse-CI": TierDeep, "bundle-analysis": TierDeep}
	for group, want := range cases {
		if got := TierForGroup(group); got != want {
			t.Errorf("TierForGroup(%q) = %q, want %q", group, got, want)
		}
	}
}

func TestReadConfigMissingValidAndMalformed(t *testing.T) {
	root := t.TempDir()
	if config := ReadConfig(root); !config.Valid || len(config.RequiredChecks) != 0 {
		t.Fatalf("missing config = %#v", config)
	}
	path := filepath.Join(root, ".claude", "fe", ConfigFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"required_checks":["build"],"deep_checks":["e2e"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	config := ReadConfig(root)
	if !config.Valid || len(config.RequiredChecks) != 1 || len(config.DeepChecks) != 1 {
		t.Fatalf("valid config = %#v", config)
	}
	if got := requiredChecks(root, stack.Repository{}, nil, config); len(got) != 1 || got[0].Group != "build" || got[0].Tier != TierConditional {
		t.Fatalf("override checks = %#v", got)
	}
	if err := os.WriteFile(path, []byte(`{broken`), 0o644); err != nil {
		t.Fatal(err)
	}
	if config := ReadConfig(root); config.Valid {
		t.Fatal("malformed config was treated as valid")
	}
}

func TestEvaluateGateARejectsInvalidConfigEvidence(t *testing.T) {
	result := EvaluateGateA(state.Session{}, "spec", state.TraceSnapshot{Spec: "spec"}, true, []RequiredCheck{{Group: "configuration", Reason: "malformed config", Tier: TierRequired}}, time.Time{})
	if result.OK {
		t.Fatal("invalid configuration evidence opened Gate A")
	}
}

func TestRouteAndAPIPathsRequireBuild(t *testing.T) {
	for _, group := range []string{"routes", "api"} {
		floor := &lens.Floor{Paths: []lens.PathChange{{Path: "src/changed.tsx", Groups: []string{group}}}}
		if !touchesServerCode(floor) {
			t.Errorf("%s path did not require build", group)
		}
	}
	for _, group := range []string{"components", "styles", "hooks", "state"} {
		floor := &lens.Floor{Paths: []lens.PathChange{{Path: "src/changed.tsx", Groups: []string{group}}}}
		if touchesServerCode(floor) {
			t.Errorf("%s path incorrectly required build", group)
		}
	}
}

func TestExpiredCheckBeforeAfterAndSameCodeRerun(t *testing.T) {
	changed := time.Date(2026, 1, 1, 0, 0, 2, 0, time.UTC)
	if !expired("2026-01-01T00:00:00Z", changed) {
		t.Fatal("check before code change was not expired")
	}
	if expired("2026-01-01T00:00:03Z", changed) {
		t.Fatal("check after code change was expired")
	}
	if expired("2026-01-01T00:00:02Z", changed) {
		t.Fatal("same-code rerun was expired")
	}
}
