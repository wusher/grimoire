package grimoire

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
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
// neither the worktree nor any link or binding. Like a real update it finds a
// repository folder that moved beside the bound path and previews the
// renames, moves and link repairs the update would make.
func checkRepository(paths Paths, repository BoundRepository) RefreshResult {
	original := repository.Path
	var changes []RefreshChange
	catalog := map[string]bool{} // catalog links to repair, counted once per link
	info, statErr := os.Stat(repository.Path)
	pathExists := statErr == nil && info.IsDir()
	identityMismatch := pathExists && repository.Identity != "" && repositoryIdentity(repository.Path) != repository.Identity
	if !pathExists || identityMismatch {
		if moved := findMovedRepository(repository); moved != "" && paths.Repo == "" {
			changes = append(changes, RefreshChange{Action: "would move", Message: fmt.Sprintf("binding and catalog links from %s", shortPath(original, paths.Home))})
			changes = append(changes, previewMovedLinks(paths, repository, moved, catalog)...)
			repository.Path = moved
		} else if identityMismatch {
			return RefreshResult{Repo: original, Status: RefreshFailed, Message: "configured folder has a different repository identity; left alone"}
		}
	}
	before, target, early := fetchRepository(repository.Path, func(before, target string) error {
		return preflightHookUpdate(repository, before, target)
	})
	if early != nil {
		early.Changes = append(append(changes, early.Changes...), catalogChange(catalog)...)
		return *early
	}
	result := RefreshResult{Repo: repository.Path, Status: CurrentBranch, Message: "already up to date", before: before, after: before}
	result.Changes = changes
	if before != target {
		// Local ahead of upstream: the target is already contained in HEAD,
		// so there is nothing to pull and the result stays "up to date".
		ahead, err := gitIsAncestor(repository.Path, target, before)
		if err != nil {
			return gitCheckFailure(repository.Path, before, err)
		}
		if !ahead {
			behind, err := gitIsAncestor(repository.Path, before, target)
			if err != nil {
				return gitCheckFailure(repository.Path, before, err)
			}
			if !behind {
				return RefreshResult{Repo: repository.Path, Status: RefreshFailed, Message: "not fast-forward; left alone", before: before}
			}
			result.Status = Pulled
			result.Message = fmt.Sprintf("would update %s to %s", shortRevision(before), shortRevision(target))
			result.after = target
			describeUpdate(&result, repository, before, target)
		}
	}
	from := repository.Revision
	if from == "" {
		from = before
	}
	if from != "" && result.after != "" && from != result.after {
		if _, err := gitOutput(repository.Path, "merge-base", "--is-ancestor", from, result.after); err == nil {
			result.Changes = append(result.Changes, previewRenames(paths, repository, result.after, skillRenames(repository.Path, from, result.after), catalog)...)
		}
	}
	if paths.Repo == "" {
		var renames map[string]string
		if from != "" && result.after != "" && from != result.after {
			renames = skillRenames(repository.Path, from, result.after)
		}
		revision := ""
		if result.after != before {
			revision = result.after
		}
		result.Changes = append(result.Changes, previewNamespaceRenames(paths, repository, revision, renames)...)
	}
	result.Changes = append(result.Changes, catalogChange(catalog)...)
	return result
}

// previewNamespaceRenames describes, without writing, the owned skill links
// that move to a new plugin namespaced name. revision is the pending target;
// when empty the current worktree decides.
func previewNamespaceRenames(paths Paths, repository BoundRepository, revision string, renames map[string]string) []RefreshChange {
	ownership, _ := configuredOwnership(paths)
	slashRenames := map[string]string{}
	for from, to := range renames {
		slashRenames[filepath.ToSlash(from)] = filepath.ToSlash(to)
	}
	wants := map[string][2]string{}
	var sources []string
	for _, rel := range repository.Skills {
		key := filepath.ToSlash(filepath.Clean(rel))
		if _, renamed := slashRenames[key]; renamed {
			continue // previewRenames already covers a renamed folder
		}
		source := filepath.Join(repository.Path, filepath.FromSlash(rel))
		sources = append(sources, source)
		if revision == "" {
			link, selector := repoLinkAndSelector(repository.Path, rel)
			wants[source] = [2]string{link, selector}
		} else {
			ns := pluginNamespaceAtRevision(repository.Path, revision, rel)
			wants[source] = [2]string{linkNameFor(SkillKind, ns, filepath.Base(rel)), qualify(ns, filepath.Base(rel))}
		}
	}
	result := namespaceRenames(paths, ownership, sources, func(source string) (string, string) { return wants[source][0], wants[source][1] })
	var changes []RefreshChange
	for _, change := range result.changes {
		action := change.Action
		if action == "renamed" {
			action = "would rename"
		}
		changes = append(changes, RefreshChange{Action: action, Name: change.Name, Message: change.Message})
	}
	return changes
}

