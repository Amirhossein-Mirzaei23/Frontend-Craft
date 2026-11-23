package shellscan

import (
	"path/filepath"
	"regexp"
	"strings"
)

// classify turns one simple command into a Command with an effect.
func classify(s simple) Command {
	cmd := Command{
		Text:        s.text,
		Redirects:   s.redirects,
		Assignments: s.assignments,
	}

	if len(s.words) > 0 {
		cmd.Name = filepath.Base(s.words[0])
		cmd.Args = s.words[1:]
	}

	// A substitution carries the effect of the command inside it: `echo
	// $(rm x)` writes, because the substitution runs `rm`.
	if s.innerEffect > cmd.Effect {
		cmd.Effect = s.innerEffect
		cmd.Reason = "runs " + innerReason(s.inner)
		for _, inner := range s.inner {
			cmd.Targets = append(cmd.Targets, inner.Targets...)
			if inner.TargetsUnknown {
				cmd.TargetsUnknown = true
			}
		}
	}

	// A redirection that writes to a file is a write, whatever the command
	// is: `cat x > y` writes y.
	if target, ok := outputTarget(s.redirects); ok {
		cmd.Effect = stronger(cmd.Effect, EffectWriteKnown)
		cmd.Targets = append(cmd.Targets, target)
		if cmd.Reason == "" {
			cmd.Reason = "redirects output into " + target
		}
		return cmd
	}

	if cmd.Name == "" {
		// No command word: only assignments and redirections.
		if cmd.Effect == EffectReadOnly {
			cmd.Reason = "sets a variable"
		}
		return cmd
	}

	// An interpreter runs code the scanner cannot read. It is read-only
	// only when the code text carries no write form.
	if code, ok := interpreterCode(cmd.Name, cmd.Args); ok {
		cmd.Interpreter = true
		cmd.Code = code
		if ContainsWriteForm(code) {
			cmd.Effect = stronger(cmd.Effect, EffectUnknown)
			cmd.Reason = "runs code that writes"
			cmd.TargetsUnknown = true
		} else if cmd.Effect == EffectReadOnly {
			cmd.Reason = "runs code that does not write"
		}
		return cmd
	}

	// Git is one command with many faces: the read-only forms must not be
	// denied, and the forms that change the working tree must be.
	if cmd.Name == "git" {
		return classifyGit(cmd)
	}

	if writeKnown(cmd.Name, cmd.Args) {
		cmd.Effect = stronger(cmd.Effect, EffectWriteKnown)
		cmd.Targets, cmd.TargetsUnknown = writeTargets(cmd.Name, cmd.Args)
		cmd.Reason = writeReason(cmd.Name)
		return cmd
	}

	if readOnlyCommands[cmd.Name] {
		cmd.Effect = stronger(cmd.Effect, EffectReadOnly)
		if cmd.Reason == "" {
			cmd.Reason = "reads only"
		}
		return cmd
	}

	if runnerIsReadOnly(cmd.Name, cmd.Args) {
		cmd.Effect = stronger(cmd.Effect, EffectReadOnly)
		if cmd.Reason == "" {
			cmd.Reason = "runs " + cmd.Name + " without writing"
		}
		return cmd
	}

	cmd.Effect = stronger(cmd.Effect, EffectUnknown)
	cmd.Reason = "the scanner does not know what " + cmd.Name + " writes"
	return cmd
}

// stronger returns the stronger of two effects.
//
// The effect of a command is the strongest effect of its parts, so a branch
// may never weaken what an earlier branch found.
func stronger(current, candidate Effect) Effect {
	if candidate > current {
		return candidate
	}
	return current
}

// innerReason names the command inside a substitution.
func innerReason(inner []Command) string {
	for _, c := range inner {
		if c.Effect != EffectReadOnly {
			return c.Text
		}
	}
	return "a substitution"
}

// outputTarget returns the file an output redirection writes to.
//
// A descriptor duplication such as "2>&1" names no file, so it is not a
// write.
func outputTarget(redirects []Redirect) (string, bool) {
	for _, r := range redirects {
		if r.IsOutput && r.Target != "" {
			return r.Target, true
		}
	}
	return "", false
}

