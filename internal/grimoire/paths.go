package grimoire

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Paths owns every filesystem location used by the command. Environment
// overrides keep tests and automation away from a user's real homes.
type Paths struct {
	Home         string
	ConfigHome   string
	ClaudeHome   string
	OpenCodeHome string
	CodexHome    string
	Repo         string
	Output       string
	Familiar     string
}

func PathsFromEnv() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("find home directory: %w", err)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		config = filepath.Join(home, ".config")
	}

	p := Paths{
		Home:         home,
		ConfigHome:   envOr("GRIMOIRE_HOME", filepath.Join(config, "grimoire")),
		ClaudeHome:   envOr("GRIMOIRE_CLAUDE_HOME", filepath.Join(home, ".claude")),
		OpenCodeHome: envOr("GRIMOIRE_OPENCODE_HOME", filepath.Join(config, "opencode")),
		CodexHome:    envOr("GRIMOIRE_CODEX_HOME", filepath.Join(home, ".codex")),
		Repo:         os.Getenv("GRIMOIRE_REPO"),
		Output:       os.Getenv("GRIMOIRE_OUTPUT"),
	}
	return p, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func (p Paths) Binding() string { return filepath.Join(p.ConfigHome, "skills") }

// CatalogRoot is the centrally managed catalog destination for one resource kind.
func (p Paths) CatalogRoot(kind ResourceKind) string {
	return filepath.Join(p.ConfigHome, kind.Plural())
}

// BindingsFile stores repositories and their explicitly selected skills.
// Binding is the directory of per-skill symlinks managed from that manifest.
func (p Paths) BindingsFile() string { return filepath.Join(p.ConfigHome, "bindings.json") }

func (p Paths) BindingMutationFile() string {
	return filepath.Join(p.ConfigHome, "binding-mutation.json")
}

func (p Paths) FamiliarFile() string { return filepath.Join(p.ConfigHome, "familiar.json") }

func (p Paths) ConfigFile() string { return filepath.Join(p.ConfigHome, "config.json") }

func (p Paths) OwnershipFile() string { return filepath.Join(p.ConfigHome, "ownership.json") }

// Libraries returns every bound library, with the primary (write target)
// first. A legacy installation with only the skills symlink is read without
// requiring a migration command.
func (p Paths) Libraries() ([]string, error) {
	if p.Repo != "" {
		root, err := absolute(p.Repo)
		if err != nil {
			return nil, err
		}
		return []string{root}, nil
	}

	bindings, err := configuredBindings(p)
	if err != nil {
		return nil, err
	}
	if len(bindings) == 0 {
		return nil, noLibraryBoundError()
	}
	roots := make([]string, len(bindings))
	for index, binding := range bindings {
		roots[index] = binding.Path
	}
	return roots, nil
}

var errNoLibraryBound = errors.New("no skills are bound and no hooks are bound; go to a Git repository containing SKILL.md or hooks/**/HOOK.md and run grimoire bind")

func noLibraryBoundError() error { return errNoLibraryBound }

// Library returns the primary bound folder. GRIMOIRE_REPO remains useful for
// automation.
func (p Paths) Library() (string, error) {
	roots, err := p.Libraries()
	if err != nil {
		return "", err
	}
	return roots[0], nil
}

func (p Paths) RepoSkills() (string, error) {
	roots, err := p.SkillsRoots()
	if err != nil {
		return "", err
	}
	return roots[0], nil
}

func (p Paths) SkillsRoots() ([]string, error) {
	if p.Repo != "" {
		root, err := absolute(p.Repo)
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(filepath.Join(root, "skills")); err == nil && info.IsDir() {
			return []string{filepath.Join(root, "skills")}, nil
		}
		return []string{root}, nil
	}
	bindings, err := configuredBindings(p)
	if err != nil {
		return nil, err
	}
	if len(bindings) == 0 {
		return nil, noLibraryBoundError()
	}
	roots := make([]string, len(bindings))
	for index, binding := range bindings {
		root := filepath.Join(binding.Path, "skills")
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			root = binding.Path
		}
		roots[index] = root
	}
	return roots, nil
}

func (p Paths) OutputDir() (string, error) {
	if p.Output != "" {
		return p.Output, nil
	}
	root, err := p.Library()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "output"), nil
}

func (p Paths) SkillsHomes() []string {
	return p.ResourceHomes(SkillKind)
}

func (p Paths) HooksHomes() []string { return p.ResourceHomes(HookKind) }

func (p Paths) ResourceHomes(kind ResourceKind) []string {
	for _, familiar := range familiarMetadata {
		if familiar.name == p.Familiar {
			return []string{familiar.resourceHome(p, kind)}
		}
	}
	return nil
}

func (p Paths) KnownSkillsHomes() []string {
	return p.KnownResourceHomes(SkillKind)
}

func (p Paths) KnownHooksHomes() []string { return p.KnownResourceHomes(HookKind) }

func (p Paths) KnownResourceHomes(kind ResourceKind) []string {
	seen := map[string]bool{}
	found := make([]string, 0, len(familiarMetadata))
	for _, familiar := range familiarMetadata {
		root := familiar.home(p)
		if root == "" {
			continue
		}
		candidate := filepath.Clean(filepath.Join(root, kind.Plural()))
		if !seen[candidate] {
			seen[candidate] = true
			found = append(found, candidate)
		}
	}
	return found
}

func absolute(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", path, err)
	}
	return filepath.Clean(abs), nil
}
