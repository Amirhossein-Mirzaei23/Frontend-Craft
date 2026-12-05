package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStackFixture(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStackDetectReportsNuxtPrimaryAndVueSecondary(t *testing.T) {
	root := repo(t)
	writeStackFixture(t, root, "package.json", `{"dependencies":{"nuxt":"4","vue":"3","vitest":"3","@nuxt/test-utils":"3"}}`)
	writeStackFixture(t, root, "pnpm-lock.yaml", "lockfileVersion: 9\n")
	writeStackFixture(t, root, "nuxt.config.ts", "export default {}\n")

	stdout, stderr, code := run(t, root, "stack", "detect", "--plugin-root", findPluginRoot("."))
	if code != 0 {
		t.Fatalf("stack detect exited %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "primary   nuxt") || !strings.Contains(stdout, "secondary vue") {
		t.Fatalf("stack detect output = %q", stdout)
	}
}

func TestStackChecksPrintsCommandsAndReasons(t *testing.T) {
	root := repo(t)
	writeStackFixture(t, root, "package.json", `{"dependencies":{"nuxt":"4","vue":"3","vitest":"3","@nuxt/test-utils":"3"}}`)
	writeStackFixture(t, root, "package-lock.json", "{}\n")
	writeStackFixture(t, root, "nuxt.config.ts", "export default {}\n")

	stdout, stderr, code := run(t, root, "stack", "checks", "--plugin-root", findPluginRoot("."))
	if code != 0 {
		t.Fatalf("stack checks exited %d: %s", code, stderr)
	}
	for _, want := range []string{"npm exec vitest run --project nuxt", "npm exec nuxt typecheck", "npm exec nuxt build", "why:"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stack checks output lacks %q: %q", want, stdout)
		}
	}
}

func TestStackDetectsNestedOwnershipAndDepthLimit(t *testing.T) {
	root := repo(t)
	writeStackFixture(t, root, "package.json", `{"dependencies":{"react":"19"}}`)
	writeStackFixture(t, root, "package-lock.json", "{}\n")
	writeStackFixture(t, root, "packages/app/package.json", `{"dependencies":{"next":"16"}}`)
	writeStackFixture(t, root, "packages/app/package-lock.json", "{}\n")
	writeStackFixture(t, root, "packages/app/src/page.tsx", "export default function Page() {}\n")
	writeStackFixture(t, root, "packages/app/too/deep/package.json", `{"dependencies":{"vue":"3"}}`)

	stdout, stderr, code := run(t, root, "stack", "detect", "--plugin-root", findPluginRoot("."))
	if code != 0 {
		t.Fatalf("stack detect exited %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "packages/app:") || !strings.Contains(stdout, "primary   next") {
		t.Fatalf("nested stack output = %q", stdout)
	}
	if strings.Contains(stdout, "too/deep") {
		t.Fatalf("detection exceeded two levels: %q", stdout)
	}
}

func TestStackMissingLockfileLeavesChecksUnresolved(t *testing.T) {
	root := repo(t)
	writeStackFixture(t, root, "package.json", `{"dependencies":{"react":"19","vitest":"3"}}`)
	stdout, stderr, code := run(t, root, "stack", "checks", "--plugin-root", findPluginRoot("."))
	if code != 0 {
		t.Fatalf("stack checks exited %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "unresolved") || !strings.Contains(stdout, "no supported lockfile") {
		t.Fatalf("missing lockfile output = %q", stdout)
	}
}
