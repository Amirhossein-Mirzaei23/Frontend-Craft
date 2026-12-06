package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/stack"
)

// hookComponentGate checks only a newly-created, owned component. In
// particular, an Edit of an existing component is deliberately not a lint
// target: PreToolUse cannot safely deny a normal change based on its fragment.
func hookComponentGate(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
		return 0
	}
	path, content, ok := newComponentContent(payload)
	if !ok {
		return 0
	}
	if reason := componentViolation(path, content, payload.CWD); reason != "" {
		return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny, reason)
	}
	return 0
}

// hookA11yStatic applies the static name check to the complete new file.
func hookA11yStatic(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
		return 0
	}
	path, content, ok := newComponentContent(payload)
	if !ok {
		return 0
	}
	if reason := a11yViolation(path, content, payload.CWD); reason != "" {
		return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny, reason)
	}
	return 0
}

// newComponentContent returns content only when the target is a new component
// owned by a detected stack. Any uncertainty is an allow (fail open).
func newComponentContent(payload *hookproto.Payload) (string, string, bool) {
	if payload == nil || (payload.ToolName != "Write" && payload.ToolName != "Edit" && payload.ToolName != "MultiEdit" && payload.ToolName != "NotebookEdit") {
		return "", "", false
	}
	input := payload.WriteInput()
	path := input.FilePath
	if payload.ToolName == "NotebookEdit" {
		path = input.NotebookPath
	}
	if path == "" {
		return "", "", false
	}
	root := stackRepositoryRoot(payload.CWD)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", "", false
	}
	if _, err := os.Stat(path); err == nil {
		// Existing-file edits are outside the contract, including edits whose
		// replacement happens to contain a violation.
		return "", "", false
	} else if !os.IsNotExist(err) {
		return "", "", false
	}

	content, ok := postEditContent(payload, path)
	if !ok || !isOwnedComponent(root, path) {
		return "", "", false
	}
	return path, content, true
}

func postEditContent(payload *hookproto.Payload, path string) (string, bool) {
	input := payload.WriteInput()
	switch payload.ToolName {
	case "Write":
		return input.Content, true
	case "Edit":
		// Some hosts use an empty old_string to create a file through Edit.
		if input.OldString == "" && input.NewString != "" {
			return input.NewString, true
		}
		return "", false
	case "MultiEdit":
		if len(input.Edits) == 1 && input.Edits[0].OldString == "" {
			return input.Edits[0].NewString, true
		}
		return "", false
	case "NotebookEdit":
		if input.NewSource != "" {
			return input.NewSource, true
		}
		return "", false
	default:
		return "", false
	}
}

func isOwnedComponent(root, path string) bool {
	plugin := pluginRoot("")
	packs, err := stack.LoadPacks(plugin)
	if err != nil {
		return false
	}
	repo, err := stack.DetectRepository(root, packs)
	if err != nil {
		return false
	}
	owner, ok := repo.Owner(path)
	if !ok {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	match := lens.NewPackMatcher(owner.Pack)
	if len(match.Problems()) != 0 {
		return false
	}
	routed := match.Route(filepath.ToSlash(rel), lens.Untracked)
	for _, group := range routed.Groups {
		if group == "components" {
			return true
		}
	}
	return false
}

var (
	hexColour   = regexp.MustCompile(`(?i)(^|[^[:alnum:]_])#[0-9a-f]{3,8}(?:[^[:alnum:]_]|$)`)
	layoutStyle = regexp.MustCompile(`(?is)style\s*=\s*\{\{[^}]*\b(display|position|width|height|margin|padding|gap|flex|grid|top|right|bottom|left|inset|alignItems|justifyContent)\s*:`)
	buttonTag   = regexp.MustCompile(`(?is)<button\b[^>]*>`)
	nameAttr    = regexp.MustCompile(`(?is)\b(aria-label|aria-labelledby|title)\s*=\s*["'][^"']+["']`)
)

func componentViolation(path, content, cwd string) string {
	base := strings.ToLower(filepath.Base(path))
	if !strings.Contains(base, "token") && !strings.Contains(base, "theme") && hexColour.MatchString(content) {
		return "component-gate precondition fired: the new component contains a raw hex colour outside a token file. Move the colour to the stack's token/theme file and reference its semantic token."
	}
	if layoutStyle.MatchString(content) {
		return "component-gate precondition fired: the new component uses an inline layout style. Replace layout properties in style={{...}} with the stack's utility, class, or CSS rule."
	}
	for _, tag := range buttonTag.FindAllStringIndex(content, -1) {
		opening := content[tag[0]:tag[1]]
		if hasAccessibleAttribute(opening) {
			continue
		}
		end := strings.Index(strings.ToLower(content[tag[1]:]), "</button>")
		if end >= 0 && strings.TrimSpace(content[tag[1]:tag[1]+end]) != "" {
			continue
		}
		return "component-gate precondition fired: the new <button> has no accessible name. Add visible button text, aria-label, or aria-labelledby."
	}
	if strings.Contains(content, "dangerouslySetInnerHTML") || regexp.MustCompile(`(?i)\bv-html\b`).MatchString(content) {
		if !regexp.MustCompile(`(?i)review\s*[:\-]|review\s+note|security\s+review`).MatchString(content) {
			return "component-gate precondition fired: the new component uses dangerouslySetInnerHTML/v-html without a review note. Add a nearby review note documenting why the HTML is trusted, or render escaped content instead."
		}
	}
	return ""
}

func hasAccessibleAttribute(tag string) bool {
	return nameAttr.MatchString(tag)
}

var openingTag = regexp.MustCompile(`(?is)<\s*([a-z][a-z0-9-]*)\b[^>]*>`)
var roleAttr = regexp.MustCompile(`(?is)\brole\s*=\s*["'][^"']+["']`)
var clickAttr = regexp.MustCompile(`(?is)\bonClick\s*=`)

func a11yViolation(path, content, cwd string) string {
	_ = cwd
	for _, match := range openingTag.FindAllStringSubmatchIndex(content, -1) {
		tag := strings.ToLower(content[match[2]:match[3]])
		opening := content[match[0]:match[1]]
		if tag == "input" && regexp.MustCompile(`(?i)\btype\s*=\s*["']hidden["']`).MatchString(opening) {
			continue
		}
		interactive := tag == "button" || tag == "a" || tag == "input" || tag == "textarea" || tag == "select" || tag == "summary"
		if roleAttr.MatchString(opening) || clickAttr.MatchString(opening) || interactive {
			if hasAccessibleAttribute(opening) || hasNamedBody(content, match[0], match[1], tag) {
				continue
			}
			return fmt.Sprintf("a11y-static precondition fired: the new interactive <%s> has no accessible name. Add visible text, aria-label, or aria-labelledby.", tag)
		}
	}
	return ""
}

func hasNamedBody(content string, start, end int, tag string) bool {
	if end > len(content) || strings.HasSuffix(strings.TrimSpace(content[start:end]), "/>") {
		return false
	}
	rest := content[end:]
	close := strings.Index(strings.ToLower(rest), "</"+tag+">")
	if close < 0 {
		return false
	}
	return strings.TrimSpace(rest[:close]) != ""
}
