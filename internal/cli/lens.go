package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/spec"
	"github.com/amirtlbyn/frontend-craft/internal/stack"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// runLens dispatches the lens subcommands.
//
// The lens commands answer one question — which lenses does this diff earn? —
// and the answer is the floor the reviewer may not go below.
func runLens(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "frontend-craft lens: missing subcommand")
		fmt.Fprintln(stderr, "  frontend-craft lens floor|list|show <name>")
		return 2
	}

	switch args[0] {
	case "floor":
		return runLensFloor(args[1:], stdout, stderr)
	case "list":
		return runLensList(stdout)
	case "show":
		return runLensShow(args[1:], stdout, stderr)
	}

	fmt.Fprintf(stderr, "frontend-craft lens: unknown subcommand %q\n", args[0])
	return 2
}

// runLensFloor prints the lens floor of the repository.
func runLensFloor(args []string, stdout, stderr io.Writer) int {
	_, rest, wantJSON := splitFlag(args, "--json")
	cwdFlag, _, _ := splitFlag(rest, "--cwd")

	root := stackRepositoryRoot(cwdFlag)
	floor, err := computeLensFloor(root)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft lens floor: %v\n", err)
		return 1
	}

	if wantJSON {
		writeJSONTo(stdout, floor)
		return 0
	}

	fmt.Fprintf(stdout, "lens floor: %s\n", root)
	fmt.Fprintf(stdout, "  base: %s\n", orNone(floor.Base))
	fmt.Fprintf(stdout, "  risk: %s\n", orNone(floor.Risk))
	fmt.Fprintf(stdout, "  pack: %s\n", orNone(floor.PackID))
	fmt.Fprintf(stdout, "  lenses: %s\n", strings.Join(floor.LensNames(), ", "))
	if len(floor.Paths) == 0 {
		fmt.Fprintln(stdout, "  no changed paths")
	}
	for _, path := range floor.Paths {
		fmt.Fprintf(stdout, "  %-10s %-50s %s\n", path.Status, path.Path, strings.Join(lens.Names(path.Lenses), ","))
	}
	for _, issue := range floor.Issues {
		fmt.Fprintf(stdout, "  issue: %s\n", issue)
	}
	return 0
}

// runLensList lists the eight lenses with their ceilings.
func runLensList(stdout io.Writer) int {
	for _, name := range lens.All {
		fmt.Fprintf(stdout, "%-14s ceiling=%-9s %s\n", name, name.Ceiling(), name.Covers())
	}
	return 0
}

// runLensShow prints one lens file.
func runLensShow(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "frontend-craft lens show: a lens name is required")
		return 2
	}

	name, ok := lens.ParseName(args[0])
	if !ok {
		fmt.Fprintf(stderr, "frontend-craft lens show: %q is not a lens\n", args[0])
		fmt.Fprintln(stderr, "  the eight lenses: "+strings.Join(lens.Names(lens.All), ", "))
		return 2
	}

	path := lensFilePath(pluginRoot(""), string(name))
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft lens show: cannot read %s: %v\n", path, err)
		return 1
	}
	fmt.Fprintf(stdout, "--- %s ---\n%s", string(name), data)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		fmt.Fprintln(stdout)
	}
	return 0
}

// lensFilePath is the path of one generic lens file.
func lensFilePath(pluginRootPath, name string) string {
	return filepath.Join(pluginRootPath, "lenses", name+".md")
}

// computeLensFloor computes the lens floor of a repository.
//
// It is the one place the floor is computed, so the CLI and the Stop hook
// always agree on what the diff earns.
func computeLensFloor(root string) (*lens.Floor, error) {
	context, err := computeLensContext(root)
	if err != nil {
		return nil, err
	}
	return context.Floor, nil
}

// lensContext is everything the floor was computed from.
//
// The Stop hook needs the detection result as well: the required checks are
// resolved from the pack that owns the changed paths.
type lensContext struct {
	// Floor is the computed lens floor.
	Floor *lens.Floor
	// Repository is the stack detection result.
	Repository stack.Repository
	// Packs are the loaded packs.
	Packs []stack.Pack
}

// computeLensContext computes the floor and keeps what it was computed from.
func computeLensContext(root string) (*lensContext, error) {
	pluginRootPath := pluginRoot("")
	packs, err := stack.LoadPacks(pluginRootPath)
	if err != nil {
		return nil, err
	}

	repository, err := stack.DetectRepository(root, packs)
	if err != nil {
		return nil, err
	}

	floor, err := lens.Compute(lens.Options{
		RepoRoot:   root,
		Packs:      packs,
		Repository: repository,
		Risk:       activeRisk(root),
		Base:       state.New(root).ReadSession().Base,
	})
	if err != nil {
		return nil, err
	}

	return &lensContext{Floor: floor, Repository: repository, Packs: packs}, nil
}

// activeRisk reads the risk of the active spec.
//
// A repository with no spec has no risk, and a risk that cannot be read is
// not high: the strictest reading of a broken file would block every coder.
func activeRisk(root string) string {
	store := state.New(root)
	name := store.ActiveSpecName()
	if name == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(store.SpecsDir(), name, "spec.md"))
	if err != nil {
		return ""
	}
	return strings.ToLower(spec.Parse(string(data)).Risk)
}

// orNone renders an empty value as a dash.
func orNone(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
