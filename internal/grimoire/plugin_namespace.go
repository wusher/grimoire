package grimoire

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

const maxPluginManifestSize = 1 << 20

var pluginNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// pluginNamespace finds the nearest .claude-plugin/plugin.json from dir up to
// and including repositoryRoot. The nearest manifest decides; when it is bad,
// the namespace is empty and problem holds a warning message.
func pluginNamespace(dir, repositoryRoot string) (namespace, problem string) {
	current := filepath.Clean(dir)
	root := filepath.Clean(repositoryRoot)
	rel, relErr := filepath.Rel(root, current)
	inside := relErr == nil && (rel == "." || safeRelative(rel))
	for {
		dir := filepath.Join(current, ".claude-plugin")
		manifest := filepath.Join(dir, "plugin.json")
		dirInfo, dirErr := os.Lstat(dir)
		if dirErr == nil || !os.IsNotExist(dirErr) {
			name, reason := "", ""
			if dirErr != nil || dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
				reason = ".claude-plugin must be a real folder"
			} else if _, err := os.Lstat(manifest); err == nil || !os.IsNotExist(err) {
				name, reason = readPluginName(manifest)
			} else {
				goto next
			}
			if reason != "" {
				shown := manifest
				if rel, relErr := filepath.Rel(root, manifest); inside && relErr == nil {
					shown = rel
				}
				return "", fmt.Sprintf("%s: %s. Its skills get no plugin namespace.", shown, reason)
			}
			return name, ""
		}
	next:
		if !inside || current == root {
			return "", ""
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", ""
		}
		current = parent
	}
}

func readPluginName(path string) (name, reason string) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", "cannot be read"
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", "must be a regular non-symlink file"
	}
	file, err := os.Open(path)
	if err != nil {
		return "", "cannot be read"
	}
	defer func() { _ = file.Close() }()
	body, err := io.ReadAll(io.LimitReader(file, maxPluginManifestSize+1))
	if err != nil {
		return "", "cannot be read"
	}
	if len(body) > maxPluginManifestSize {
		return "", "is too large"
	}
	return parsePluginName(body)
}

func parsePluginName(body []byte) (name, reason string) {
	var manifest map[string]any
	if err := json.Unmarshal(body, &manifest); err != nil {
		return "", "is not valid JSON"
	}
	value, ok := manifest["name"].(string)
	if !ok || !pluginNamePattern.MatchString(value) {
		return "", "needs a name of 1 to 64 letters, digits, '-', '_' or '.'"
	}
	return value, ""
}

func collectBadPlugins(skills []Skill) []string {
	seen := map[string]bool{}
	var out []string
	for _, skill := range skills {
		if skill.namespaceProblem != "" && !seen[skill.namespaceProblem] {
			seen[skill.namespaceProblem] = true
			out = append(out, skill.namespaceProblem)
		}
	}
	sort.Strings(out)
	return out
}