// writeKnown reports whether a command writes, and how.
//
// The set is the one in PLAN.md §6.4: tee, rm, touch, mv, cp, ln, truncate,
// install, dd, sed -i, perl -i, patch, git checkout/restore/apply/clean, and
// the shell redirections.
//
// It is deliberately short. A command that is not on the list is unknown,
// which the gate denies while the gate is shut. Adding a command to this list
// is a decision about what the plugin believes it can prove.
func writeKnown(name string, args []string) bool {
	switch name {
	case "tee", "rm", "touch", "mv", "cp", "ln", "truncate", "install", "dd", "patch":
		return true
	case "sed":
		return hasFlag(args, "-i")
	case "perl":
		return hasFlag(args, "-i")
	}
	return false
}

// gitWriteSubcommands are the git subcommands that change the working tree.
//
// The plan names checkout, restore, apply and clean. The others are here for
// the same reason: "git stash pop" and "git revert" write source files, and
// a command the scanner cannot see through is a hole.
var gitWriteSubcommands = map[string]bool{
	"checkout": true, "restore": true, "apply": true, "clean": true,
	"merge": true, "rebase": true, "cherry-pick": true, "revert": true,
	"reset": true, "pull": true, "switch": true, "am": true,
	"read-tree": true, "checkout-index": true,
}

// gitReadSubcommands are the git subcommands that change nothing on disk.
//
// Some of them write the repository's own metadata — "git commit" writes the
// commit, "git add" writes the index — but not a file in the working tree,
// which is what the gate is about.
var gitReadSubcommands = map[string]bool{
	"status": true, "log": true, "diff": true, "show": true, "blame": true,
	"describe": true, "rev-parse": true, "rev-list": true, "ls-files": true,
	"ls-tree": true, "ls-remote": true, "shortlog": true, "show-ref": true,
	"whatchanged": true, "cat-file": true, "reflog": true, "grep": true,
	"help": true, "version": true, "count-objects": true, "verify-commit": true,
	"merge-base": true, "name-rev": true, "for-each-ref": true,
	"check-ignore": true, "check-attr": true, "diff-tree": true,
	"add": true, "commit": true, "push": true, "fetch": true, "remote": true,
	"tag": true, "branch": true, "config": true, "submodule": true,
	"cherry": true, "fsck": true, "gc": true, "var": true, "notes": true,
	"stash": true, "worktree": true,
}

// gitSubcommand returns the git subcommand of an argument list.
func gitSubcommand(args []string) string {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
	}
	return ""
}

// gitWrites reports whether a git invocation changes the working tree.
func gitWrites(args []string) bool {
	if len(args) == 0 {
		return false
	}

	sub := args[0]
	rest := args[1:]

	switch sub {
	case "stash":
		// "git stash list" reads; "git stash" and "git stash pop" write.
		return !(len(rest) > 0 && rest[0] == "list")
	case "worktree":
		return !(len(rest) > 0 && rest[0] == "list")
	}

	return gitWriteSubcommands[sub]
}

// gitReadOnly reports whether a git invocation changes nothing in the
// working tree.
func gitReadOnly(args []string) bool {
	if len(args) == 0 {
		return true // "git" alone prints the help
	}
	sub := args[0]
	if gitWrites(args) {
		return false
	}
	return gitReadSubcommands[sub]
}

// classifyGit classifies a git command.
func classifyGit(cmd Command) Command {
	args := cmd.Args

	if gitWrites(args) {
		cmd.Effect = stronger(cmd.Effect, EffectWriteKnown)
		cmd.Targets, cmd.TargetsUnknown = gitWriteTargets(args)
		cmd.Reason = "git " + gitSubcommand(args) + " changes the working tree"
		return cmd
	}

	if gitReadOnly(args) {
		if cmd.Effect == EffectReadOnly {
			cmd.Reason = "git " + gitSubcommand(args) + " reads only"
		}
		return cmd
	}

	cmd.Effect = stronger(cmd.Effect, EffectUnknown)
	cmd.Reason = "the scanner does not know what git " + gitSubcommand(args) + " writes"
	return cmd
}

