package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/amirtlbyn/frontend-craft/internal/ui"
)

// runUIState is intentionally read-only: the board is a view of persisted
// evidence, not another workflow command that can alter it.
func runUIState(args []string, stdout, stderr io.Writer) int {
	cwd, rest, _ := splitFlag(args, "--cwd")
	root, rest, _ := splitFlag(rest, "--root")
	if len(rest) != 0 {
		fmt.Fprintf(stderr, "frontend-craft ui-state: unexpected argument %q\n", rest[0])
		return 2
	}
	if root == "" {
		_, root = hostStore(cwd)
	}
	model, err := ui.Build(root, pluginRoot(""))
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft ui-state: %v\n", err)
		return 1
	}
	data, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft ui-state: %v\n", err)
		return 1
	}
	_, err = fmt.Fprintln(stdout, string(data))
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft ui-state: %v\n", err)
		return 1
	}
	return 0
}