// gitIsAncestor reports whether ancestor is an ancestor of descendant. Only
// git's exit status 1 means "no"; any other failure is returned as an error.
func gitIsAncestor(repository, ancestor, descendant string) (bool, error) {
	_, err := gitOutput(repository, "merge-base", "--is-ancestor", ancestor, descendant)
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func gitCheckFailure(repository, before string, err error) RefreshResult {
	return RefreshResult{Repo: repository, Status: RefreshFailed, Message: "cannot compare with upstream; left alone: " + err.Error(), before: before}
}

// previewMovedLinks reports, without writing, the installed and catalog links
// a repository move would repoint.
func previewMovedLinks(paths Paths, repository BoundRepository, moved string, catalog map[string]bool) []RefreshChange {
	ownership, _ := configuredOwnership(paths)
	var changes []RefreshChange
	for _, resource := range repositoryResources(repository) {
		oldSource, newSource := filepath.Join(repository.Path, resource.path), filepath.Join(moved, resource.path)
		if renamed, err := installedResourceRenames(paths, ownership, moved, oldSource, newSource, resource.kind); err == nil {
			for _, change := range installedRenameChanges(renamed, paths.Home) {
				change.Action = "would repair"
				changes = append(changes, change)
			}
		}
		link := filepath.Join(paths.CatalogRoot(resource.kind), repoLinkName(resource.kind, moved, resource.path))
		if target, err := os.Readlink(link); err != nil || !samePath(resolveLink(link, target), newSource) {
			catalog[resource.kind.Name()+"\x00"+filepath.Base(link)] = true
		}
	}
	return changes
}

// catalogChange reports the distinct catalog links a check would repair.
func catalogChange(catalog map[string]bool) []RefreshChange {
	if len(catalog) == 0 {
		return nil
	}
	return []RefreshChange{{Action: "would repair", Message: fmt.Sprintf("%d catalog link%s", len(catalog), plural(len(catalog)))}}
}

// previewRenames mirrors repairRepositoryBinding for bound skills and hooks
// the update renames, but only describes the outcome.
func previewRenames(paths Paths, repository BoundRepository, revision string, renames map[string]string, catalog map[string]bool) []RefreshChange {
	if len(renames) == 0 {
		return nil
	}
	ownership, _ := configuredOwnership(paths)
	// skillRenames yields native paths; bindings store slash paths. Compare
	// and display slash paths so nested renames match on Windows too.
	slashRenames := make(map[string]string, len(renames))
	for from, to := range renames {
		slashRenames[filepath.ToSlash(from)] = filepath.ToSlash(to)
	}
	var changes []RefreshChange
	for _, resource := range repositoryResources(repository) {
		oldRel, kind := resource.path, resource.kind
		key := filepath.ToSlash(filepath.Clean(oldRel))
		if kind == HookKind {
			clean, err := validateHookRelative(oldRel)
			if err != nil {
				continue
			}
			oldRel, key = clean, "hook:"+clean
		}
		newRel, ok := slashRenames[key]
		if !ok {
			continue
		}
		oldRel = filepath.ToSlash(oldRel)
		oldName, newName := path.Base(oldRel), path.Base(newRel)
		moveOnly := oldName == newName
		catalogName := oldName
		if kind == SkillKind && revision != "" {
			newName = linkNameFor(kind, pluginNamespaceAtRevision(repository.Path, revision, newRel), newName)
			catalogName, _ = repoLinkAndSelector(repository.Path, oldRel)
		}
		if moveOnly {
			changes = append(changes, RefreshChange{Action: "would move", Name: oldName, Message: fmt.Sprintf("%s from %s to %s", kind.Name(), oldRel, newRel)})
		} else {
			message := "to " + newName
			if kind == HookKind {
				message = "hook to " + newName
			}
			changes = append(changes, RefreshChange{Action: "would rename", Name: oldName, Message: message})
		}
		oldSource, newSource := filepath.Join(repository.Path, oldRel), filepath.Join(repository.Path, newRel)
		if renamed, err := installedResourceRenamesPreview(paths, ownership, repository.Path, revision, newRel, oldSource, newSource, kind); err == nil {
			for _, change := range installedRenameChanges(renamed, paths.Home) {
				change.Action = "would repair"
				changes = append(changes, change)
			}
		}
		if _, err := os.Lstat(filepath.Join(paths.CatalogRoot(kind), catalogName)); err == nil {
			catalog[kind.Name()+"\x00"+catalogName] = true
		}
	}
	return changes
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
	result.New, result.Removed = resourceMembership(repository, before, after)
	output, err := gitOutput(repository.Path, "-c", "core.quotepath=false", "diff", "--name-only", "-z", "--no-renames", before, after, "--")
	if err != nil || output == "" {
		return
	}
	files := strings.Split(strings.TrimRight(output, "\x00"), "\x00")
	result.Resources = changedResources(repository, before, after, files)
}

// DiscoveredResource is a skill or hook an update added or removed.
type DiscoveredResource struct {
	Name string // skill path, or hook name without the hooks/ folder
	Hook bool
	Rel  string // repository-relative folder, the form a binding stores
}

// Display is the selector a user can pass to bind or unbind.
func (r DiscoveredResource) Display() string {
	if r.Hook {
		return "hook:" + r.Name
	}
	return r.Name
}

func (r DiscoveredResource) kind() ResourceKind {
	if r.Hook {
		return HookKind
	}
	return SkillKind
}

// resourceSet lists every skill and hook folder in a revision, keyed by kind
// and repository-relative path.
func resourceSet(repository, revision string) (map[string]DiscoveredResource, error) {
	output, err := gitOutput(repository, "-c", "core.quotepath=false", "ls-tree", "-r", "-z", "--name-only", revision)
	if err != nil {
		return nil, err
	}
	found := map[string]DiscoveredResource{}
	if output == "" {
		return found, nil
	}
	for _, file := range strings.Split(strings.Trim(output, "\x00"), "\x00") {
		dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(file)))
		switch filepath.Base(file) {
		case SkillKind.Marker():
			if dir != "." && safeRelative(dir) {
				found["skill\x00"+dir] = DiscoveredResource{Name: dir, Rel: dir}
			}
		case HookKind.Marker():
			if clean, err := validateHookRelative(dir); err == nil {
				found["hook\x00"+clean] = DiscoveredResource{Name: strings.TrimPrefix(clean, "hooks/"), Hook: true, Rel: clean}
			}
		}
	}
	return found, nil
}

