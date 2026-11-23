package shellscan

import (
	"strings"
	"testing"
)

// effectOf returns the strongest effect of a command line.
func effectOf(t *testing.T, command string) Effect {
	t.Helper()
	result := Scan(command)
	if result.Unparseable {
		t.Fatalf("the command %q was not readable: %s", command, result.Problem)
	}
	return result.Effect()
}

// commandOf returns the first simple command of a command line.
func commandOf(t *testing.T, command string) Command {
	t.Helper()
	result := Scan(command)
	if result.Unparseable {
		t.Fatalf("the command %q was not readable: %s", command, result.Problem)
	}
	if len(result.Commands) == 0 {
		t.Fatalf("the command %q has no simple command", command)
	}
	return result.Commands[0]
}

// TestReadOnlyCommandsAreReadOnly is the no-false-deny direction: the
// commands a developer runs every day must not look like writes.
//
// "npm test must not be blocked" is the plan's own example (PLAN.md §6.4).
func TestReadOnlyCommandsAreReadOnly(t *testing.T) {
	cases := []struct {
		command string
		why     string
	}{
		{"ls -la", "listing"},
		{"cat package.json", "reading a file"},
		{"head -20 README.md", "reading a file"},
		{"grep -rn TODO src", "searching"},
		{"rg 'useState' app", "searching"},
		{"find . -name '*.vue' -not -path './node_modules/*'", "finding files"},
		{"git status", "the state of the tree"},
		{"git diff --stat", "a diff"},
		{"git log --oneline -5", "the history"},
		{"git show HEAD:package.json", "a blob"},
		{"git branch", "the branches"},
		{"git stash list", "the stashes"},
		{"npm test", "the plan's own example"},
		{"npm run test", "a test script"},
		{"npm run lint", "a lint script"},
		{"npm run typecheck", "a type check"},
		{"npm ls --depth=0", "the dependency tree"},
		{"pnpm test", "a test script"},
		{"yarn test", "a test script"},
		{"bun test", "a test script"},
		{"vitest run", "a test runner"},
		{"jest", "a test runner"},
		{"eslint src", "a linter"},
		{"prettier --check .", "a formatter that only checks"},
		{"tsc --noEmit", "a type check that emits nothing"},
		{"echo hello", "printing"},
		{"pwd", "the working directory"},
		{"node -e \"console.log(1)\"", "code that does not write"},
		{"python -c \"print(1)\"", "code that does not write"},
		{"bash -c \"echo hi\"", "code that does not write"},
	}

	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			if got := effectOf(t, c.command); got != EffectReadOnly {
				t.Errorf("%s: the effect is %s, want read-only", c.command, got)
			}
		})
	}
}

// TestWriteCommandsAreWrites is the no-false-allow direction: every command
// on the write-known list must be found, with the files it writes.
func TestWriteCommandsAreWrites(t *testing.T) {
	cases := []struct {
		command string
		targets []string
	}{
		{"rm src/a.ts", []string{"src/a.ts"}},
		{"rm -rf src", []string{"src"}},
		{"rm -rf src/ components/", []string{"src/", "components/"}},
		{"tee out.log", []string{"out.log"}},
		{"tee -a out.log", []string{"out.log"}},
		{"touch a.txt", []string{"a.txt"}},
		{"mv old.ts new.ts", []string{"new.ts"}},
		{"cp old.ts new.ts", []string{"new.ts"}},
		{"cp a.ts b.ts c.ts", []string{"c.ts"}},
		{"ln -s a.ts b.ts", []string{"b.ts"}},
		{"truncate -s 100 data.txt", []string{"data.txt"}},
		{"install -m 644 a.js out.js", []string{"out.js"}},
		{"dd if=in.bin of=out.bin", []string{"out.bin"}},
		{"sed -i 's/a/b/' src/a.ts", []string{"src/a.ts"}},
		{"sed -i.bak 's/a/b/' src/a.ts", []string{"src/a.ts"}},
		{"perl -i -pe 's/a/b/' src/a.ts", []string{"src/a.ts"}},
		{"patch src/a.ts", []string{"src/a.ts"}},
		{"git checkout -- src/a.ts", []string{"src/a.ts"}},
		{"git checkout src/a.ts", []string{"src/a.ts"}},
		{"git restore src/a.ts", []string{"src/a.ts"}},
		{"cat x > y", []string{"y"}},
		{"cat x >> y", []string{"y"}},
		{"cmd 2> err.log", []string{"err.log"}},
		{"cmd &> out.log", []string{"out.log"}},
	}

	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			result := Scan(c.command)
			if result.Unparseable {
				t.Fatalf("the command was not readable: %s", result.Problem)
			}
			if got := result.Effect(); got != EffectWriteKnown {
				t.Errorf("the effect is %s, want write-known", got)
			}
			cmd := commandOf(t, c.command)
			if len(cmd.Targets) != len(c.targets) {
				t.Fatalf("the targets are %v, want %v", cmd.Targets, c.targets)
			}
			for i, want := range c.targets {
				if cmd.Targets[i] != want {
					t.Errorf("target %d is %q, want %q", i, cmd.Targets[i], want)
				}
			}
		})
	}
}

