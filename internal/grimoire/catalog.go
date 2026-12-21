package grimoire

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Catalog struct {
	Root    string
	Roots   []string
	Homes   []string
	Skills  []Skill
	TooDeep []string
	// Unsafe lists hook sources skipped because they failed use-time validation.
	Unsafe []string
	// BadPlugins lists warnings for unusable .claude-plugin/plugin.json files.
	BadPlugins []string
	repoRoot   string
	Clashes    map[string][]Skill
}

func LoadCatalog(paths Paths) (Catalog, error) {
	catalog, err := loadCatalog(paths)
	if err != nil {
		return catalog, err
	}
	for index := range catalog.Skills {
		catalog.Skills[index].hookActive = HookRegistered(paths, catalog.Skills[index])
	}
	return catalog, nil
}

func loadCatalog(paths Paths) (Catalog, error) {
	if paths.Repo != "" {
		roots, err := paths.SkillsRoots()
		if err != nil {
			return Catalog{}, err
		}
		repository, err := absolute(paths.Repo)
		if err != nil {
			return Catalog{}, err
		}
		catalog := Catalog{Root: roots[0], Roots: roots, Homes: paths.SkillsHomes(), Clashes: map[string][]Skill{}, repoRoot: repository}
		for _, root := range roots {
			if _, err := os.Stat(root); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return Catalog{}, fmt.Errorf("read skills directory: %w", err)
			}
			if err := catalog.walk(root, root, 0, SkillKind, paths.SkillsHomes()); err != nil {
				return Catalog{}, err
			}
		}
		hooksRoot := filepath.Join(repository, "hooks")
		if info, statErr := os.Lstat(hooksRoot); statErr == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			if err := catalog.walkAll(hooksRoot, HookKind, paths.HooksHomes()); err != nil {
				return Catalog{}, err
			}
		} else if statErr == nil {
			return Catalog{}, fmt.Errorf("hooks root %s must be a real directory", hooksRoot)
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return Catalog{}, fmt.Errorf("read hooks directory: %w", statErr)
		}
		catalog.finish()
		return catalog, nil
	}

	bindings, err := configuredBindings(paths)
	if err != nil {
		return Catalog{}, err
	}
	if len(bindings) == 0 {
		return Catalog{}, noLibraryBoundError()
	}
	root := filepath.Join(bindings[0].Path, "skills")
	catalog := Catalog{Root: root, Homes: paths.SkillsHomes(), Clashes: map[string][]Skill{}}
	for _, binding := range bindings {
		catalog.Roots = append(catalog.Roots, binding.Path)
		for _, selection := range []struct {
			kind  ResourceKind
			paths []string
			homes []string
		}{{SkillKind, binding.Skills, paths.SkillsHomes()}, {HookKind, binding.Hooks, paths.HooksHomes()}} {
			for _, rel := range selection.paths {
				dir := filepath.Join(binding.Path, rel)
				exists, markerErr := resourceMarker(filepath.Join(dir, selection.kind.Marker()), selection.kind)
				if markerErr != nil {
					if selection.kind == HookKind {
						catalog.Unsafe = append(catalog.Unsafe, fmt.Sprintf("%s: %v", dir, markerErr))
						continue
					}
					return Catalog{}, fmt.Errorf("read %s %s: %w", selection.kind.Name(), dir, markerErr)
				}
				if !exists {
					continue
				}
				if selection.kind == HookKind {
					if err := validateHookSelection(binding.Path, rel, true); err != nil {
						catalog.Unsafe = append(catalog.Unsafe, fmt.Sprintf("%s: %v", dir, err))
						continue
					}
				}
				catalog.Skills = append(catalog.Skills, readResource(dir, binding.Path, binding.Path, selection.homes, selection.kind))
			}
		}
	}
	catalog.finish()
	return catalog, nil
}

