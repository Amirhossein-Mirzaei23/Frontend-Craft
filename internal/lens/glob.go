package lens

import (
	"fmt"
	"regexp"
	"strings"
)

// The pack paths maps are written in the gitignore/minimatch dialect: `**`
// crosses directories, `*` does not, and `{a,b}` is an alternation.
//
// Go's path.Match knows none of that, so the patterns are translated into
// regular expressions once and matched from then on.

// globPattern is a compiled pack glob.
type globPattern struct {
	source string
	expr   *regexp.Regexp
}

// compileGlob translates one glob into a regular expression.
//
// The translation is deliberately small and total: a pattern it cannot read
// is an error, not a silent mismatch.
func compileGlob(pattern string) (globPattern, error) {
	if err := validateGlob(pattern); err != nil {
		return globPattern{}, err
	}
	expr, err := globToRegexp(pattern)
	if err != nil {
		return globPattern{}, err
	}
	return globPattern{source: pattern, expr: expr}, nil
}

// validateGlob reports a glob that cannot be read.
//
// An unbalanced brace or bracket is the mistake a pack makes by hand, and it
// has to be reported: a pattern that silently matches nothing is a lens that
// never runs.
func validateGlob(pattern string) error {
	depth := 0
	for index := 0; index < len(pattern); index++ {
		switch pattern[index] {
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return fmt.Errorf("glob %q: a closing brace without an opening one", pattern)
			}
		case '[':
			end := strings.IndexByte(pattern[index:], ']')
			if end < 0 {
				return fmt.Errorf("glob %q: an unclosed character class", pattern)
			}
			index += end
		}
	}
	if depth != 0 {
		return fmt.Errorf("glob %q: an unclosed brace", pattern)
	}
	return nil
}

// globToRegexp translates a glob into a regular expression.
//
// The rules:
//
//	**        matches zero or more path segments
//	*         matches anything but a slash
//	?         matches one character but a slash
//	{a,b}     matches one of the alternatives
//	[abc]     matches one character of the class
//	anything else is literal
func globToRegexp(pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, fmt.Errorf("empty glob")
	}

	segments := strings.Split(pattern, "/")
	var parts []string
	for _, segment := range segments {
		if segment == "**" {
			// Zero or more directories, the slash included.
			parts = append(parts, "(?:[^/]+/)*")
			continue
		}
		parts = append(parts, segmentToRegexp(segment)+"/")
	}

	body := strings.Join(parts, "")
	body = strings.TrimSuffix(body, "/")

	expr, err := regexp.Compile("^" + body + "$")
	if err != nil {
		return nil, fmt.Errorf("glob %q: %w", pattern, err)
	}
	return expr, nil
}

// segmentToRegexp translates one path segment of a glob.
func segmentToRegexp(segment string) string {
	var b strings.Builder

	for i := 0; i < len(segment); i++ {
		switch c := segment[i]; c {
		case '*':
			b.WriteString("[^/]*")
		case '?':
			b.WriteString("[^/]")
		case '{':
			end := strings.IndexByte(segment[i:], '}')
			if end < 0 {
				b.WriteString(regexp.QuoteMeta(string(c)))
				continue
			}
			alternatives := strings.Split(segment[i+1:i+end], ",")
			for index, alternative := range alternatives {
				alternatives[index] = segmentToRegexp(alternative)
			}
			b.WriteString("(?:" + strings.Join(alternatives, "|") + ")")
			i += end
		case '[':
			end := strings.IndexByte(segment[i:], ']')
			if end < 0 {
				b.WriteString(regexp.QuoteMeta(string(c)))
				continue
			}
			b.WriteString(segment[i : i+end+1])
			i += end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}

	return b.String()
}

// match reports whether a path matches the glob.
func (g globPattern) match(path string) bool {
	if g.expr == nil {
		return false
	}
	return g.expr.MatchString(path)
}

// globSet is a compiled list of globs.
type globSet struct {
	patterns []globPattern
}

// compileGlobs translates a list of globs.
//
// A glob it cannot read is skipped and reported, so one broken pattern in a
// pack does not take the whole floor down.
func compileGlobs(globs []string) (globSet, []error) {
	set := globSet{}
	var problems []error
	for _, glob := range globs {
		pattern, err := compileGlob(glob)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		set.patterns = append(set.patterns, pattern)
	}
	return set, problems
}

// match reports whether the path matches any of the globs.
func (s globSet) match(path string) bool {
	for _, pattern := range s.patterns {
		if pattern.match(path) {
			return true
		}
	}
	return false
}
