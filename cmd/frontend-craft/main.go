// Command frontend-craft is the single binary behind the frontend-craft plugin.
//
// It is the hook, the CLI, and the data source for the board mod — one build,
// one version, no drift (PLAN.md §4).
package main

import (
	"os"

	"github.com/amirtlbyn/frontend-craft/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