func (c *Catalog) walkAll(root string, kind ResourceKind, homes []string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if entry.Name() != kind.Marker() {
			return nil
		}
		exists, markerErr := resourceMarker(path, kind)
		if markerErr != nil {
			if kind == HookKind {
				c.Unsafe = append(c.Unsafe, fmt.Sprintf("%s: %v", filepath.Dir(path), markerErr))
				return nil
			}
			return markerErr
		}
		if !exists {
			return nil
		}
		dir := filepath.Dir(path)
		if !samePath(dir, root) {
			if kind == HookKind {
				rel, relErr := filepath.Rel(filepath.Dir(root), dir)
				if relErr != nil {
					return relErr
				}
				if err := validateHookSelection(filepath.Dir(root), rel, true); err != nil {
					c.Unsafe = append(c.Unsafe, fmt.Sprintf("%s: %v", dir, err))
					return nil
				}
			}
			c.Skills = append(c.Skills, readResource(dir, filepath.Dir(root), c.repositoryRoot(filepath.Dir(root)), homes, kind))
		}
		return nil
	})
}

func (c *Catalog) repositoryRoot(fallback string) string {
	if c.repoRoot != "" {
		return c.repoRoot
	}
	return fallback
}

func (c *Catalog) finish() {
	sort.SliceStable(c.Skills, func(i, j int) bool {
		if c.Skills[i].Name == c.Skills[j].Name {
			if c.Skills[i].Kind != c.Skills[j].Kind {
				return c.Skills[i].Kind.Name() < c.Skills[j].Kind.Name()
			}
			return c.Skills[i].RepoPath() < c.Skills[j].RepoPath()
		}
		return c.Skills[i].Name < c.Skills[j].Name
	})
	sort.Strings(c.TooDeep)
	c.BadPlugins = collectBadPlugins(c.Skills)
	byName := map[string][]Skill{}
	for _, skill := range c.Skills {
		key := skill.Kind.Name() + ":" + skill.LinkName()
		byName[key] = append(byName[key], skill)
	}
	for name, skills := range byName {
		if len(skills) > 1 {
			key := name
			if skills[0].Kind == SkillKind {
				key = skills[0].LinkName()
			}
			c.Clashes[key] = skills
		}
	}
}

func (c Catalog) Owns(path string) bool {
	for _, skill := range c.Skills {
		if samePath(path, skill.Dir) {
			return true
		}
	}
	return false
}

