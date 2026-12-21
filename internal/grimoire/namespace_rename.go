package grimoire

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// namespaceChange describes one outcome of the namespace rename step.
type namespaceChange struct {
	Action  string
	Name    string
	Message string
	Home    string
}

// namespaceResult holds what the namespace step wants to do. A rename with
// drop set removes a stale old link because the new name already is an owned
// link to the same source.
type namespaceResult struct {
	renames []installedRename
	changes []namespaceChange
	// staleCatalog maps older catalog link names to their source.
	staleCatalog map[string]string
}

// namespaceRenames finds owned skill links that carry a name other than the
// current link name of their source (an older bare name, or an older plugin
// name). wantName returns the link name for a source directory. It reads the
// disk only; it changes nothing.
func namespaceRenames(paths Paths, ownership ownershipState, sources []string, wantName func(source string) (link, selector string)) namespaceResult {
	var result namespaceResult
	for _, source := range sources {
		want, selector := wantName(source)
		for _, home := range paths.KnownResourceHomes(SkillKind) {
			result.scanHome(ownership, home, source, want, func() string { return resolvingSelector(paths, source, selector) })
		}
		result.dropStaleCatalogLinks(paths, source, want)
	}
	return result
}

func (result *namespaceResult) scanHome(ownership ownershipState, home, source, want string, selector func() string) {
	entries, err := os.ReadDir(home)
	if err != nil {
		return
	}
	newLink := filepath.Join(home, want)
	for _, entry := range entries {
		oldName := entry.Name()
		if oldName == want || entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		oldLink := filepath.Join(home, oldName)
		actual, err := linkTarget(oldLink)
		if err != nil || !samePath(actual, source) {
			continue
		}
		if !ownershipProves(ownership, oldLink) {
			folder := filepath.Base(source)
			if want == folder || (oldName != folder && !strings.HasSuffix(oldName, "-"+folder)) {
				continue // no rename is pending, or an alias Grimoire never makes
			}
			result.changes = append(result.changes, namespaceChange{
				Action: "skipped", Name: oldName, Home: home,
				Message: fmt.Sprintf("not created by Grimoire; cast %s to use the new name", selector()),
			})
			continue
		}
		snapshot, err := snapshotSymlink(oldLink)
		if err != nil {
			continue
		}
		rename := installedRename{home: home, oldLink: oldLink, newLink: newLink, newSource: source, snapshot: snapshot}
		renamed := namespaceChange{Action: "renamed", Name: oldName, Message: "to " + want, Home: home}
		_, lstatErr := os.Lstat(newLink)
		switch {
		case lstatErr == nil:
			existing, tErr := linkTarget(newLink)
			if tErr == nil && samePath(existing, source) && ownershipProves(ownership, newLink) {
				rename.drop = true
				result.renames = append(result.renames, rename)
				result.changes = append(result.changes, renamed)
				continue
			}
			result.changes = append(result.changes, namespaceChange{
				Action: "clash", Name: want, Home: home,
				Message: fmt.Sprintf("name already used by a link Grimoire does not own; left %s alone", oldName),
			})
		case os.IsNotExist(lstatErr):
			rename.drop = result.planned(newLink)
			result.renames = append(result.renames, rename)
			result.changes = append(result.changes, renamed)
		}
	}
}

func (result *namespaceResult) planned(newLink string) bool {
	for _, rename := range result.renames {
		if !rename.drop && rename.newLink == newLink {
			return true
		}
	}
	return false
}

// pluginNamespaceAtRevision reads the plugin namespace of a resource directory
// from a git revision, so `update --check` sees a manifest the worktree does
// not have yet.
func pluginNamespaceAtRevision(repository, revision, rel string) string {
	current := filepath.ToSlash(filepath.Clean(rel))
	for {
		spec := revision + ":" + current + "/.claude-plugin/plugin.json"
		if current == "." {
			spec = revision + ":.claude-plugin/plugin.json"
		}
		if body, err := gitOutput(repository, "show", spec); err == nil {
			name, reason := parsePluginName([]byte(body))
			if reason != "" {
				return ""
			}
			return name
		}
		if current == "." {
			return ""
		}
		current = filepath.ToSlash(filepath.Dir(current))
	}
}

// dropStaleCatalogLinks records catalog links that still carry an older name
// for source. The binding mutation adds the link with the current name.
func (result *namespaceResult) dropStaleCatalogLinks(paths Paths, source, want string) {
	root := paths.CatalogRoot(SkillKind)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		link := filepath.Join(root, entry.Name())
		if entry.Name() == want || entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		if actual, err := linkTarget(link); err != nil || !samePath(actual, source) {
			continue
		}
		if result.staleCatalog == nil {
			result.staleCatalog = map[string]string{}
		}
		result.staleCatalog[entry.Name()] = source
	}
}

func (result *namespaceResult) mergeStale(other namespaceResult) {
	for name, source := range other.staleCatalog {
		if result.staleCatalog == nil {
			result.staleCatalog = map[string]string{}
		}
		result.staleCatalog[name] = source
	}
}

// resolvingSelector returns selector when it names only the skill at source in
// the catalog. When two bound skills share the plugin and skill name it returns
// the skill:<repo path> selector of source, as ambiguityHint does.
func resolvingSelector(paths Paths, source, selector string) string {
	catalog, err := LoadCatalog(paths)
	if err != nil {
		return selector
	}
	matches := catalog.selectorMatches(parseResourceSelector(selector), nil)
	if len(matches) < 2 {
		return selector
	}
	for _, index := range matches {
		if samePath(catalog.Skills[index].Dir, source) {
			return catalog.Skills[index].Selector()
		}
	}
	return selector
}
