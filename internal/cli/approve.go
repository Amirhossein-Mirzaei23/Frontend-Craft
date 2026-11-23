package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/amirtlbyn/frontend-craft/internal/spec"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// runApprove records the developer's approval of the spec, or of its
// scenarios.
//
// This is the single most important enforcement in the plugin: without it,
// "the agent approved its own spec" and the whole gate is theatre. The
// protect-approval hook refuses the agent running this command (Phase 2), and
// refuses it writing the state file or turning the hooks off.
//
// The approval is bound to the SHA-256 of the file as it is on disk. Change
// the file afterwards and the gate shuts again.
func runApprove(args []string, stdout, stderr io.Writer) int {
	_, rest, scenarios := splitFlag(args, "--scenarios")
	note, rest, _ := splitFlag(rest, "--note")
	cwdFlag, _, _ := splitFlag(rest, "--cwd")

	store, _ := hostStore(cwdFlag)
	name := store.ActiveSpecName()
	if name == "" {
		fmt.Fprintln(stderr, "No active spec to approve.")
		fmt.Fprintln(stderr, "  frontend-craft spec new <slug>")
		return 2
	}

	dir := filepath.Join(store.SpecsDir(), name)

	if scenarios {
		return approveScenarios(store, name, dir, note, stdout, stderr)
	}
	return approveSpec(store, name, dir, note, stdout, stderr)
}

// approveSpec records the approval of spec.md.
func approveSpec(store *state.Store, name, dir, note string, stdout, stderr io.Writer) int {
	specPath := filepath.Join(dir, "spec.md")
	data, err := os.ReadFile(specPath)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft approve: cannot read %s\n", specPath)
		return 2
	}

	parsed := spec.Parse(string(data))

	// A spec with an open question is refused. The agent must ask, not
	// assume, and the answer belongs in the Decision column.
	if questions := spec.UnansweredQuestions(parsed); len(questions) > 0 {
		fmt.Fprintln(stderr, "This spec has open questions. Answer them before approving:")
		fmt.Fprintln(stderr)
		for _, q := range questions {
			fmt.Fprintf(stderr, "  %s\n", q.Question)
			if q.Options != "" {
				fmt.Fprintf(stderr, "    options: %s\n", q.Options)
			}
		}
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Write the developer's answer in the Decision column as")
		fmt.Fprintln(stderr, "\"<answer> (developer, <date>)\". Do not write an assumption.")
		return 1
	}

	if problems := parsed.Problems(); len(problems) > 0 {
		fmt.Fprintln(stderr, "This spec is not ready to approve:")
		for _, problem := range problems {
			fmt.Fprintf(stderr, "  - %s\n", problem)
		}
		return 1
	}

	digest := state.FileDigest(specPath)
	if digest == "" {
		fmt.Fprintf(stderr, "frontend-craft approve: cannot read %s\n", specPath)
		return 1
	}

	if err := store.ApproveSpec(name, digest, note); err != nil {
		fmt.Fprintf(stderr, "frontend-craft approve: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "approved: %s\n", name)
	fmt.Fprintf(stdout, "  file: %s\n", specPath)
	fmt.Fprintf(stdout, "  sha256: %s\n", digest)
	fmt.Fprintf(stdout, "  criteria: %d\n", len(parsed.Criteria))
	fmt.Fprintln(stdout, "\nThe gate is open for source files. Test files wait for the scenarios approval.")

	return 0
}

// approveScenarios records the approval of scenarios.md.
//
// The spec is approved first and the scenarios second. The scenarios approval
// carries the spec digest too: a spec edited after the scenarios were
// approved closes this gate as well, because the scenarios were written
// against that spec.
func approveScenarios(store *state.Store, name, dir, note string, stdout, stderr io.Writer) int {
	specPath := filepath.Join(dir, "spec.md")
	scenariosPath := filepath.Join(dir, "scenarios.md")

	if _, err := os.Stat(scenariosPath); err != nil {
		fmt.Fprintf(stderr, "frontend-craft approve --scenarios: %s does not exist\n", scenariosPath)
		fmt.Fprintln(stderr, "Write the scenarios first, one \"## <criterion ID>\" section per criterion.")
		return 2
	}

	specState, _ := store.SpecStateOf(name)
	if specState != state.SpecApproved {
		fmt.Fprintln(stderr, "The spec is not approved.")
		switch specState {
		case state.SpecNotApproved:
			fmt.Fprintln(stderr, "Approve the spec first: frontend-craft approve")
		case state.SpecStale:
			fmt.Fprintln(stderr, "The spec changed after it was approved. Approve the spec again first.")
		default:
			fmt.Fprintln(stderr, "There is no spec.md to approve.")
		}
		return 1
	}

	scenariosDigest := state.FileDigest(scenariosPath)
	specDigest := state.FileDigest(specPath)
	if scenariosDigest == "" || specDigest == "" {
		fmt.Fprintln(stderr, "frontend-craft approve --scenarios: cannot read the files")
		return 1
	}

	if err := store.ApproveScenarios(name, scenariosDigest, specDigest, note); err != nil {
		fmt.Fprintf(stderr, "frontend-craft approve: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "approved: %s — scenarios\n", name)
	fmt.Fprintf(stdout, "  file: %s\n", scenariosPath)
	fmt.Fprintf(stdout, "  sha256: %s\n", scenariosDigest)
	fmt.Fprintf(stdout, "  spec sha256: %s\n", specDigest)
	fmt.Fprintln(stdout, "\nThe gate is open for test files too.")

	return 0
}