// resourceMembership compares two revisions against an explicit binding. New
// resources are unbound ones the update added; removed ones were bound and are
// gone. A binding of the whole repository has nothing unbound, and a rename
// that repair follows is neither.
func resourceMembership(repository BoundRepository, before, after string) ([]DiscoveredResource, []DiscoveredResource) {
	if len(repository.Skills)+len(repository.Hooks) == 0 {
		return nil, nil
	}
	oldSet, oldErr := resourceSet(repository.Path, before)
	newSet, newErr := resourceSet(repository.Path, after)
	if oldErr != nil || newErr != nil {
		return nil, nil
	}
	renamedTo := map[string]bool{}
	renamedFrom := map[string]bool{}
	for from, to := range skillRenames(repository.Path, before, after) {
		// skillRenames yields native paths; the resource and bound sets use
		// slash paths, so normalize or nested renames miss on Windows.
		to = filepath.ToSlash(to)
		if rel, hook := strings.CutPrefix(from, "hook:"); hook {
			renamedFrom["hook\x00"+filepath.ToSlash(rel)] = true
			renamedTo["hook\x00"+to] = true
		} else {
			renamedFrom["skill\x00"+filepath.ToSlash(from)] = true
			renamedTo["skill\x00"+to] = true
		}
	}
	bound := map[string]bool{}
	for _, rel := range repository.Skills {
		bound["skill\x00"+filepath.ToSlash(rel)] = true
	}
	for _, rel := range repository.Hooks {
		bound["hook\x00"+filepath.ToSlash(rel)] = true
	}
	var added, removed []DiscoveredResource
	for key, resource := range newSet {
		if _, existed := oldSet[key]; !existed && !bound[key] && !renamedTo[key] {
			added = append(added, resource)
		}
	}
	for key, resource := range oldSet {
		if _, stays := newSet[key]; !stays && bound[key] && !renamedFrom[key] {
			removed = append(removed, resource)
		}
	}
	sortDiscovered(added)
	sortDiscovered(removed)
	return added, removed
}

