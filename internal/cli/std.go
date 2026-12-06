package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/standards"
)

func runStd(args []string, stdout, stderr io.Writer) int {
	cwdFlag, rest, _ := splitFlag(args, "--cwd")
	pluginFlag, rest, _ := splitFlag(rest, "--plugin-root")
	if len(rest) > 1 {
		fmt.Fprintf(stderr, "frontend-craft std: unexpected argument %q\n", rest[1])
		return 2
	}

	repositoryRoot := stackRepositoryRoot(cwdFlag)
	pluginRootPath := pluginRoot(pluginFlag)
	effective, err := standards.Resolve(pluginRootPath, repositoryRoot)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft std: %v\n", err)
		return 1
	}
	if len(rest) == 0 {
		for _, standard := range effective {
			layer := standard.Layer
			if standard.HumanOwned {
				layer += ", human-owned"
			}
			fmt.Fprintf(stdout, "%s\t%s\n", standard.Name, layer)
		}
		return 0
	}

	name := strings.TrimSuffix(strings.TrimSuffix(rest[0], ".ai.md"), ".human.md")
	for _, standard := range effective {
		if standard.Name == name {
			_, _ = io.WriteString(stdout, standard.Content)
			return 0
		}
	}
	fmt.Fprintf(stderr, "frontend-craft std: unknown standard %q\n", rest[0])
	return 1
}
