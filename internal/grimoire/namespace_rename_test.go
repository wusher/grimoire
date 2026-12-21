package grimoire

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oldInstall binds and installs skill "review" before any plugin.json exists,
// as an older Grimoire did.
func oldInstall(t *testing.T) (Paths, Skill, string) {
	t.Helper()
	paths := testPaths(t)
	paths.Repo = ""
	root := filepath.Join(paths.Home, "repo")
	initGit(t, root)
	dir := filepath.Join(root, "skills", "review")
	writeSkillDir(t, dir)
	skill := ReadSkill(dir, root, paths.SkillsHomes())
	if r := BindSkills(paths, root, []Skill{skill}); !r.OK() {
		t.Fatal(r.Message)
	}
	if r := Install(paths, skill); r.Status != Installed {
		t.Fatalf("%#v", r)
	}
	return paths, skill, root
}

func hasNsChange(changes []Change, action, name string) bool {
	for _, c := range changes {
		if c.Action == action && c.Name == name {
			return true
		}
	}
	return false
}

func TestHoneRenamesOldLinkToNamespacedName(t *testing.T) {
	paths, skill, root := oldInstall(t)
	writePlugin(t, root, `{"name":"acme"}`)
	changes, err := Hone(paths, false)
	if err != nil || !hasNsChange(changes, "renamed", "review") {
		t.Fatalf("%#v %v", changes, err)
	}
	for _, home := range paths.KnownResourceHomes(SkillKind) {
		if _, err := os.Lstat(filepath.Join(home, "review")); err == nil {
			if home == paths.ClaudeHome+"/skills" || strings.HasPrefix(home, paths.ClaudeHome) {
				t.Fatalf("old link remains in %s", home)
			}
		}
	}
	newLink := filepath.Join(paths.ClaudeHome, "skills", "acme-review")
	assertLinkTarget(t, newLink, skill.Dir)
	assertLinkTarget(t, filepath.Join(paths.Binding(), "acme-review"), skill.Dir)
	if _, err := os.Lstat(filepath.Join(paths.Binding(), "review")); !os.IsNotExist(err) {
		t.Fatal("old catalog link remains")
	}
	ownership, _ := configuredOwnership(paths)
	if _, ok := ownership.target(newLink); !ok {
		t.Fatal("new link not owned")
	}
	if _, ok := ownership.target(filepath.Join(paths.ClaudeHome, "skills", "review")); ok {
		t.Fatal("old link still owned")
	}
	if again, err := Hone(paths, false); err != nil || len(again) != 0 {
		t.Fatalf("second hone %#v %v", again, err)
	}
}

func TestHoneDryRunNamespaceRenameChangesNothing(t *testing.T) {
	paths, _, root := oldInstall(t)
	writePlugin(t, root, `{"name":"acme"}`)
	before := stateSnapshot(t, paths, root)
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: true}}
	if code := cli.Run(context.Background(), []string{"hone", "--dry-run"}); code != 0 {
		t.Fatal(out.String())
	}
	if !strings.Contains(out.String(), "would rename review: to acme-review") {
		t.Fatal(out.String())
	}
	if stateSnapshot(t, paths, root) != before {
		t.Fatal("dry run changed state")
	}
	out.Reset()
	cli.Config.Boring = false
	if code := cli.Run(context.Background(), []string{"hone"}); code != 0 || !strings.Contains(out.String(), "renamed review") || !strings.Contains(out.String(), "to acme-review") || !strings.Contains(out.String(), "1 renamed") {
		t.Fatal(out.String())
	}
}

func TestHoneThemedNamespaceOutput(t *testing.T) {
	paths, _, root := oldInstall(t)
	writePlugin(t, root, `{"name":"acme"}`)
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths}
	if code := cli.Run(context.Background(), []string{"hone", "--dry-run"}); code != 0 || !strings.Contains(out.String(), "would rename review") || !strings.Contains(out.String(), "1 to rename") {
		t.Fatal(out.String())
	}
	out.Reset()
	cli = &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: true}}
	if code := cli.Run(context.Background(), []string{"hone"}); code != 0 || !strings.Contains(out.String(), "renamed review: to acme-review") {
		t.Fatal(out.String())
	}
}

