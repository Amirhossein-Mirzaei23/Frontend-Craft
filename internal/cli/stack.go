package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/stack"
)

func runStack(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "frontend-craft stack: missing subcommand")
		fmt.Fprintln(stderr, "  frontend-craft stack detect|checks|skills|paths|lens")
		return 2
	}
	cwdFlag, rest, _ := splitFlag(args[1:], "--cwd")
	pluginFlag, rest, _ := splitFlag(rest, "--plugin-root")
	if len(rest) > 0 {
		fmt.Fprintf(stderr, "frontend-craft stack %s: unexpected argument %q\n", args[0], rest[0])
		return 2
	}
	root := stackRepositoryRoot(cwdFlag)
	pluginRootPath := pluginRoot(pluginFlag)
	packs, err := stack.LoadPacks(pluginRootPath)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft stack: %v\n", err)
		return 1
	}
	repository, err := stack.DetectRepository(root, packs)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft stack: %v\n", err)
		return 1
	}
	if len(repository.Issues) > 0 {
		for _, issue := range repository.Issues {
			fmt.Fprintf(stderr, "frontend-craft stack: warning: %s: %s\n", issue.Directory, issue.Message)
		}
	}

	switch args[0] {
	case "detect":
		return printStackDetect(repository, stdout)
	case "checks":
		return printStackChecks(repository, stdout)
	case "skills":
		return printStackSkills(repository, stdout)
	case "paths":
		return printStackPaths(repository, stdout)
	case "lens":
		return printStackLenses(repository, stdout)
	default:
		fmt.Fprintf(stderr, "frontend-craft stack: unknown subcommand %q\n", args[0])
		return 2
	}
}

func stackRepositoryRoot(cwdFlag string) string {
	if cwdFlag == "" {
		cwdFlag, _ = os.Getwd()
	}
	root := findHostRoot(cwdFlag)
	if root == "" {
		return absPath(cwdFlag)
	}
	return root
}
func findHostRoot(start string) string {
	dir := absPath(start)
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

func printStackDetect(repository stack.Repository, stdout io.Writer) int {
	fmt.Fprintf(stdout, "repository: %s\n", repository.Root)
	if len(repository.Directories) == 0 {
		fmt.Fprintln(stdout, "no stack detected in the repository root or two levels below")
		return 0
	}
	for _, detection := range repository.Directories {
		fmt.Fprintf(stdout, "%s:\n", detection.Relative)
		for index, match := range detection.Matches {
			role := "secondary"
			if index == 0 {
				role = "primary"
			}
			fmt.Fprintf(stdout, "  %-9s %-10s priority=%d (%s)\n", role, match.PackID, match.Priority, strings.Join(match.Evidence, ", "))
		}
	}
	return 0
}

func printStackChecks(repository stack.Repository, stdout io.Writer) int {
	if len(repository.Directories) == 0 {
		fmt.Fprintln(stdout, "no stack detected; checks are unresolved")
		return 0
	}
	for _, detection := range repository.Directories {
		fmt.Fprintf(stdout, "%s (%s):\n", detection.Relative, detection.Matches[0].PackID)
		for _, check := range stack.ResolveChecks(repository.Root, detection) {
			if check.Resolved {
				fmt.Fprintf(stdout, "  %-7s %s\n", check.Group+":", check.Command)
			} else {
				fmt.Fprintf(stdout, "  %-7s unresolved\n", check.Group+":")
			}
			fmt.Fprintf(stdout, "    why: %s\n", check.Reason)
		}
	}
	return 0
}

func printStackSkills(repository stack.Repository, stdout io.Writer) int {
	for _, detection := range repository.Directories {
		pack := detection.Matches[0].Pack
		fmt.Fprintf(stdout, "%s (%s):\n", detection.Relative, pack.ID)
		for _, skill := range pack.Skills {
			fmt.Fprintf(stdout, "  %s\n", skill)
		}
	}
	return 0
}

func printStackPaths(repository stack.Repository, stdout io.Writer) int {
	if len(repository.Directories) == 0 {
		fmt.Fprintln(stdout, "no stack detected; paths have no owner")
		return 0
	}
	for _, detection := range repository.Directories {
		pack := detection.Matches[0].Pack
		fmt.Fprintf(stdout, "%s (%s):\n", detection.Relative, pack.ID)
		keys := make([]string, 0, len(pack.Paths))
		for key := range pack.Paths {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			for _, value := range pack.Paths[key] {
				fmt.Fprintf(stdout, "  %-12s %s\n", key+":", value)
			}
		}
	}
	return 0
}

func printStackLenses(repository stack.Repository, stdout io.Writer) int {
	seen := map[string]bool{}
	for _, detection := range repository.Directories {
		pack := detection.Matches[0].Pack
		if seen[pack.ID] {
			continue
		}
		seen[pack.ID] = true
		data, err := os.ReadFile(pack.LensPath)
		if err != nil {
			fmt.Fprintf(stdout, "%s: unable to read %s: %v\n", pack.ID, pack.Lenses, err)
			continue
		}
		fmt.Fprintf(stdout, "--- %s (%s) ---\n%s", pack.ID, pack.Lenses, data)
		if len(data) == 0 || data[len(data)-1] != '\n' {
			fmt.Fprintln(stdout)
		}
	}
	return 0
}
