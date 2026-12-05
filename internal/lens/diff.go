package lens

import (
	"fmt"
	"os/exec"
	"strings"
)

// GitRunner runs a git command inside a repository.
//
// It is an interface so a test can hand the floor a repository without git,
// and so an unavailable git is a reported problem rather than a crash.
type GitRunner interface {
	// Run runs git with the given arguments and returns its standard output.
	Run(args ...string) (string, error)
}

// ExecGit runs git in a directory.
type ExecGit struct {
	// Root is the repository the commands run in.
	Root string
}

// Run runs git with the given arguments.
func (g ExecGit) Run(args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = g.Root
	out, err := command.Output()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// The refs the base is looked for, in order.
var baseCandidates = []string{"origin/main", "origin/master", "main", "master"}

// ResolveBase picks the commit the diff is measured against.
//
// The session's own base wins: the session knows what it started from. With
// no base in the session, the merge base with the default branch is used.
// With neither, the base is empty and only the working tree is measured.
func ResolveBase(runner GitRunner, sessionBase string) (string, []string) {
	var issues []string

	if sessionBase != "" {
		if _, err := runner.Run("rev-parse", "--verify", sessionBase+"^{commit}"); err != nil {
			issues = append(issues, "the session base "+sessionBase+" does not resolve to a commit")
		} else {
			return sessionBase, issues
		}
	}

	for _, ref := range baseCandidates {
		out, err := runner.Run("merge-base", "HEAD", ref)
		if err != nil {
			continue
		}
		base := strings.TrimSpace(out)
		if base != "" {
			return base, issues
		}
	}

	return "", issues
}

// CollectChanges returns every changed path of the repository.
//
// Three sets are collected, because a diff that only looks at the working
// tree misses half of the work:
//
//	committed   the commits after the base
//	modified    the working tree against HEAD, deletions included
//	untracked   the files git does not know about yet
//
// The last one is the important one: a file the agent wrote and never
// committed is exactly the file that gets forgotten, and it earns the same
// lenses as a committed one.
func CollectChanges(runner GitRunner, base string) ([]PathChange, []string, error) {
	var issues []string
	var changes []PathChange

	if base != "" {
		out, err := runner.Run("diff", "--name-status", base+"..HEAD")
		if err != nil {
			issues = append(issues, "cannot read the commits after "+base+": "+err.Error())
		} else {
			changes = append(changes, parseNameStatus(out, Committed)...)
		}
	}

	out, err := runner.Run("diff", "--name-status", "HEAD")
	if err != nil {
		issues = append(issues, "cannot read the working tree: "+err.Error())
	} else {
		changes = append(changes, parseNameStatus(out, Modified)...)
	}

	out, err = runner.Run("ls-files", "--others", "--exclude-standard")
	if err != nil {
		issues = append(issues, "cannot read the untracked files: "+err.Error())
	} else {
		for _, path := range splitLines(out) {
			changes = append(changes, PathChange{Path: path, Status: Untracked})
		}
	}

	return changes, issues, nil
}

// parseNameStatus reads the output of `git diff --name-status`.
//
// The status letters are git's: M modified, A added, D deleted, R renamed,
// C copied, T the type changed. Everything that is not a deletion is a
// modification, because a lens does not care how the change arrived.
func parseNameStatus(output string, status Status) []PathChange {
	var changes []PathChange

	for _, line := range splitLines(output) {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}

		code := strings.TrimSpace(fields[0])
		path := fields[len(fields)-1]

		switch {
		case strings.HasPrefix(code, "D"):
			changes = append(changes, PathChange{Path: path, Status: Deleted})
		case strings.HasPrefix(code, "R"), strings.HasPrefix(code, "C"):
			// A rename or a copy: the new path is what the reviewer reads.
			changes = append(changes, PathChange{Path: path, Status: status})
		default:
			changes = append(changes, PathChange{Path: path, Status: status})
		}
	}

	return changes
}

// splitLines splits git's output into non-empty lines.
func splitLines(output string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}
