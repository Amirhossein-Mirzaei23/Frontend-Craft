package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/spec"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// runSpec dispatches the spec subcommands.
func runSpec(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "frontend-craft spec: missing subcommand")
		return 2
	}

	switch args[0] {
	case "new":
		return runSpecNew(args[1:], stdout, stderr)
	case "status":
		return runSpecStatus(args[1:], stdout, stderr)
	case "trace":
		return runSpecTrace(args[1:], stdout, stderr)
	case "lenses", "close":
		fmt.Fprintf(stderr, "frontend-craft spec %s: not implemented yet (Phase 4)\n", args[0])
		return 2
	}

	fmt.Fprintf(stderr, "frontend-craft spec: unknown subcommand %q\n", args[0])
	return 2
}

// hostStore returns the state store of the host repository.
//
// The host repository is the closest directory at or above the working
// directory that holds a .git entry.
func hostStore(cwdFlag string) (*state.Store, string) {
	start := cwdFlag
	if start == "" {
		cwd, err := os.Getwd()
		if err != nil {
			cwd = "."
		}
		start = cwd
	}
	root := state.FindHostRoot(start)
	if root == "" {
		root = absPath(start)
	}
	return state.New(root), root
}

// runSpecNew creates a spec directory and points ACTIVE at it.
func runSpecNew(args []string, stdout, stderr io.Writer) int {
	title, rest, _ := splitFlag(args, "--title")
	route, rest, _ := splitFlag(rest, "--route")
	risk, rest, _ := splitFlag(rest, "--risk")
	key, rest, _ := splitFlag(rest, "--key")
	checkpoint, rest, _ := splitFlag(rest, "--checkpoint")
	cwdFlag, rest, _ := splitFlag(rest, "--cwd")

	if len(rest) == 0 {
		fmt.Fprintln(stderr, "frontend-craft spec new: a slug is required")
		fmt.Fprintln(stderr, "  frontend-craft spec new add-a-health-check-page --title \"Add a health check page\"")
		return 2
	}
	slug := state.Slug(rest[0])
	if slug == "" {
		fmt.Fprintf(stderr, "frontend-craft spec new: %q is not a usable slug\n", rest[0])
		return 2
	}

	if title == "" {
		title = strings.ReplaceAll(slug, "-", " ")
	}
	if route == "" {
		route = "task"
	}
	if risk == "" {
		risk = "low"
	}
	if key == "" {
		key = defaultKey(slug)
	}
	if checkpoint == "" {
		checkpoint = "<the real test command>"
	}

	store, root := hostStore(cwdFlag)
	if err := store.EnsureDirs(); err != nil {
		fmt.Fprintf(stderr, "frontend-craft spec new: %v\n", err)
		return 1
	}

	date := time.Now().Format("2006-01-02")
	name := date + "-" + slug
	dir := filepath.Join(store.SpecsDir(), name)
	if _, err := os.Stat(dir); err == nil {
		fmt.Fprintf(stderr, "frontend-craft spec new: %s already exists\n", name)
		return 1
	}

	data := templateData{
		Title:      title,
		Key:        key,
		Route:      route,
		Risk:       risk,
		Date:       date,
		Checkpoint: checkpoint,
	}

	for _, file := range []struct {
		name    string
		content string
	}{
		{"spec.md", "spec.md"},
		{"scenarios.md", "scenarios.md"},
		{"tasks.md", "tasks.md"},
		{"log.md", "log.md"},
	} {
		text, err := renderTemplate(file.content, data)
		if err != nil {
			fmt.Fprintf(stderr, "frontend-craft spec new: %v\n", err)
			return 1
		}
		if err := state.WriteFileAtomic(filepath.Join(dir, file.name), []byte(text), 0o644); err != nil {
			fmt.Fprintf(stderr, "frontend-craft spec new: %v\n", err)
			return 1
		}
	}

	if err := store.SetActiveSpec(name); err != nil {
		fmt.Fprintf(stderr, "frontend-craft spec new: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "spec: %s\n", name)
	fmt.Fprintf(stdout, "  path: %s\n", dir)
	fmt.Fprintf(stdout, "  key: %s · route: %s · risk: %s\n", key, route, risk)
	fmt.Fprintf(stdout, "\nnext: write the spec, then have the developer approve it.\n")
	fmt.Fprintf(stdout, "  frontend-craft spec status\n")
	fmt.Fprintf(stdout, "  frontend-craft approve\n")
	fmt.Fprintf(stdout, "\nthe repository is %s\n", root)

	return 0
}

// defaultKey derives a criterion prefix from a slug.
//
// The prefix is what a criterion ID starts with: a slug of "add-a-health-check-page"
// gives "AHP". The developer can override it with --key.
func defaultKey(slug string) string {
	letters := ""
	for _, r := range strings.ToUpper(slug) {
		if r >= 'A' && r <= 'Z' {
			letters += string(r)
		}
		if len(letters) == 3 {
			break
		}
	}
	if letters == "" {
		return "CRIT"
	}
	return letters
}

// runSpecStatus reports where the active spec stands.
func runSpecStatus(args []string, stdout, stderr io.Writer) int {
	_, _, wantJSON := splitFlag(args, "--json")
	cwdFlag, _, _ := splitFlag(args, "--cwd")

	store, _ := hostStore(cwdFlag)
	name := store.ActiveSpecName()
	if name == "" {
		if wantJSON {
			writeJSONTo(stdout, map[string]any{"spec": "", "state": string(state.SpecNone)})
		} else {
			fmt.Fprintln(stdout, "No active spec.")
			fmt.Fprintln(stdout, "  frontend-craft spec new <slug>")
		}
		return 0
	}

	specState, detail := store.SpecStateOf(name)
	scenariosState, scenariosDetail := store.ScenariosStateOf(name)

	parsed := readSpec(store, name)
	session := store.ReadSession()

	if wantJSON {
		writeJSONTo(stdout, map[string]any{
			"spec":            name,
			"state":           string(specState),
			"detail":          detail,
			"scenarios":       string(scenariosState),
			"scenario_detail": scenariosDetail,
			"criteria":        spec.CriterionIDs(parsed),
			"questions":       openQuestions(parsed),
			"session":         session,
		})
		return 0
	}

	fmt.Fprintf(stdout, "spec: %s\n", name)
	fmt.Fprintf(stdout, "  state: %s\n", specState)
	if specState == state.SpecStale {
		fmt.Fprintf(stdout, "    the spec changed after it was approved (%s → %s)\n",
			short(detail.ApprovedSHA256), short(detail.SHA256))
		fmt.Fprintln(stdout, "    the gate is shut until the developer approves it again")
	}
	fmt.Fprintf(stdout, "  scenarios: %s\n", scenariosState)
	if parsed != nil {
		fmt.Fprintf(stdout, "  criteria: %d\n", len(parsed.Criteria))
		questions := spec.UnansweredQuestions(parsed)
		if len(questions) > 0 {
			fmt.Fprintf(stdout, "  open questions: %d\n", len(questions))
			for _, q := range questions {
				fmt.Fprintf(stdout, "    - %s\n", q.Question)
			}
		}
		fmt.Fprintf(stdout, "  risk: %s · route: %s\n", parsed.Risk, parsed.Route)
	}
	if session.Route != "" {
		fmt.Fprintf(stdout, "  session: %s · %d checks recorded\n", session.Route, len(session.Checks))
	}

	return 0
}

// openQuestions returns the unanswered questions of a spec, for the status
// report.
func openQuestions(s *spec.Spec) []string {
	var questions []string
	for _, q := range spec.UnansweredQuestions(s) {
		questions = append(questions, q.Question)
	}
	return questions
}

// readSpec reads the active spec's spec.md and parses it.
func readSpec(store *state.Store, name string) *spec.Spec {
	dir := filepath.Join(store.SpecsDir(), name)
	data, err := os.ReadFile(filepath.Join(dir, "spec.md"))
	if err != nil {
		return nil
	}
	return spec.Parse(string(data))
}

// runSpecTrace maps every criterion to the test that names it.
func runSpecTrace(args []string, stdout, stderr io.Writer) int {
	_, rest, wantJSON := splitFlag(args, "--json")
	session, rest, _ := splitFlag(rest, "--session")
	cwdFlag, _, _ := splitFlag(rest, "--cwd")

	store, root := hostStore(cwdFlag)
	name := store.ActiveSpecName()
	if name == "" {
		fmt.Fprintln(stderr, "No active spec. Nothing to trace.")
		return 2
	}

	parsed := readSpec(store, name)
	if parsed == nil {
		fmt.Fprintln(stderr, "The active spec has no spec.md. Nothing to trace.")
		return 2
	}

	ids := spec.CriterionIDs(parsed)
	if len(ids) == 0 {
		fmt.Fprintln(stderr, "spec.md defines no criterion IDs. Rows of the Acceptance criteria table")
		fmt.Fprintln(stderr, "must start with an ID such as | CUI-1 |.")
		return 2
	}

	scope := "all criteria"
	if session != "" {
		covered := sessionCovers(store, name, session, ids)
		if len(covered) == 0 {
			fmt.Fprintf(stderr, "tasks.md has no \"## Session %s\" block with a \"Covers:\" line that names ", session)
			fmt.Fprintln(stderr, "criteria of this spec.")
			return 2
		}
		ids = covered
		scope = "session " + session
	}

	files, err := spec.FindTestFiles(root)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft spec trace: %v\n", err)
		return 1
	}

	trace := spec.TraceCriteria(files, ids)

	if wantJSON {
		writeJSONTo(stdout, trace)
	} else {
		fmt.Fprintf(stdout, "trace: %s — %s — %d criteria\n", name, scope, len(ids))
		for _, id := range ids {
			tests := trace.Criteria[id]
			switch {
			case len(tests) == 0:
				fmt.Fprintf(stdout, "  MISSING  %-10s no test names this ID\n", id)
			case len(tests) > 1:
				fmt.Fprintf(stdout, "  WARN     %-10s %d tests: %s\n", id, len(tests), strings.Join(tests, ", "))
			default:
				fmt.Fprintf(stdout, "  OK       %-10s %s\n", id, tests[0])
			}
		}
		for _, orphan := range trace.Orphans {
			fmt.Fprintf(stdout, "  WARN     orphan     %s — not a criterion of this spec\n", orphan)
		}
		result := "PASS"
		if len(trace.Missing) > 0 {
			result = "FAIL"
		}
		fmt.Fprintf(stdout, "result: %s — %d of %d criteria have a test\n",
			result, len(ids)-len(trace.Missing), len(ids))
		if len(trace.Doubled) > 0 {
			fmt.Fprintln(stdout, "note: a criterion gets exactly one test. Merge the extra tests, or split the criterion.")
		}
	}

	// The trace is cached, so the board can render it without re-scanning.
	_ = store.WriteTrace(state.TraceSnapshot{
		Spec:      name,
		Scope:     scope,
		At:        state.Now(),
		Criteria:  trace.Criteria,
		Missing:   trace.Missing,
		MoreThan1: trace.Doubled,
		Orphans:   trace.Orphans,
	})

	exitCode := 0
	if len(trace.Missing) > 0 {
		exitCode = 1
	}
	_ = store.RecordCheck("frontend-craft spec trace", exitCode, "trace")

	return exitCode
}

// sessionCovers returns the criteria a session block covers.
func sessionCovers(store *state.Store, name, number string, ids []string) []string {
	data, err := os.ReadFile(filepath.Join(store.SpecsDir(), name, "tasks.md"))
	if err != nil {
		return nil
	}
	tasks := spec.ParseTasks(string(data))

	for _, session := range tasks.Sessions {
		if fmt.Sprint(session.Number) != number {
			continue
		}
		var covered []string
		for _, id := range ids {
			for _, listed := range session.Covers {
				if listed == id {
					covered = append(covered, id)
					break
				}
			}
		}
		return covered
	}
	return nil
}

// short trims a digest to its first twelve characters.
func short(digest string) string {
	if len(digest) <= 12 {
		return digest
	}
	return digest[:12]
}

// writeJSONTo writes a JSON document to a writer.
func writeJSONTo(w io.Writer, v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return
	}
	fmt.Fprintln(w, string(data))
}
