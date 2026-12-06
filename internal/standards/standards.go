// Package standards resolves the plugin's default standards and project overrides.
package standards

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Standard is one effective standard after project layering.
type Standard struct {
	Name       string
	Path       string
	Layer      string
	HumanOwned bool
	Content    string
}

// Resolve returns the effective standards from pluginRoot and repoRoot.
// Project files replace plugin files with the same logical name.
func Resolve(pluginRoot, repoRoot string) ([]Standard, error) {
	defaults, err := readLayer(filepath.Join(pluginRoot, "standards"), "plugin")
	if err != nil {
		return nil, err
	}
	project, err := readLayer(filepath.Join(repoRoot, "aidocs"), "project")
	if err != nil {
		return nil, err
	}

	effective := make(map[string]Standard, len(defaults)+len(project))
	for _, standard := range defaults {
		effective[standard.Name] = standard
	}
	for _, standard := range project {
		effective[standard.Name] = standard
	}

	result := make([]Standard, 0, len(effective))
	for _, standard := range effective {
		result = append(result, standard)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func readLayer(root, layer string) ([]Standard, error) {
	info, err := os.Stat(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s standards: %w", layer, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("read %s standards: %s is not a directory", layer, root)
	}

	var result []Standard
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		name, ok := logicalName(root, path)
		if !ok {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read standard %s: %w", path, err)
		}
		result = append(result, Standard{
			Name:       name,
			Path:       path,
			Layer:      layer,
			HumanOwned: strings.HasSuffix(nameWithSlash(root, path), ".human.md"),
			Content:    string(content),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func logicalName(root, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	switch {
	case strings.HasSuffix(rel, ".ai.md"):
		return strings.TrimSuffix(rel, ".ai.md"), true
	case strings.HasSuffix(rel, ".human.md"):
		return strings.TrimSuffix(rel, ".human.md"), true
	default:
		return "", false
	}
}

func nameWithSlash(root, path string) string {
	rel, _ := filepath.Rel(root, path)
	return filepath.ToSlash(rel)
}