func TestHoneLeavesUnownedOldLinkAlone(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	root := filepath.Join(paths.Home, "repo")
	initGit(t, root)
	writePlugin(t, root, `{"name":"acme"}`)
	dir := filepath.Join(root, "skills", "review")
	writeSkillDir(t, dir)
	skill := ReadSkill(dir, root, paths.SkillsHomes())
	if r := BindSkills(paths, root, []Skill{skill}); !r.OK() {
		t.Fatal(r.Message)
	}
	old := filepath.Join(paths.ClaudeHome, "skills", "review")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, old); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil || !hasNsChange(changes, "skipped", "review") || hasNsChange(changes, "adopted", "review") || hasNsChange(changes, "renamed", "review") {
		t.Fatalf("%#v %v", changes, err)
	}
	for _, c := range changes {
		if c.Action == "skipped" && !strings.HasSuffix(c.Message, "cast acme:review to use the new name") {
			t.Fatalf("message %q", c.Message)
		}
	}
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	found, err := catalog.Find("acme:review")
	if err != nil || found == nil || !samePath(found.Dir, dir) {
		t.Fatalf("acme:review resolves to %#v, %v", found, err)
	}
	assertLinkTarget(t, old, dir)
	ownership, _ := configuredOwnership(paths)
	if _, ok := ownership.target(old); ok {
		t.Fatal("adopted")
	}
	if _, err := os.Lstat(filepath.Join(paths.ClaudeHome, "skills", "acme-review")); !os.IsNotExist(err) {
		t.Fatal("new link created")
	}
}

func TestHoneNamespaceClashAtNewName(t *testing.T) {
	paths, skill, root := oldInstall(t)
	other := filepath.Join(root, "skills", "other")
	writeSkillDir(t, other)
	otherSkill := ReadSkill(other, root, paths.SkillsHomes())
	if r := BindSkills(paths, root, []Skill{skill, otherSkill}); !r.OK() {
		t.Fatal(r.Message)
	}
	if r := Install(paths, otherSkill); r.Status != Installed {
		t.Fatalf("%#v", r)
	}
	writePlugin(t, root, `{"name":"acme"}`)
	blocker := filepath.Join(paths.ClaudeHome, "skills", "acme-review")
	if err := os.Symlink(t.TempDir(), blocker); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil || !hasNsChange(changes, "clash", "acme-review") || !hasNsChange(changes, "renamed", "other") {
		t.Fatalf("%#v %v", changes, err)
	}
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "review"), skill.Dir)
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme-other"), other)
}

func TestHonePluginNameChangeRenames(t *testing.T) {
	paths, skill, root := oldInstall(t)
	writePlugin(t, root, `{"name":"acme"}`)
	if _, err := Hone(paths, false); err != nil {
		t.Fatal(err)
	}
	writePlugin(t, root, `{"name":"acme2"}`)
	changes, err := Hone(paths, false)
	if err != nil || !hasNsChange(changes, "renamed", "acme-review") {
		t.Fatalf("%#v %v", changes, err)
	}
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme2-review"), skill.Dir)
	assertLinkTarget(t, filepath.Join(paths.Binding(), "acme2-review"), skill.Dir)
}

func TestHoneDropsStaleOldLinkWhenNewIsOwned(t *testing.T) {
	paths, skill, root := oldInstall(t)
	writePlugin(t, root, `{"name":"acme"}`)
	home := filepath.Join(paths.ClaudeHome, "skills")
	// Own both names for the same source.
	ownership, _ := configuredOwnership(paths)
	if err := os.Symlink(skill.Dir, filepath.Join(home, "acme-review")); err != nil {
		t.Fatal(err)
	}
	ownership.set(filepath.Join(home, "acme-review"), skill.Dir)
	if err := writeOwnership(paths, ownership); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil || !hasNsChange(changes, "renamed", "review") {
		t.Fatalf("%#v %v", changes, err)
	}
	if _, err := os.Lstat(filepath.Join(home, "review")); !os.IsNotExist(err) {
		t.Fatal("old link remains")
	}
	assertLinkTarget(t, filepath.Join(home, "acme-review"), skill.Dir)
}

