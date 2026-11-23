// Package shellscan finds the files a Bash command can write.
//
// It is the riskiest module in the plugin (PLAN.md §6.4): a subtle bug here
// either opens a hole in the gate or blocks a developer out of ordinary work.
// Two properties matter more than coverage — **no false allows** (a missed
// write is a broken gate) and **no false denies on normal work** (a gate that
// blocks `npm test` is unusable). The test suite asserts both directions for
// every command class.
//
// The scanner is deliberately narrow. It does not try to be a shell. It reads
// the command text the way a reader reads it: words, quotes, substitutions,
// redirections and separators, and it classifies each simple command as
//
//	read-only   it cannot write
//	write-known it writes, and the targets are known
//	unknown     it might write, and the text does not say what it writes
//
// The decision about what to do with an unknown command belongs to the gate
// (internal/gate), not here. This package only answers: what could this
// command write, and how sure am I?
package shellscan

import (
	"fmt"
	"strings"
)

// Effect is what a simple command can do to the filesystem.
type Effect int

// The three effects. The order is the strength: a command's effect is the
// strongest effect of its parts.
const (
	// EffectReadOnly means the command cannot write. It reads, prints, or
	// runs a program whose write effect is not visible in the text.
	EffectReadOnly Effect = iota
	// EffectWriteKnown means the command writes, and the files it writes are
	// known from the command text.
	EffectWriteKnown
	// EffectUnknown means the command might write, and the text does not say
	// what it writes. Unknown is the conservative answer.
	EffectUnknown
)

// String names an effect, for the deny message.
func (e Effect) String() string {
	switch e {
	case EffectReadOnly:
		return "read-only"
	case EffectWriteKnown:
		return "write-known"
	default:
		return "unknown"
	}
}

// Redirect is one redirection attached to a simple command.
type Redirect struct {
	// Op is the operator as written: ">", ">>", "<", "2>", "<<".
	Op string
	// Target is the file the redirection names, with the quotes resolved.
	// It is "" for a descriptor duplication such as "2>&1".
	Target string
	// IsOutput is true when the redirection writes to a file.
	IsOutput bool
}

// Command is one simple command: the words up to the next separator.
type Command struct {
	// Name is the command word — the basename of the first word, so
	// "/usr/bin/rm" is "rm".
	Name string
	// Args are the words after the name, with the quotes resolved.
	Args []string
	// Text is the command as it was written.
	Text string
	// Redirects are the redirections attached to the command.
	Redirects []Redirect
	// Assignments are the VAR=value prefixes. They set a variable; they do
	// not write a file.
	Assignments []string
	// Effect is what the command can do.
	Effect Effect
	// Targets are the files the command writes, when they are known.
	Targets []string
	// TargetsUnknown is true when the command writes files the text does
	// not name: `git checkout .`, `git apply patch.diff`, `git merge`.
	// The gate treats such a command as a possible write to any file in
	// the repository.
	TargetsUnknown bool
	// Reason says why the command has its effect. It leads the deny
	// message.
	Reason string
	// Interpreter is true when the command runs code from an argument, such
	// as `node -e` or `bash -c`. The code text is checked for write forms.
	Interpreter bool
	// Code is the code text of an interpreter invocation.
	Code string
}

// Result is the scan of one command line.
type Result struct {
	// Commands are the simple commands, in the order they were written.
	Commands []Command
	// Unparseable is true when the command text could not be read. The
	// scanner does not guess: an unreadable command is denied while the
	// gate is shut, because it might be a write.
	Unparseable bool
	// Problem says why the text could not be read.
	Problem string
}

// Effect returns the strongest effect of every command in the result.
func (r Result) Effect() Effect {
	strongest := EffectReadOnly
	for _, c := range r.Commands {
		if c.Effect > strongest {
			strongest = c.Effect
		}
	}
	return strongest
}

// Writes returns the commands that can write.
func (r Result) Writes() []Command {
	var writes []Command
	for _, c := range r.Commands {
		if c.Effect != EffectReadOnly {
			writes = append(writes, c)
		}
	}
	return writes
}

// Scan reads a command line and classifies every simple command in it.
//
// It never panics and never returns an error: a command it cannot read comes
// back with Unparseable set and the reason why.
func Scan(command string) Result {
	parsed, err := parse(command)
	if err != nil {
		return Result{Unparseable: true, Problem: err.Error()}
	}

	result := Result{}
	for _, s := range parsed {
		result.Commands = append(result.Commands, classify(s))
	}
	return result
}

