package gate

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/shellscan"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// Decision is the outcome of one gate check.
type Decision struct {
	// Deny is true when the write is refused.
	Deny bool `json:"deny"`
	// Reason says why, in words a developer can act on.
	Reason string `json:"reason"`
}

// Allowed reports whether the write may proceed.
func (d Decision) Allowed() bool { return !d.Deny }

// allow is the decision that lets the write through.
var allow = Decision{}

// Gate is the gate of one host repository.
//
// It holds the computed state, the repository root — the paths of write
// targets are relative to it — and the developer's configuration.
type Gate struct {
	// State is the computed gate state.
	State State
	// Root is the repository root.
	Root string
	// Config is the developer's configuration.
	Config *Config
}

// Open computes the gate of a repository.
func Open(store *state.Store, root string) *Gate {
	return &Gate{
		State:  Compute(store),
		Root:   root,
		Config: ReadConfig(root),
	}
}

// CheckWrite decides whether a file may be written.
//
// The path may be absolute or relative to the repository root. A path
// outside the repository is not the gate's business and is allowed.
func (g *Gate) CheckWrite(path string) Decision {
	rel, inside := g.relative(path)
	if !inside {
		return allow
	}

	kind := ClassifyPath(rel)
	switch kind {
	case KindPlugin:
		// The plugin's own namespace: the agent must be able to write the
		// spec. The approval hook guards the state files inside it.
		return allow

	case KindSource:
		if g.State.SourceShut() {
			return requestedPathDecision(Decision{Deny: true, Reason: g.sourceReason(rel)}, g.Root, path, rel)
		}

	case KindTest:
		if g.State.TestShut() {
			return requestedPathDecision(Decision{Deny: true, Reason: g.testReason(rel)}, g.Root, path, rel)
		}
	}

	return allow
}

// CheckBash decides whether a shell command may run.
//
// The rules, in order:
//
//	read-only        allowed
//	allowlisted      allowed
//	write-known      allowed, unless it writes a file whose gate is shut
//	unknown          refused while either gate is shut
//	unreadable       refused while either gate is shut
func (g *Gate) CheckBash(command string) Decision {
	result := shellscan.Scan(command)

	if result.Unparseable {
		if g.State.Shut() {
			return Decision{Deny: true, Reason: g.unreadableReason(command, result.Problem)}
		}
		return allow
	}

	for _, cmd := range result.Commands {
		if cmd.Effect == shellscan.EffectReadOnly {
			continue
		}

		if g.Config.Allows(cmd) {
			continue
		}

		if cmd.Effect == shellscan.EffectUnknown || cmd.TargetsUnknown {
			if g.State.Shut() {
				return Decision{Deny: true, Reason: g.unknownReason(cmd)}
			}
			continue
		}

		for _, target := range cmd.Targets {
			rel, inside := g.relative(target)
			if !inside {
				// A file outside the repository is not a file the gate
				// governs.
				continue
			}

			switch ClassifyPath(rel) {
			case KindSource:
				if g.State.SourceShut() {
					return requestedPathDecision(Decision{Deny: true, Reason: g.sourceReason(rel)}, g.Root, target, rel)
				}
			case KindTest:
				if g.State.TestShut() {
					return requestedPathDecision(Decision{Deny: true, Reason: g.testReason(rel)}, g.Root, target, rel)
				}
			}
		}
	}

	return allow
}

// relative turns a path into a repository-relative path.
//
// The second return value is false when the path is outside the repository.
func (g *Gate) relative(path string) (string, bool) {
	return ResolvePath(g.Root, path)
}

// ResolvePath resolves existing symlink components and the nearest existing
// parent for a new target, then returns a canonical repository-relative path.
// A resolved target outside root is never brought back inside by lexical form.
func ResolvePath(root, target string) (string, bool) {
	if root == "" || target == "" {
		return "", false
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		rootReal = filepath.Clean(rootAbs)
	}
	absolute := target
	if !filepath.IsAbs(absolute) {
		absolute = filepath.Join(rootAbs, absolute)
	}
	absolute = filepath.Clean(absolute)

	candidate := absolute
	var suffix []string
	for {
		resolved, evalErr := filepath.EvalSymlinks(candidate)
		if evalErr == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			absolute = filepath.Clean(resolved)
			break
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			return "", false
		}
		suffix = append(suffix, filepath.Base(candidate))
		candidate = parent
	}

	rel, err := filepath.Rel(rootReal, absolute)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return normalizePath(filepath.ToSlash(rel)), true
}

func requestedPathDecision(decision Decision, root, requested, resolved string) Decision {
	lexical := requested
	if filepath.IsAbs(lexical) {
		if rel, err := filepath.Rel(root, lexical); err == nil {
			lexical = filepath.ToSlash(rel)
		}
	}
	if normalizePath(lexical) != resolved {
		decision.Reason += fmt.Sprintf("\nRequested path: %s", requested)
	}
	return decision
}

// sourceReason explains a refused source file.
func (g *Gate) sourceReason(rel string) string {
	return fmt.Sprintf(
		"The spec gate is shut. %s is a source file, and spec.md is not approved.\n"+
			"The approval is the developer's, not the agent's. Ask the developer to approve the spec:\n"+
			"  frontend-craft approve\n"+
			"Nothing was written.",
		rel)
}

// testReason explains a refused test file.
func (g *Gate) testReason(rel string) string {
	return fmt.Sprintf(
		"The scenarios gate is shut. %s is a test file, and scenarios.md is not approved.\n"+
			"The scenarios are written against the spec, so the spec is approved first and the\n"+
			"scenarios second. Ask the developer to approve them:\n"+
			"  frontend-craft approve --scenarios\n"+
			"Nothing was written.",
		rel)
}

// unknownReason explains a refused command the scanner cannot reason about.
func (g *Gate) unknownReason(cmd shellscan.Command) string {
	return fmt.Sprintf(
		"The spec gate is shut, and %s is not a command the scanner can prove is read-only (%s).\n"+
			"A command that might write is refused while the gate is shut.\n"+
			"The command was refused before it ran; nothing changed.\n"+
			"Restore recipe, if something did change: git restore -- <path>\n"+
			"The gate opens when the developer approves the spec:\n"+
			"  frontend-craft approve\n"+
			"If the command is genuinely safe, allowlist it in %s:\n"+
			"  { \"allow_commands\": [\"%s\"] }",
		cmd.Text, cmd.Reason, filepath.Join(PluginDir, ConfigFile), cmd.Name)
}

// unreadableReason explains a refused command the scanner could not read.
func (g *Gate) unreadableReason(command, problem string) string {
	return fmt.Sprintf(
		"The spec gate is shut, and this command could not be read (%s).\n"+
			"A command the scanner cannot read might be a write, so it is refused while the gate\n"+
			"is shut. The command was refused before it ran; nothing changed.\n"+
			"Rewrite the command so it can be read, or run it yourself in a terminal.",
		problem)
}