// TestUnknownCommandsAreUnknown covers the third class: a command the
// scanner cannot reason about is unknown, and unknown is denied while the
// gate is shut.
func TestUnknownCommandsAreUnknown(t *testing.T) {
	cases := []string{
		"npm install",
		"npm run build",
		"make",
		"docker build .",
		"curl https://example.com",
		"python scripts/build.py",
		"node build.js",
		"tsc",                // a compiler that emits writes next to the sources
		"eslint --fix src",   // a linter that rewrites the source it lints
		"prettier --write .", // a formatter that rewrites the files it formats
		"npm exec vite",
	}

	for _, command := range cases {
		t.Run(command, func(t *testing.T) {
			if got := effectOf(t, command); got != EffectUnknown {
				t.Errorf("the effect is %s, want unknown", got)
			}
		})
	}
}

// TestUnparseableCommandsAreReported covers the deliberate exception: a
// command the scanner cannot read is denied while the gate is shut, because
// it might be a write.
func TestUnparseableCommandsAreReported(t *testing.T) {
	cases := []string{
		"rm 'unclosed",
		`echo "unclosed`,
		"echo $(rm x",
		"echo `unclosed",
		"cat <<EOF\nnever ends",
	}

	for _, command := range cases {
		t.Run(command, func(t *testing.T) {
			result := Scan(command)
			if !result.Unparseable {
				t.Errorf("the command was read as %v, want unreadable", result.Commands)
			}
			if result.Problem == "" {
				t.Error("the problem is empty; the deny message needs it")
			}
		})
	}
}

// TestSubstitutionsAreNotInvisible checks that the scanner reads inside a
// substitution: "rm $(echo src)" writes, because the substitution runs rm.
func TestSubstitutionsAreNotInvisible(t *testing.T) {
	result := Scan("echo $(rm src/a.ts)")
	if result.Unparseable {
		t.Fatalf("the command was not readable: %s", result.Problem)
	}
	if got := result.Effect(); got != EffectWriteKnown {
		t.Errorf("the effect is %s, want write-known", got)
	}

	found := false
	for _, cmd := range result.Commands {
		for _, target := range cmd.Targets {
			if target == "src/a.ts" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("the target src/a.ts was not found in %v", result.Commands)
	}
}

// TestHereDocumentBodyIsData checks that the body of a here-document is not
// read as commands.
func TestHereDocumentBodyIsData(t *testing.T) {
	command := "cat <<EOF\nrm src/a.ts\nls src\nEOF"

	result := Scan(command)
	if result.Unparseable {
		t.Fatalf("the command was not readable: %s", result.Problem)
	}
	if got := result.Effect(); got != EffectReadOnly {
		t.Errorf("the effect is %s, want read-only: a here-document's body is data", got)
	}
	if len(result.Commands) != 1 {
		t.Errorf("the command line holds %d simple commands, want 1", len(result.Commands))
	}
}

// TestSeparatorsSplitCommands checks the separators the plan names.
func TestSeparatorsSplitCommands(t *testing.T) {
	cases := []struct {
		command string
		want    int
	}{
		{"ls; rm a", 2},
		{"ls && rm a", 2},
		{"ls || rm a", 2},
		{"ls | rm a", 2},
		{"ls\nrm a", 2},
		{"ls & rm a", 2},
		{"ls", 1},
	}

	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			result := Scan(c.command)
			if result.Unparseable {
				t.Fatalf("the command was not readable: %s", result.Problem)
			}
			if len(result.Commands) != c.want {
				t.Errorf("the command line holds %d simple commands, want %d",
					len(result.Commands), c.want)
			}
		})
	}
}

// TestQuotingIsRespected checks that quotes change what a command is.
func TestQuotingIsRespected(t *testing.T) {
	cases := []struct {
		command string
		want    string
	}{
		{"rm 'src/a b.ts'", "src/a b.ts"},
		{`rm "src/a b.ts"`, "src/a b.ts"},
		{`rm src/a\ b.ts`, "src/a b.ts"},
		{"rm 'src/a b.ts'", "src/a b.ts"},
	}

	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			cmd := commandOf(t, c.command)
			if len(cmd.Targets) != 1 || cmd.Targets[0] != c.want {
				t.Errorf("the targets are %v, want [%s]", cmd.Targets, c.want)
			}
		})
	}
}