// simple is one simple command, before classification.
type simple struct {
	words       []string
	redirects   []Redirect
	assignments []string
	text        string
	// inner holds the commands of a substitution, so their effects are not
	// lost: `rm $(echo src)` writes.
	inner []Command
	// innerEffect is the strongest effect of the substitution.
	innerEffect Effect
}

// parse splits a command line into simple commands.
//
// The grammar it reads is the one a person reads:
//
//	cmd := cmd (';' | '&&' | '||' | '|' | '&' | '\n') cmd
//	word := plain | 'quoted' | "quoted" | $(...) | `...`
//
// Quoting rules: inside single quotes nothing is special; inside double
// quotes a backslash escapes $ ` " \ and a newline; elsewhere a backslash
// escapes the next character. A here-document's body is data, not commands,
// so it is skipped rather than parsed.
func parse(command string) ([]simple, error) {
	p := &parser{src: []rune(command)}
	return p.commands()
}

// parser walks the command text.
type parser struct {
	src []rune
	pos int
}

// commands reads every simple command in the text.
func (p *parser) commands() ([]simple, error) {
	var out []simple

	for {
		p.skipSpaceAndComments()
		if p.eof() {
			break
		}

		current, err := p.simpleCommand()
		if err != nil {
			return nil, err
		}
		if len(current.words) > 0 || len(current.redirects) > 0 {
			out = append(out, current)
		}

		if p.eof() {
			break
		}
		if err := p.skipSeparator(); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// skipSeparator reads the separator between two simple commands.
func (p *parser) skipSeparator() error {
	switch {
	case p.peek() == ';':
		p.pos++
	case p.peek() == '&' && p.peekAt(1) == '&':
		p.pos += 2
	case p.peek() == '|' && p.peekAt(1) == '|':
		p.pos += 2
	case p.peek() == '|':
		p.pos++
	case p.peek() == '&':
		p.pos++
	case p.peek() == '\n':
		p.pos++
	default:
		return fmt.Errorf("unexpected character %q at offset %d", string(p.peek()), p.pos)
	}
	return nil
}

// simpleCommand reads one simple command.
func (p *parser) simpleCommand() (simple, error) {
	var out simple
	start := p.pos

	for {
		p.skipInlineSpace()
		if p.eof() {
			break
		}

		ch := p.peek()

		// A redirection is not a word. It is read before the separator,
		// because "&>" and ">|" start with a separator character.
		if op, ok := p.redirectOperator(); ok {
			redirect, err := p.readRedirect(op, &out)
			if err != nil {
				return out, err
			}
			out.redirects = append(out.redirects, redirect)
			continue
		}

		// A separator ends the command.
		if ch == ';' || ch == '|' || ch == '&' || ch == '\n' {
			break
		}

		word, err := p.readWord(&out)
		if err != nil {
			return out, err
		}
		if word == "" {
			// Nothing was read; step over the character so the loop ends.
			p.pos++
			continue
		}

		if isAssignment(word) && len(out.words) == 0 {
			out.assignments = append(out.assignments, word)
			continue
		}
		out.words = append(out.words, word)
	}

	out.text = strings.TrimSpace(string(p.src[start:p.pos]))
	return out, nil
}

// redirectOperator reads a redirection operator at the current position.
//
// It returns the operator and whether one was there. The operator text
// includes the file descriptor, so "2>" is one operator.
func (p *parser) redirectOperator() (string, bool) {
	rest := string(p.src[p.pos:])

	// A file descriptor comes first: "2>", "2>&1".
	fd := ""
	i := 0
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	if i > 0 && i < len(rest) {
		fd = rest[:i]
		rest = rest[i:]
	}

	for _, op := range []string{"&>>", "&>", ">>", ">&", ">|", "<<", "<", ">"} {
		if strings.HasPrefix(rest, op) {
			return fd + op, true
		}
	}
	return "", false
}

// readRedirect reads the target of a redirection.
//
// A here-document's body is data, not commands: it is skipped, so that the
// lines of a heredoc are never mistaken for commands to run.
func (p *parser) readRedirect(op string, cur *simple) (Redirect, error) {
	p.pos += len([]rune(op))

	// ">&" and ">>&" take a descriptor, not a file.
	if strings.HasSuffix(op, "&") {
		p.skipInlineSpace()
		if _, err := p.readWord(cur); err != nil {
			return Redirect{}, err
		}
		return Redirect{Op: op}, nil
	}

	p.skipInlineSpace()
	target, err := p.readWord(cur)
	if err != nil {
		return Redirect{}, err
	}

	redirect := Redirect{Op: op, Target: target}
	// An output redirection writes to a file. The operator may carry a file
	// descriptor ("2>"), and ">&" duplicates a descriptor instead of naming
	// a file.
	if op == "|>" || (strings.HasSuffix(op, ">") && !strings.HasSuffix(op, "&")) {
		redirect.IsOutput = true
	}

	if op == "<<" {
		if err := p.skipHereDocumentBody(target); err != nil {
			return Redirect{}, err
		}
	}

	return redirect, nil
}

// skipHereDocumentBody skips the body of a here-document.
//
// The body runs to the line that holds the delimiter on its own. Nothing in
// it is a command, so it is skipped rather than parsed. A body that never
// ends is a command the scanner cannot read.
func (p *parser) skipHereDocumentBody(delimiter string) error {
	if delimiter == "" {
		return fmt.Errorf("a here-document without a delimiter at offset %d", p.pos)
	}

	// "<<-EOF" strips the tabs; the delimiter itself is "EOF".
	delimiter = strings.TrimPrefix(delimiter, "-")

	for {
		if p.eof() {
			return fmt.Errorf("a here-document that never ends at offset %d", p.pos)
		}
		lineStart := p.pos
		for !p.eof() && p.peek() != '\n' {
			p.pos++
		}
		line := strings.TrimSpace(string(p.src[lineStart:p.pos]))
		if !p.eof() {
			p.pos++ // the newline
		}
		if line == delimiter {
			return nil
		}
	}
}

// readWord reads one word, with its quoting resolved.
//
// A substitution contributes no text — the shell decides what it expands to —
// but the command inside it is read, so that `rm $(echo src)` is not
// mistaken for a read-only command.
func (p *parser) readWord(cur *simple) (string, error) {
	var b strings.Builder

	for {
		if p.eof() {
			break
		}
		ch := p.peek()

		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == ';' || ch == '|' || ch == '&':
			return b.String(), nil

		case ch == '\'':
			text, err := p.readSingleQuoted()
			if err != nil {
				return "", err
			}
			b.WriteString(text)

		case ch == '"':
			text, err := p.readDoubleQuoted(cur)
			if err != nil {
				return "", err
			}
			b.WriteString(text)

		case ch == '\\':
			p.pos++
			if p.eof() {
				return "", fmt.Errorf("a trailing backslash at offset %d", p.pos)
			}
			b.WriteRune(p.peek())
			p.pos++

		case ch == '$' && p.peekAt(1) == '(':
			text, err := p.readSubstitution(cur)
			if err != nil {
				return "", err
			}
			b.WriteString(text)

		case ch == '`':
			text, err := p.readBacktick(cur)
			if err != nil {
				return "", err
			}
			b.WriteString(text)

		case ch == '$' && p.peekAt(1) == '{':
			text, err := p.readBracedVariable()
			if err != nil {
				return "", err
			}
			b.WriteString(text)

		default:
			b.WriteRune(ch)
			p.pos++
		}
	}

	return b.String(), nil
}

// readSingleQuoted reads a single-quoted string. Nothing inside is special.
func (p *parser) readSingleQuoted() (string, error) {
	p.pos++ // the opening quote
	var b strings.Builder

	for {
		if p.eof() {
			return "", fmt.Errorf("an unclosed single quote at offset %d", p.pos)
		}
		ch := p.peek()
		p.pos++
		if ch == '\'' {
			return b.String(), nil
		}
		b.WriteRune(ch)
	}
}

// readDoubleQuoted reads a double-quoted string.
//
// Inside double quotes a backslash escapes $ ` " \ and a newline, and a
// substitution still runs: "$(rm x)" writes.
func (p *parser) readDoubleQuoted(cur *simple) (string, error) {
	p.pos++ // the opening quote
	var b strings.Builder

	for {
		if p.eof() {
			return "", fmt.Errorf("an unclosed double quote at offset %d", p.pos)
		}
		ch := p.peek()

		if ch == '"' {
			p.pos++
			return b.String(), nil
		}

		if ch == '\\' {
			p.pos++
			if p.eof() {
				return "", fmt.Errorf("a trailing backslash at offset %d", p.pos)
			}
			next := p.peek()
			p.pos++
			switch next {
			case '$', '`', '"', '\\':
				b.WriteRune(next)
			case '\n':
				// A line continuation: nothing is written.
			default:
				b.WriteRune('\\')
				b.WriteRune(next)
			}
			continue
		}

		if ch == '$' && p.peekAt(1) == '(' {
			text, err := p.readSubstitution(cur)
			if err != nil {
				return "", err
			}
			b.WriteString(text)
			continue
		}

		if ch == '`' {
			text, err := p.readBacktick(cur)
			if err != nil {
				return "", err
			}
			b.WriteString(text)
			continue
		}

		b.WriteRune(ch)
		p.pos++
	}
}

// readSubstitution reads a $( ... ) substitution and the command inside it.
func (p *parser) readSubstitution(cur *simple) (string, error) {
	p.pos += 2 // "$("
	depth := 1

	// The body ends at the matching close paren.
	start := p.pos
	for {
		if p.eof() {
			return "", fmt.Errorf("an unclosed $( at offset %d", start-2)
		}
		ch := p.peek()
		if ch == '(' {
			depth++
		}
		if ch == ')' {
			depth--
		}
		p.pos++
		if depth == 0 {
			break
		}
	}

	body := string(p.src[start : p.pos-1])
	p.readInner(body, cur)
	return "", nil
}

// readBacktick reads a ` ... ` substitution.
func (p *parser) readBacktick(cur *simple) (string, error) {
	p.pos++ // the opening backtick
	start := p.pos

	for {
		if p.eof() {
			return "", fmt.Errorf("an unclosed backtick at offset %d", start-1)
		}
		ch := p.peek()
		p.pos++
		if ch == '`' {
			break
		}
	}

	body := string(p.src[start : p.pos-1])
	p.readInner(body, cur)
	return "", nil
}

// readInner reads the body of a substitution and folds its commands into the
// enclosing command.
//
// A substitution the scanner cannot read is not a reason to fail the whole
// command: it becomes an unknown effect, which the gate treats as a possible
// write.
func (p *parser) readInner(body string, cur *simple) {
	inner, err := parse(body)
	if err != nil {
		if cur.innerEffect < EffectUnknown {
			cur.innerEffect = EffectUnknown
		}
		return
	}
	for _, s := range inner {
		cmd := classify(s)
		if cmd.Effect > cur.innerEffect {
			cur.innerEffect = cmd.Effect
		}
		cur.inner = append(cur.inner, cmd)
	}
}

// readBracedVariable reads a ${VAR} expansion. It is opaque text.
func (p *parser) readBracedVariable() (string, error) {
	p.pos += 2 // "${"
	for {
		if p.eof() {
			return "", fmt.Errorf("an unclosed ${ at offset %d", p.pos-2)
		}
		ch := p.peek()
		p.pos++
		if ch == '}' {
			return "", nil
		}
	}
}

// skipSpaceAndComments skips whitespace and comments between commands.
func (p *parser) skipSpaceAndComments() {
	for !p.eof() {
		ch := p.peek()
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			p.pos++
			continue
		}
		if ch == '#' {
			for !p.eof() && p.peek() != '\n' {
				p.pos++
			}
			continue
		}
		return
	}
}

// skipInlineSpace skips spaces and tabs, but not a newline: a newline ends a
// command.
func (p *parser) skipInlineSpace() {
	for !p.eof() {
		ch := p.peek()
		if ch == ' ' || ch == '\t' {
			p.pos++
			continue
		}
		return
	}
}

// eof reports whether the text is exhausted.
func (p *parser) eof() bool { return p.pos >= len(p.src) }

// peek returns the character at the current position, or 0 at the end.
func (p *parser) peek() rune {
	if p.eof() {
		return 0
	}
	return p.src[p.pos]
}

// peekAt returns the character offset positions ahead, or 0.
func (p *parser) peekAt(offset int) rune {
	if p.pos+offset >= len(p.src) {
		return 0
	}
	return p.src[p.pos+offset]
}

// isAssignment reports whether a word is a VAR=value prefix.
//
// The name must be a valid shell name: letters, digits and underscores, not
// starting with a digit.
func isAssignment(word string) bool {
	eq := strings.IndexByte(word, '=')
	if eq <= 0 {
		return false
	}
	name := word[:eq]
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