// writeReason names why a command is a write, for the deny message.
func writeReason(name string) string {
	switch name {
	case "tee":
		return "tee writes what it copies"
	case "rm":
		return "rm removes files"
	case "touch":
		return "touch creates or updates files"
	case "mv":
		return "mv moves files"
	case "cp":
		return "cp copies files"
	case "ln":
		return "ln creates links"
	case "truncate":
		return "truncate changes a file's length"
	case "install":
		return "install writes files"
	case "dd":
		return "dd writes its output file"
	case "patch":
		return "patch rewrites files"
	case "sed":
		return "sed -i rewrites the file in place"
	case "perl":
		return "perl -i rewrites the file in place"
	case "git":
		return "git rewrites the working tree"
	}
	return name + " writes files"
}

// writeTargets returns the files a write command touches.
//
// The second return value is true when the command writes files the text does
// not name: `git checkout .` and `git apply patch.diff` write whatever the
// repository holds, so their targets are not knowable from the text.
func writeTargets(name string, args []string) ([]string, bool) {
	switch name {
	case "tee", "rm", "touch":
		return nonFlagArgs(args), false

	case "mv", "cp", "ln", "install":
		// The last argument is the destination; the rest are sources.
		positional := nonFlagArgs(args)
		if len(positional) == 0 {
			return nil, false
		}
		return positional[len(positional)-1:], false

	case "truncate":
		// "truncate -s 100 file": the size belongs to the flag.
		return nonFlagArgs(skipFlagValue(args, "-s")), false

	case "dd":
		var targets []string
		for _, arg := range args {
			if strings.HasPrefix(arg, "of=") {
				targets = append(targets, strings.TrimPrefix(arg, "of="))
			}
		}
		return targets, len(targets) == 0

	case "sed", "perl":
		// The script comes first, the files follow it.
		return scriptFiles(args), false

	case "patch":
		return nonFlagArgs(args), false
	}
	return nil, false
}

// gitWriteTargets returns the files a write form of git touches.
//
// `git restore src/a.ts` names its file; `git restore` with no path restores
// everything, and its targets are not knowable from the text.
func gitWriteTargets(args []string) ([]string, bool) {
	if len(args) == 0 {
		return nil, true
	}

	sub := args[0]
	rest := args[1:]

	switch sub {
	case "checkout", "restore", "switch":
		paths := nonFlagArgs(rest)
		// "git checkout -- file": the "--" is not a path.
		for len(paths) > 0 && paths[0] == "--" {
			paths = paths[1:]
		}
		if len(paths) == 0 {
			return nil, true
		}
		// "git checkout ." means the whole tree.
		if isWholeTree(paths) {
			return nil, true
		}
		return paths, false

	case "apply":
		// The patch file is named, but the files it touches are not.
		return nonFlagArgs(rest), true

	case "clean":
		// "git clean -fd" removes the untracked files: the whole tree.
		return nil, true
	}

	// The rest write files the text does not name.
	return nil, true
}

// isWholeTree reports whether a path list means the whole working tree.
func isWholeTree(paths []string) bool {
	for _, p := range paths {
		switch p {
		case ".", "..", "./", "../":
			return true
		}
	}
	return false
}

// scriptFiles returns the files a sed or perl command rewrites.
//
// The script is the first argument that is not a flag and not a flag's value;
// the files are the ones after it.
func scriptFiles(args []string) []string {
	positional := nonFlagArgs(args)
	if len(positional) <= 1 {
		return nil
	}
	return positional[1:]
}

// nonFlagArgs returns the arguments that are not flags.
//
// A flag that takes a value — "-s 100", "-e 'code'" — would otherwise be
// mistaken for a file.
func nonFlagArgs(args []string) []string {
	var out []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && arg != "-" {
			continue
		}
		out = append(out, arg)
	}
	return out
}

// skipFlagValue drops the argument that follows a flag taking a value.
func skipFlagValue(args []string, flag string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == flag {
			i++ // the value of the flag
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// hasFlag reports whether a flag is in the arguments.
//
// A flag may carry a value, so "-i" matches "-i.bak" too.
func hasFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag || strings.HasPrefix(arg, flag) && len(arg) > len(flag) && arg[len(flag)] == '.' {
			return true
		}
	}
	return false
}