func sortDiscovered(list []DiscoveredResource) {
	sort.Slice(list, func(i, j int) bool { return list[i].Display() < list[j].Display() })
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
	if !check {
		c.offerResourceChanges(results)
	}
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

// discoveryLines is the plain report of new and removed resources: one line
// each, then a command hint for binding or unbinding them by hand.
func discoveryLines(result RefreshResult, home string) []string {
	var lines []string
	for _, resource := range result.New {
		lines = append(lines, "new: "+resource.Display())
	}
	for _, resource := range result.Removed {
		lines = append(lines, "removed: "+resource.Display()+" (still bound)")
	}
	return append(lines, discoveryHints(result, home)...)
}

// discoveryHints names the commands that act on the report. Binding runs in
// the repository folder; unbinding works from anywhere.
func discoveryHints(result RefreshResult, home string) []string {
	var hints []string
	if len(result.New) > 0 {
		hints = append(hints, "to bind: cd "+quoteArg(shortPath(result.Repo, home))+" && grimoire bind "+selectorArgs(result.New))
	}
	if len(result.Removed) > 0 {
		hints = append(hints, "to unbind: grimoire unbind "+selectorArgs(result.Removed))
	}
	return hints
}

func selectorArgs(list []DiscoveredResource) string {
	args := make([]string, 0, len(list))
	for _, resource := range list {
		args = append(args, quoteArg(resource.Display()))
	}
	return strings.Join(args, " ")
}

// quoteArg leaves plain words alone and single-quotes anything a shell would
// split or expand.
func quoteArg(value string) string {
	if value != "" && strings.Trim(value, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-./:~=@+,") == "" {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// offerResourceChanges asks, one repository at a time, whether to bind new
// resources or unbind removed ones. It only runs on a terminal outside boring
// mode, answers default to no, and nothing changes without a picked resource.
func (c *CLI) offerResourceChanges(results []RefreshResult) {
	if c.Config.Boring {
		return
	}
	if _, _, ok := terminalFiles(c.In, c.Out); !ok {
		return
	}
	for _, result := range results {
		if len(result.New) > 0 && c.confirm("bind new resources from "+shortPath(result.Repo, c.Paths.Home)+"? [y/N]") {
			c.bindDiscovered(result)
		}
		if len(result.Removed) > 0 && c.confirm("unbind removed resources from "+shortPath(result.Repo, c.Paths.Home)+"? [y/N]") {
			c.unbindRemoved(result)
		}
	}
}

func (c *CLI) confirm(question string) bool {
	input, output, ok := terminalFiles(c.In, c.Out)
	if !ok {
		return false
	}
	c.writeResponsive(output, "", Grey, question, Violet)
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
	return answer == "y" || answer == "yes"
}

func (c *CLI) bindDiscovered(result RefreshResult) {
	_, discovered, err := DiscoverRepositoryResources(c.Paths, result.Repo)
	if err != nil {
		c.writeResponsive(c.Err, "cross", Red, err.Error(), Red)
		return
	}
	wanted := map[string]bool{}
	for _, resource := range result.New {
		wanted[resource.kind().Name()+"\x00"+filepath.Clean(filepath.Join(result.Repo, filepath.FromSlash(resource.Rel)))] = true
	}
	var offered []Skill
	for _, skill := range discovered {
		if wanted[skill.identity()] {
			offered = append(offered, skill)
		}
	}
	if len(offered) == 0 {
		return
	}
	chosen, err := c.chooseSkills(nil, offered, "new", "bind")
	if err != nil {
		c.writeResponsive(c.Err, "cross", Red, err.Error(), Red)
		return
	}
	if len(chosen) == 0 {
		c.note("nothing picked")
		return
	}
	bound := BindSkills(c.Paths, result.Repo, chosen)
	if code, _ := c.showBindingResults("bind", "the book takes your hand", []BindResult{bound}, !bound.OK()); code != 0 || !bound.OK() {
		return
	}
	_, _ = c.installResources(chosen, false)
}

func (c *CLI) unbindRemoved(result RefreshResult) {
	bound, err := BoundSkills(c.Paths)
	if err != nil {
		c.writeResponsive(c.Err, "cross", Red, err.Error(), Red)
		return
	}
	wanted := map[string]bool{}
	for _, resource := range result.Removed {
		wanted[resource.kind().Name()+"\x00"+filepath.Clean(filepath.Join(result.Repo, filepath.FromSlash(resource.Rel)))] = true
	}
	var offered []Skill
	for _, skill := range bound {
		if wanted[skill.identity()] {
			offered = append(offered, skill)
		}
	}
	if len(offered) == 0 {
		return
	}
	chosen, err := c.chooseSkills(nil, offered, "removed", "unbind")
	if err != nil {
		c.writeResponsive(c.Err, "cross", Red, err.Error(), Red)
		return
	}
	if len(chosen) == 0 {
		c.note("nothing picked")
		return
	}
	unbound := UnbindSkills(c.Paths, chosen)
	_, _ = c.showBindingResults("unbind", "the book lets go", []BindResult{unbound}, !unbound.OK())
}

// installedResourceRenamesPreview names the new link by the namespace at the
// revision the update will reach, which the worktree may not have yet.
func installedResourceRenamesPreview(paths Paths, ownership ownershipState, root, revision, newRel, oldSource, newSource string, kind ResourceKind) ([]installedRename, error) {
	if kind != SkillKind || revision == "" {
		return installedResourceRenames(paths, ownership, root, oldSource, newSource, kind)
	}
	return installedResourceRenamesIn(paths, ownership, pluginNamespaceAtRevision(root, revision, newRel), oldSource, newSource, kind)
}
