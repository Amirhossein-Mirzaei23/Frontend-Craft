package cli

import (
	"embed"
	"fmt"
	"strings"
)

// The templates the plugin writes when a spec starts.
//
//go:embed templates/spec.md templates/scenarios.md templates/tasks.md templates/log.md
var templateFS embed.FS

// templateData are the values a template is rendered with.
type templateData struct {
	Title      string
	Key        string
	Route      string
	Risk       string
	Date       string
	Checkpoint string
}

// renderTemplate fills a template.
//
// The templates are plain text with {name} placeholders, not text/template:
// the spec format is a contract with the developer, and a template engine
// would put its own syntax in the developer's way.
func renderTemplate(name string, data templateData) (string, error) {
	raw, err := templateFS.ReadFile("templates/" + name)
	if err != nil {
		return "", fmt.Errorf("the template %s is missing: %w", name, err)
	}

	text := string(raw)
	replacer := strings.NewReplacer(
		"{title}", data.Title,
		"{key}", data.Key,
		"{route}", data.Route,
		"{risk}", data.Risk,
		"{date}", data.Date,
		"{checkpoint}", data.Checkpoint,
	)
	return replacer.Replace(text), nil
}