// readOnlyCommands are the commands that cannot write.
//
// The list is long on purpose: the cost of a missing read-only command is a
// developer whose ordinary work is refused while the gate is shut.
var readOnlyCommands = map[string]bool{
	// Looking at things.
	"ls": true, "cat": true, "bat": true, "head": true, "tail": true,
	"less": true, "more": true, "wc": true, "stat": true, "file": true,
	"du": true, "df": true, "tree": true, "pwd": true, "cd": true,
	"realpath": true, "readlink": true, "dirname": true, "basename": true,
	"find": true, "fd": true,

	// Reading text.
	"grep": true, "egrep": true, "fgrep": true, "rg": true, "ag": true,
	"awk": true, "gawk": true, "sed": true, "sort": true, "uniq": true,
	"cut": true, "tr": true, "diff": true, "cmp": true, "jq": true,
	"yq": true, "column": true, "fold": true, "paste": true, "nl": true,
	"md5sum": true, "sha1sum": true, "sha256sum": true, "shasum": true,

	// Printing.
	"echo": true, "printf": true, "print": true, "seq": true, "yes": true,
	"date": true, "env": true, "printenv": true, "export": true, "set": true,
	"unset": true, "type": true, "command": true, "which": true,
	"whereis": true, "alias": true, "history": true, "man": true,
	"help": true, "true": true, "false": true, "sleep": true, "id": true,
	"whoami": true, "hostname": true, "uname": true, "uptime": true,
	"ps": true, "jobs": true, "clear": true,
}

// runnerCommands are the commands that run something else: a package
// manager's script runner, a test runner, a linter, a formatter.
//
// They are read-only only when the arguments ask for something that does not
// write. "eslint --fix" rewrites the source, so it is not.
var runnerCommands = map[string]bool{
	"npm": true, "pnpm": true, "yarn": true, "bun": true, "deno": true,
	"vitest": true, "jest": true, "mocha": true, "ava": true, "tap": true,
	"eslint": true, "prettier": true, "stylelint": true, "biome": true,
	"oxlint": true, "tsc": true, "vue-tsc": true, "swc": true,
	"playwright": true, "cypress": true, "karma": true, "storybook": true,
}

// writeFlags are the flags that make a runner write.
//
// "eslint --fix" rewrites the source files it lints. A gate that lets that
// through while the gate is shut is a hole with a friendly name.
var writeFlags = []string{"--fix", "--write", "-w", "--update", "--update-snapshots", "--out", "--out-dir", "--outDir"}

// runnerIsReadOnly reports whether a runner command writes nothing.
//
// The rules are per command, because a runner is not one thing: "npm test"
// runs the test suite, "npm install" writes node_modules and a lockfile,
// "tsc" writes .js files next to the sources unless it is told not to.
func runnerIsReadOnly(name string, args []string) bool {
	if !runnerCommands[name] {
		return false
	}

	// A flag that writes wins over everything else.
	for _, arg := range args {
		for _, flag := range writeFlags {
			if arg == flag {
				return false
			}
		}
	}

	switch name {
	case "npm", "pnpm", "yarn", "bun", "deno":
		return packageManagerIsReadOnly(name, args)
	case "tsc", "vue-tsc", "swc":
		// A compiler that emits writes next to the sources.
		return hasFlag(args, "--noEmit")
	}
	return true
}

// packageManagerIsReadOnly reports whether a package manager command writes
// nothing.
func packageManagerIsReadOnly(name string, args []string) bool {
	rest := args
	// A global flag before the subcommand: "npm --silent test".
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return false
	}

	sub := rest[0]
	rest = rest[1:]

	switch sub {
	case "test", "tests":
		return true
	case "run":
		// The script name decides: "npm run test" is safe, "npm run
		// migrate" is not.
		if len(rest) == 0 {
			return false
		}
		return isSafeScript(rest[0])
	case "lint", "typecheck", "format", "fmt", "check", "vet":
		return true
	case "ls", "list", "view", "why", "outdated", "audit", "doctor":
		return true
	case "exec":
		// "npm exec" runs any binary; it installs one if it is missing.
		return false
	}

	// "yarn lint" and "pnpm lint" name a script, not a subcommand.
	if name == "yarn" || name == "pnpm" {
		return isSafeScript(sub)
	}
	return false
}