func (c *Catalog) walk(root, dir string, depth int, kind ResourceKind, homes []string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("scan %s: %w", dir, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		marker := filepath.Join(path, kind.Marker())
		exists, markerErr := resourceMarker(marker, kind)
		if markerErr != nil {
			return fmt.Errorf("inspect %s marker %s: %w", kind.Name(), marker, markerErr)
		}
		if exists {
			if depth > 1 {
				c.TooDeep = append(c.TooDeep, relative(root, path))
			} else {
				c.Skills = append(c.Skills, readResource(path, root, c.repositoryRoot(root), homes, kind))
			}
			continue
		}
		if depth < 1 {
			if err := c.walk(root, path, depth+1, kind, homes); err != nil {
				return err
			}
			continue
		}
		err := filepath.WalkDir(path, func(found string, item fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if item.Name() == kind.Marker() {
				exists, markerErr := resourceMarker(found, kind)
				if markerErr != nil {
					return markerErr
				}
				if exists {
					c.TooDeep = append(c.TooDeep, relative(root, filepath.Dir(found)))
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func relative(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return rel
}

func (c Catalog) Find(name string) (*Skill, error) {
	sel := parseResourceSelector(name)
	if sel.qualified {
		matches := c.selectorMatches(sel, &sel.kind)
		if len(matches) > 0 {
			return c.resolveSelector(name, matches)
		}
	}
	return c.resolveSelector(name, c.selectorMatches(resourceSelector{value: name}, nil))
}

// resourceSelector is a parsed selector: [skill:|hook:][namespace:]name-or-path.
type resourceSelector struct {
	kind      ResourceKind
	namespace string
	value     string
	qualified bool
}

func (c Catalog) selectorMatches(sel resourceSelector, kind *ResourceKind) []int {
	return indexesOf(c.Skills, sel, kind)
}

func indexesOf(resources []Skill, sel resourceSelector, kind *ResourceKind) []int {
	var paths []int
	for index, resource := range resources {
		if (kind == nil || resource.Kind == *kind) && (sel.namespace == "" || resource.Namespace == sel.namespace) && resource.RepoPath() == normalizeResourceSelector(resource.Kind, sel.value) {
			paths = append(paths, index)
		}
	}
	if len(paths) > 0 {
		return paths
	}
	var names []int
	for index, resource := range resources {
		if (kind == nil || resource.Kind == *kind) && resource.Name == sel.value && (sel.namespace == "" || resource.Namespace == sel.namespace) {
			names = append(names, index)
		}
	}
	return names
}

// ambiguityHint lists the selectors that tell the matches apart.
func ambiguityHint(matches []Skill) string {
	names := make([]string, len(matches))
	for i, match := range matches {
		switch {
		case match.Kind == HookKind:
			names[i] = "hook:" + match.Name
		case match.Namespace != "":
			names[i] = match.QualifiedName()
		default:
			names[i] = match.Selector()
		}
	}
	sort.Strings(names)
	return strings.Join(names, " or ")
}

func (c Catalog) resolveSelector(raw string, matches []int) (*Skill, error) {
	if len(matches) == 0 {
		return nil, nil
	}
	if len(matches) > 1 {
		found := make([]Skill, len(matches))
		for i, index := range matches {
			found[i] = c.Skills[index]
		}
		return nil, fmt.Errorf("%s is ambiguous; use %s", raw, ambiguityHint(found))
	}
	return &c.Skills[matches[0]], nil
}

// parseResourceSelector accepts name, namespace:name, skill:name,
// skill:namespace:name and hook:name. Hooks have no namespace.
func parseResourceSelector(raw string) resourceSelector {
	kind, rest, qualified := SkillKind, raw, false
	if prefix, value, ok := strings.Cut(raw, ":"); ok {
		switch prefix {
		case "skill":
			kind, rest, qualified = SkillKind, value, true
		case "hook":
			return resourceSelector{kind: HookKind, value: normalizeResourceSelector(HookKind, value), qualified: true}
		}
	}
	namespace := ""
	if ns, value, ok := strings.Cut(rest, ":"); ok {
		namespace, rest, qualified = ns, value, true
	}
	return resourceSelector{kind: kind, namespace: namespace, value: normalizeResourceSelector(kind, rest), qualified: qualified}
}

func normalizeResourceSelector(kind ResourceKind, value string) string {
	if kind == HookKind {
		portable := strings.ReplaceAll(value, "\\", "/")
		return filepath.ToSlash(filepath.Clean(filepath.FromSlash(portable)))
	}
	return filepath.Clean(filepath.FromSlash(value))
}

func (c Catalog) Installed() []Skill {
	var found []Skill
	for _, skill := range c.Skills {
		if skill.Installed() {
			found = append(found, skill)
		}
	}
	return found
}

func (c Catalog) Available() []Skill {
	var found []Skill
	for _, skill := range c.Skills {
		if !skill.Installed() {
			found = append(found, skill)
		}
	}
	return found
}

// findByLinkName resolves an installed link name (which carries the plugin
// prefix for plugin skills) to its resource. It falls back to selector lookup.
func (c Catalog) findByLinkName(kind ResourceKind, name string) (*Skill, error) {
	var matches []int
	for index := range c.Skills {
		if c.Skills[index].Kind == kind && c.Skills[index].LinkName() == name {
			matches = append(matches, index)
		}
	}
	if len(matches) > 0 {
		return c.resolveSelector(kind.Name()+":"+name, matches)
	}
	return c.Find(kind.Name() + ":" + name)
}