func TestUpdateCheckShowsWouldRename(t *testing.T) {
	paths, origin, clone, skill := updateNamespaceSetup(t)
	writePlugin(t, origin, `{"name":"acme"}`)
	gitCommitAll(t, origin, "plugin")
	head := repositoryRevision(clone)
	snapshot := stateSnapshot(t, paths, clone)
	code, out := runUpdate(t, paths, true, "--check")
	if code != 0 || !strings.Contains(out, "would rename review") || !strings.Contains(out, "to acme-review") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if repositoryRevision(clone) != head || stateSnapshot(t, paths, clone) != snapshot {
		t.Fatal("--check changed state")
	}
	// Worktree already has the manifest (manual pull).
	if code, out := runUpdate(t, paths, true); code != 0 || !strings.Contains(out, "renamed review to acme-review") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme-review"), skill.Dir)
	writePlugin(t, clone, `{"name":"acme2"}`)
	gitCommitAll(t, clone, "local plugin rename")
	code, out = runUpdate(t, paths, true, "--check")
	if code != 0 || !strings.Contains(out, "would rename acme-review") || !strings.Contains(out, "to acme2-review") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

func TestUpdateRenamesAfterPluginJSONAdded(t *testing.T) {
	paths, origin, _, skill := updateNamespaceSetup(t)
	writePlugin(t, origin, `{"name":"acme"}`)
	gitCommitAll(t, origin, "plugin")
	code, out := runUpdate(t, paths, true)
	if code != 0 || !strings.Contains(out, "renamed review to acme-review") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme-review"), skill.Dir)
	assertLinkTarget(t, filepath.Join(paths.Binding(), "acme-review"), skill.Dir)
	if _, err := os.Lstat(filepath.Join(paths.ClaudeHome, "skills", "review")); !os.IsNotExist(err) {
		t.Fatal("old link remains")
	}
	// Plugin rename through update.
	writePlugin(t, origin, `{"name":"acme2"}`)
	gitCommitAll(t, origin, "plugin rename")
	code, out = runUpdate(t, paths, true)
	if code != 0 || !strings.Contains(out, "renamed acme-review to acme2-review") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme2-review"), skill.Dir)
}

func updateNamespaceSetup(t *testing.T) (Paths, string, string, Skill) {
	t.Helper()
	paths := testPaths(t)
	paths.Repo = ""
	origin := filepath.Join(paths.Home, "origin")
	clone := filepath.Join(paths.Home, "clone")
	initGit(t, origin)
	makeSkillIn(t, origin, "", "review", "Review")
	gitCommitAll(t, origin, "one")
	gitClone(t, origin, clone)
	skill := ReadSkill(filepath.Join(clone, "review"), clone, paths.SkillsHomes())
	if r := BindSkills(paths, clone, []Skill{skill}); !r.OK() {
		t.Fatal(r.Message)
	}
	if r := Install(paths, skill); r.Status != Installed {
		t.Fatalf("%#v", r)
	}
	return paths, origin, clone, skill
}

// moveSetup binds and installs skills/old, optionally under plugin name.
func moveSetup(t *testing.T, plugin string) (Paths, string, string) {
	t.Helper()
	paths := testPaths(t)
	paths.Repo = ""
	origin := filepath.Join(paths.Home, "origin")
	clone := filepath.Join(paths.Home, "clone")
	initGit(t, origin)
	makeSkillIn(t, origin, "skills", "old", "Old")
	if plugin != "" {
		writePlugin(t, origin, plugin)
	}
	gitCommitAll(t, origin, "one")
	gitClone(t, origin, clone)
	skill := ReadSkill(filepath.Join(clone, "skills", "old"), clone, paths.SkillsHomes())
	if r := BindSkills(paths, clone, []Skill{skill}); !r.OK() {
		t.Fatal(r.Message)
	}
	if r := Install(paths, skill); r.Status != Installed {
		t.Fatalf("%#v", r)
	}
	return paths, origin, clone
}

func moveSkillCommit(t *testing.T, origin, plugin string) {
	t.Helper()
	if err := os.Rename(filepath.Join(origin, "skills", "old"), filepath.Join(origin, "skills", "new")); err != nil {
		t.Fatal(err)
	}
	writePlugin(t, origin, plugin)
	gitCommitAll(t, origin, "move and plugin")
}

func TestUpdateFolderMoveWithPluginAdded(t *testing.T) {
	paths, origin, clone := moveSetup(t, "")
	moveSkillCommit(t, origin, `{"name":"acme"}`)
	snapshot := stateSnapshot(t, paths, clone)
	code, out := runUpdate(t, paths, true, "--check")
	if code != 0 || !strings.Contains(out, "would rename old") || !strings.Contains(out, "acme-new") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if stateSnapshot(t, paths, clone) != snapshot {
		t.Fatal("--check changed state")
	}
	code, out = runUpdate(t, paths, true)
	if code != 0 || !strings.Contains(out, "renamed old") || !strings.Contains(out, "acme-new") || strings.Contains(out, "to new") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	target := filepath.Join(clone, "skills", "new")
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme-new"), target)
	assertLinkTarget(t, filepath.Join(paths.Binding(), "acme-new"), target)
	if _, err := os.Lstat(filepath.Join(paths.ClaudeHome, "skills", "old")); !os.IsNotExist(err) {
		t.Fatal("old link remains")
	}
}

func TestUpdateFolderMoveWithPluginNameChange(t *testing.T) {
	paths, origin, clone := moveSetup(t, `{"name":"acme"}`)
	moveSkillCommit(t, origin, `{"name":"acme2"}`)
	if code, out := runUpdate(t, paths, true); code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	target := filepath.Join(clone, "skills", "new")
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme2-new"), target)
	if _, err := os.Lstat(filepath.Join(paths.ClaudeHome, "skills", "acme-old")); !os.IsNotExist(err) {
		t.Fatal("old link remains")
	}
}

func TestHoneIgnoresAliasLinkOfNonPluginSkill(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	root := filepath.Join(paths.Home, "repo")
	initGit(t, root)
	dir := filepath.Join(root, "skills", "review")
	writeSkillDir(t, dir)
	skill := ReadSkill(dir, root, paths.SkillsHomes())
	if r := BindSkills(paths, root, []Skill{skill}); !r.OK() {
		t.Fatal(r.Message)
	}
	alias := filepath.Join(paths.ClaudeHome, "skills", "my-review")
	if err := os.MkdirAll(filepath.Dir(alias), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil || hasNsChange(changes, "skipped", "my-review") {
		t.Fatalf("%#v %v", changes, err)
	}
}

func TestHoneSkippedHintDisambiguatesSharedPluginName(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	var dirs []string
	for _, name := range []string{"one", "two"} {
		root := filepath.Join(paths.Home, name)
		initGit(t, root)
		writePlugin(t, root, `{"name":"acme"}`)
		dir := filepath.Join(root, "skills", "review")
		writeSkillDir(t, dir)
		chosen := dir
		if name == "two" { // the second repo selects another skill, so the link name does not clash
			chosen = filepath.Join(root, "skills", "other")
			writeSkillDir(t, chosen)
		}
		skill := ReadSkill(chosen, root, paths.SkillsHomes())
		if r := BindSkills(paths, root, []Skill{skill}); !r.OK() {
			t.Fatal(r.Message)
		}
		dirs = append(dirs, dir)
	}
	old := filepath.Join(paths.ClaudeHome, "skills", "review")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dirs[0], old); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, c := range changes {
		if c.Action != "skipped" || c.Name != "review" {
			continue
		}
		seen = true
		selector := strings.TrimSuffix(strings.TrimPrefix(c.Message[strings.Index(c.Message, "cast ")+5:], ""), " to use the new name")
		found, err := catalog.Find(selector)
		if err != nil || found == nil || !samePath(found.Dir, dirs[0]) {
			t.Fatalf("selector %q resolves to %#v, %v", selector, found, err)
		}
	}
	if !seen {
		t.Fatalf("no skipped change: %#v", changes)
	}
}

func TestUpdatePluginSkillPlainMovePreviewsMove(t *testing.T) {
	paths, origin, clone := moveSetup(t, `{"name":"acme"}`)
	if err := os.MkdirAll(filepath.Join(origin, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(origin, "skills", "old"), filepath.Join(origin, "tools", "old")); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, origin, "move")
	snapshot := stateSnapshot(t, paths, clone)
	code, out := runUpdate(t, paths, true, "--check")
	if code != 0 || !strings.Contains(out, "would move old") || strings.Contains(out, "would rename") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if stateSnapshot(t, paths, clone) != snapshot {
		t.Fatal("--check changed state")
	}
	code, out = runUpdate(t, paths, true)
	if code != 0 || !strings.Contains(out, "moved old") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}