// safeScripts are the package scripts that do not write.
//
// A build is not on the list: "npm run build" can emit into the source tree,
// and a gate that cannot tell is a gate that guesses. A project that wants
// its build to run can allowlist it in .claude/fe/config.json.
func isSafeScript(name string) bool {
	name = strings.ToLower(name)
	switch name {
	case "test", "tests", "lint", "typecheck", "type-check", "check",
		"fmt", "format", "prettier", "eslint", "vet":
		return true
	}
	if strings.HasPrefix(name, "test:") || strings.HasPrefix(name, "test-") {
		return true
	}
	if strings.HasSuffix(name, ":test") {
		return true
	}
	return false
}

// interpreterCommands are the interpreters that run code from an argument.
var interpreterCommands = map[string][]string{
	"node":    {"-e", "--eval", "-p", "--print"},
	"bun":     {"-e", "--eval"},
	"deno":    {"eval", "run"},
	"python":  {"-c"},
	"python3": {"-c"},
	"ruby":    {"-e"},
	"perl":    {"-e"},
	"bash":    {"-c"},
	"sh":      {"-c"},
	"zsh":     {"-c"},
	"php":     {"-r"},
}

// interpreterCode returns the code an interpreter invocation runs.
//
// The flag and its value are read in order, so "node -e 'code'" and
// "node --eval=code" both find the code.
func interpreterCode(name string, args []string) (string, bool) {
	flags, ok := interpreterCommands[name]
	if !ok {
		return "", false
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		for _, flag := range flags {
			if arg == flag && i+1 < len(args) {
				return args[i+1], true
			}
			if strings.HasPrefix(arg, flag+"=") {
				return strings.TrimPrefix(arg, flag+"="), true
			}
		}
	}
	return "", false
}

// writeFormPatterns are the write calls an interpreter's code may carry.
//
// The list is matched against the lowercased code text. It covers the file
// APIs of the languages a frontend repository actually uses.
var writeFormPatterns = []string{
	"writefile", "writefilesync", "appendfile", "appendfilesync",
	"createwritestream", "unlink", "unlinksync", "rmdir", "rmdirsync",
	"rmsync", "mkdir", "mkdirsync", "rename", "renamesync", "copyfile",
	"copysync", "write_text", "write_bytes", "write_text", "touch(",
	"os.remove", "os.rename", "os.mkdir", "os.rmdir", "os.truncate",
	"shutil.", "fs.write", "fsp.write", "fs/promises",
}

// writeFormCommandPattern matches a shell command word.
var writeFormCommandPattern = regexp.MustCompile(`\b(rm|mv|cp|tee|touch|mkdir|truncate|install|dd|patch)\b`)

// writeFormOpenPattern matches a file opened for writing.
//
// "open('a', 'w')" writes; "open('a', 'r')" reads. The mode is what tells
// them apart, so the pattern looks for the mode and not for the call.
var writeFormOpenPattern = regexp.MustCompile(`open\s*\([^)]*['"](w|a|x|wb|ab|r\+)[^'"]*['"]`)

// ContainsWriteForm reports whether a piece of code can write.
//
// It is the test the interpreter rule turns on: "node -e" is refused unless
// its code carries no write form at all.
//
// The check is deliberately blunt. A comparison such as "a > b" reads as a
// write, because a gate that cannot tell is a gate that guesses. The cost is
// a rare false refusal, and the way out is the allowlist in
// .claude/fe/config.json.
func ContainsWriteForm(code string) bool {
	lower := strings.ToLower(code)

	for _, pattern := range writeFormPatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}

	if writeFormCommandPattern.MatchString(lower) {
		return true
	}

	if writeFormOpenPattern.MatchString(lower) {
		return true
	}

	// "sed -i" and "perl -i" rewrite in place.
	if strings.Contains(lower, "sed -i") || strings.Contains(lower, "sed  -i") ||
		strings.Contains(lower, "perl -i") || strings.Contains(lower, "perl  -i") {
		return true
	}

	// A redirection. ">" that is part of ">=", "->" or "=>" is not one.
	for i := 0; i < len(code); i++ {
		if code[i] != '>' {
			continue
		}
		if i+1 < len(code) && code[i+1] == '=' {
			continue // ">="
		}
		if i > 0 && (code[i-1] == '-' || code[i-1] == '=') {
			continue // "->" and "=>"
		}
		return true
	}

	return false
}
