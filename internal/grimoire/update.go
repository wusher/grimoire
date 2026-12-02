package grimoire

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// ChangedResource is one bound skill or hook touched by an update.
type ChangedResource struct {
	Name  string
	Hook  bool
	Files []string
}

// checkRepository fetches and describes the pending update. It changes
// neither the worktree nor any link or binding.
func checkRepository(repository BoundRepository) RefreshResult {
	before, target, early := fetchRepository(repository.Path, func(before, target string) error {
		return preflightHookUpdate(repository, before, target)
	})
	if early != nil {
		return *early
	}
	result := RefreshResult{Repo: repository.Path, Status: CurrentBranch, Message: "already up to date", before: before, after: before}
	if before != target {
		if _, err := gitOutput(repository.Path, "merge-base", "--is-ancestor", before, target); err != nil {
			return RefreshResult{Repo: repository.Path, Status: RefreshFailed, Message: "not fast-forward; left alone", before: before}
		}
		result.Status = Pulled
		result.Message = fmt.Sprintf("would update %s to %s", shortRevision(before), shortRevision(target))
		result.after = target
		describeUpdate(&result, repository, before, target)
	}
	return result
}

// describeUpdate records the commit range, count and changed bound resources.
func describeUpdate(result *RefreshResult, repository BoundRepository, before, after string) {
	if before == "" || after == "" || before == after {
		return
	}
	result.Range = shortRevision(before) + ".." + shortRevision(after)
	if count, err := gitOutput(repository.Path, "rev-list", "--count", before+".."+after); err == nil {
		result.Commits, _ = strconv.Atoi(count)
	}
	output, err := gitOutput(repository.Path, "-c", "core.quotepath=false", "diff", "--name-only", "-z", "--no-renames", before, after, "--")
	if err != nil || output == "" {
		return
	}
	files := strings.Split(strings.TrimRight(output, "\x00"), "\x00")
	result.Resources = changedResources(repository, before, after, files)
}

func changedResources(repository BoundRepository, before, after string, files []string) []ChangedResource {
	index := map[string]int{}
	var found []ChangedResource
	for _, file := range files {
		name, hook, ok := owningResource(repository, before, after, file)
		if !ok {
			continue
		}
		key := name
		position, seen := index[key]
		if !seen {
			position = len(found)
			index[key] = position
			found = append(found, ChangedResource{Name: name, Hook: hook})
		}
		found[position].Files = append(found[position].Files, file)
	}
	return found
}

// owningResource finds the nearest ancestor directory holding a skill or hook
// marker in either revision, limited to the repository's bound selection.
func owningResource(repository BoundRepository, before, after, file string) (string, bool, bool) {
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(file)))
	for dir != "." && dir != "/" && dir != "" {
		for _, revision := range []string{after, before} {
			for _, kind := range []ResourceKind{SkillKind, HookKind} {
				marker := dir + "/" + kind.Marker()
				if _, objectType, exists, err := gitTreeEntry(repository.Path, revision, marker); err != nil || !exists || objectType != "blob" {
					continue
				}
				if kind == HookKind {
					clean, err := validateHookRelative(dir)
					if err != nil || !selected(repository.Hooks, clean) {
						continue
					}
					return "hook:" + strings.TrimPrefix(clean, "hooks/"), true, true
				}
				if !selected(repository.Skills, dir) {
					continue
				}
				return dir, false, true
			}
		}
		dir = filepath.ToSlash(filepath.Dir(filepath.FromSlash(dir)))
	}
	return "", false, false
}

// selected is true when a repository binds the whole library (no explicit
// selection) or lists rel. A renamed resource matches by its old path too, so
// it appears in the report that applies the rename.
func selected(list []string, rel string) bool {
	if len(list) == 0 {
		return true
	}
	for _, item := range list {
		if filepath.ToSlash(item) == rel {
			return true
		}
	}
	return false
}

// selectRepositories narrows the bound repositories to the one a RESOURCE or
// REPO selector names. An empty selector keeps all of them.
func (c *CLI) selectRepositories(repositories []BoundRepository, selector string) ([]BoundRepository, error) {
	if selector == "" {
		return repositories, nil
	}
	if abs, err := absolute(selector); err == nil {
		for _, repository := range repositories {
			if samePath(repository.Path, abs) || repository.Path == abs {
				return []BoundRepository{repository}, nil
			}
		}
	}
	var named []BoundRepository
	for _, repository := range repositories {
		if filepath.Base(repository.Path) == selector || shortPath(repository.Path, c.Paths.Home) == selector {
			named = append(named, repository)
		}
	}
	if len(named) == 1 {
		return named, nil
	}
	if len(named) > 1 {
		return nil, fmt.Errorf("%s names more than one repository; use its full path", selector)
	}
	catalog, err := LoadCatalog(c.Paths)
	if err != nil {
		return nil, err
	}
	resource, err := catalog.Find(selector)
	if err != nil {
		return nil, err
	}
	if resource != nil {
		for _, repository := range repositories {
			if samePath(repository.Path, resource.Repository) || repository.Path == resource.Repository {
				return []BoundRepository{repository}, nil
			}
		}
	}
	return nil, fmt.Errorf("no bound resource or repository called %s", selector)
}

func (c *CLI) update(args []string) (int, error) {
	check := false
	selector := ""
	for _, arg := range args {
		switch {
		case arg == "--check":
			check = true
		case strings.HasPrefix(arg, "--"):
			return 1, fmt.Errorf("unknown update option %s", arg)
		case selector != "":
			return 1, fmt.Errorf("update accepts at most one RESOURCE or REPO")
		default:
			selector = arg
		}
	}
	repositories, err := BoundRepositories(c.Paths)
	if err != nil {
		return 1, err
	}
	repositories, err = c.selectRepositories(repositories, selector)
	if err != nil {
		return 1, err
	}
	results := make([]RefreshResult, 0, len(repositories))
	failed := false
	for _, repository := range repositories {
		result := UpdateRepository(c.Paths, repository, check)
		if !check {
			c.reviewHooks(&result)
		}
		results = append(results, result)
		if result.Status == RefreshFailed {
			failed = true
		}
	}
	c.showRefresh(results)
	if failed {
		return 1, nil
	}
	return 0, nil
}

func commitSummary(result RefreshResult) string {
	if result.Commits == 0 {
		return ""
	}
	return fmt.Sprintf("%d commit%s %s", result.Commits, plural(result.Commits), result.Range)
}

func resourceSummary(resource ChangedResource) string {
	kind := "skill"
	if resource.Hook {
		kind = "hook"
	}
	return fmt.Sprintf("changed %s %s: %s", kind, strings.TrimPrefix(resource.Name, "hook:"), strings.Join(resource.Files, ", "))
}

// color paints changed hooks red: they run code, so an update to one deserves
// a second look. Changed skills stay cyan.
func (r ChangedResource) color() Color {
	if r.Hook {
		return Red
	}
	return Cyan
}