// TestAssignmentsAreNotCommands checks that a VAR=value prefix is a
// variable, not a command, and that the command behind it is still read.
func TestAssignmentsAreNotCommands(t *testing.T) {
	result := Scan("NODE_ENV=production npm test")
	if result.Unparseable {
		t.Fatalf("the command was not readable: %s", result.Problem)
	}
	if len(result.Commands) != 1 {
		t.Fatalf("the command line holds %d simple commands, want 1", len(result.Commands))
	}
	cmd := result.Commands[0]
	if cmd.Name != "npm" {
		t.Errorf("the command is %q, want npm", cmd.Name)
	}
	if len(cmd.Assignments) != 1 || !strings.HasPrefix(cmd.Assignments[0], "NODE_ENV=") {
		t.Errorf("the assignments are %v, want one NODE_ENV assignment", cmd.Assignments)
	}
	if cmd.Effect != EffectReadOnly {
		t.Errorf("the effect is %s, want read-only", cmd.Effect)
	}
}

// TestInterpreterWriteForms checks the interpreter rule: an interpreter is
// read-only only when its code carries no write form.
func TestInterpreterWriteForms(t *testing.T) {
	cases := []struct {
		command string
		want    Effect
	}{
		{"node -e \"console.log(1)\"", EffectReadOnly},
		{"node -e \"require('fs')\"", EffectReadOnly},
		{"node -e \"fs.writeFileSync('src/a.ts', 'x')\"", EffectUnknown},
		{"node -e \"fs.appendFileSync('src/a.ts', 'x')\"", EffectUnknown},
		{"python -c \"open('src/a.ts','w')\"", EffectUnknown},
		{"python -c \"import shutil; shutil.copy('a','b')\"", EffectUnknown},
		{"bash -c \"rm src/a.ts\"", EffectUnknown},
		{"bash -c \"cat x > y\"", EffectUnknown},
	}

	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			if got := effectOf(t, c.command); got != c.want {
				t.Errorf("the effect is %s, want %s", got, c.want)
			}
		})
	}
}

// TestDescriptorDuplicationIsNotAWrite checks that "2>&1" is not a write:
// it names no file.
func TestDescriptorDuplicationIsNotAWrite(t *testing.T) {
	if got := effectOf(t, "cat x 2>&1"); got != EffectReadOnly {
		t.Errorf("the effect is %s, want read-only", got)
	}
}

// TestRedirectWithReadCommandIsAWrite checks that the redirection decides,
// not the command: "cat x > y" writes y.
func TestRedirectWithReadCommandIsAWrite(t *testing.T) {
	cmd := commandOf(t, "cat x > y")
	if cmd.Effect != EffectWriteKnown {
		t.Errorf("the effect is %s, want write-known", cmd.Effect)
	}
	if len(cmd.Targets) != 1 || cmd.Targets[0] != "y" {
		t.Errorf("the targets are %v, want [y]", cmd.Targets)
	}
}

// TestGitFormsAreSeparated checks that git's read-only and writing forms do
// not fall into one bucket.
func TestGitFormsAreSeparated(t *testing.T) {
	readOnly := []string{
		"git status",
		"git log",
		"git diff",
		"git show",
		"git add src/a.ts",
		"git commit -m 'wip'",
		"git push",
		"git fetch",
		"git config user.name dev",
	}
	for _, command := range readOnly {
		t.Run(command, func(t *testing.T) {
			if got := effectOf(t, command); got != EffectReadOnly {
				t.Errorf("the effect is %s, want read-only", got)
			}
		})
	}

	writes := []string{
		"git checkout -- src/a.ts",
		"git restore src/a.ts",
		"git checkout .",
		"git clean -fd",
		"git stash",
		"git stash pop",
		"git merge feature",
		"git reset --hard HEAD~1",
	}
	for _, command := range writes {
		t.Run(command, func(t *testing.T) {
			if got := effectOf(t, command); got != EffectWriteKnown {
				t.Errorf("the effect is %s, want write-known", got)
			}
		})
	}
}

// TestGitWithoutPathsHasUnknownTargets checks that a git command that writes
// the whole tree says so: the gate cannot rule it out.
func TestGitWithoutPathsHasUnknownTargets(t *testing.T) {
	for _, command := range []string{"git checkout .", "git apply p.patch", "git clean -fd"} {
		t.Run(command, func(t *testing.T) {
			cmd := commandOf(t, command)
			if !cmd.TargetsUnknown {
				t.Errorf("the targets are known (%v), want unknown", cmd.Targets)
			}
		})
	}
}

// TestContainsWriteForm covers the blunt check the interpreter rule turns on.
func TestContainsWriteForm(t *testing.T) {
	writes := []string{
		"fs.writeFileSync('a', 'b')",
		"fs.appendFileSync('a', 'b')",
		"open('a', 'w')",
		"Path('a').write_text('b')",
		"rm -rf src",
		"cat x > y",
		"sed -i 's/a/b/' f",
	}
	for _, code := range writes {
		if !ContainsWriteForm(code) {
			t.Errorf("%q was not seen as a write", code)
		}
	}

	reads := []string{
		"console.log(1)",
		"print('hello')",
		"require('fs').readFileSync('a')",
	}
	for _, code := range reads {
		if ContainsWriteForm(code) {
			t.Errorf("%q was seen as a write", code)
		}
	}
}
