package grimoire

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// stateSnapshot records every file and link the real update would write, so a
// test can prove --check left them byte-for-byte alone.
func stateSnapshot(t *testing.T, paths Paths, roots ...string) string {
	t.Helper()
	var lines []string
	for _, root := range append([]string{paths.ConfigHome, paths.ClaudeHome}, roots...) {
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || strings.Contains(path, string(filepath.Separator)+".git"+string(filepath.Separator)) || filepath.Base(path) == ".git" {
				return nil
			}
			entry := path
			if info.Mode()&os.ModeSymlink != 0 {
				target, _ := os.Readlink(path)
				entry += " -> " + target
			} else if !info.IsDir() {
				body, _ := os.ReadFile(path)
				entry += " = " + string(body)
			}
			lines = append(lines, entry)
			return nil
		})
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func TestUpdateCheckPreviewsBoundSkillRenameAndLinkRepair(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	origin := filepath.Join(paths.Home, "origin")
	clone := filepath.Join(paths.Home, "clone")
	initGit(t, origin)
	makeSkillIn(t, origin, "", "a", "A")
	makeSkillIn(t, origin, "", "c", "C")
	gitCommitAll(t, origin, "one")
	gitClone(t, origin, clone)
	a := ReadSkill(filepath.Join(clone, "a"), clone, paths.SkillsHomes())
	c := ReadSkill(filepath.Join(clone, "c"), clone, paths.SkillsHomes())
	if result := BindSkills(paths, clone, []Skill{a, c}); !result.OK() {
		t.Fatal(result.Message)
	}
	if result := Install(paths, c); result.Status != Installed {
		t.Fatalf("install = %#v", result)
	}
	if err := os.Rename(filepath.Join(origin, "c"), filepath.Join(origin, "c2")); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, origin, "git mv c c2")

	head := repositoryRevision(clone)
	snapshot := stateSnapshot(t, paths, clone)
	code, out := runUpdate(t, paths, true, "--check")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	for _, want := range []string{"would update", "would rename c to c2", "installed link in", "would repair 1 catalog link"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if repositoryRevision(clone) != head || stateSnapshot(t, paths, clone) != snapshot {
		t.Fatal("--check changed HEAD, bindings, links or ownership")
	}
	bindings, err := BoundRepositories(paths)
	if err != nil || len(bindings) != 1 || !equalStrings(bindings[0].Skills, []string{"a", "c"}) {
		t.Fatalf("bindings mutated: %#v err=%v", bindings, err)
	}

	// The real update then makes exactly the previewed repair.
	if code, out = runUpdate(t, paths, true); code != 0 || !strings.Contains(out, "renamed c to c2") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	bindings, _ = BoundRepositories(paths)
	if !equalStrings(bindings[0].Skills, []string{"a", "c2"}) {
		t.Fatalf("bindings after update: %#v", bindings)
	}
}

func TestUpdateCheckDiscoversMovedRepositoryFolderWithoutRepairing(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	origin := filepath.Join(paths.Home, "origin")
	clone := filepath.Join(paths.Home, "clone")
	moved := filepath.Join(paths.Home, "moved")
	initGit(t, origin)
	makeSkillIn(t, origin, "", "a", "A")
	makeSkillIn(t, origin, "", "c", "C")
	gitCommitAll(t, origin, "one")
	gitClone(t, origin, clone)
	a := ReadSkill(filepath.Join(clone, "a"), clone, paths.SkillsHomes())
	c := ReadSkill(filepath.Join(clone, "c"), clone, paths.SkillsHomes())
	if result := BindSkills(paths, clone, []Skill{a, c}); !result.OK() {
		t.Fatal(result.Message)
	}
	if result := Install(paths, c); result.Status != Installed {
		t.Fatalf("install = %#v", result)
	}
	if err := os.Rename(clone, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(origin, "c"), filepath.Join(origin, "c2")); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, origin, "git mv c c2")

	snapshot := stateSnapshot(t, paths, moved)
	code, out := runUpdate(t, paths, true, "--check")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if strings.Contains(out, "folder is missing") {
		t.Fatalf("moved folder reported missing:\n%s", out)
	}
	for _, want := range []string{"would move binding and catalog links from", "installed link in", "would repair 2 catalog links", "would rename c to c2", "would update"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// a and c are the only catalog links: reported once, never double-counted.
	if n := strings.Count(out, "would repair 2 catalog link"); n != 1 {
		t.Errorf("catalog repair count line appears %d times, want 1:\n%s", n, out)
	}
	if strings.Contains(out, "3 catalog link") || strings.Contains(out, "would repair 1 catalog link") {
		t.Errorf("duplicated catalog count:\n%s", out)
	}
	if stateSnapshot(t, paths, moved) != snapshot {
		t.Fatal("--check changed bindings, links, ownership or the worktree")
	}
	bindings, err := BoundRepositories(paths)
	if err != nil || !samePath(bindings[0].Path, clone) || !equalStrings(bindings[0].Skills, []string{"a", "c"}) {
		t.Fatalf("bindings mutated: %#v err=%v", bindings, err)
	}
	if _, err := os.Stat(clone); !os.IsNotExist(err) {
		t.Fatal("old folder reappeared")
	}

	// Real update agrees with the preview.
	if code, out = runUpdate(t, paths, true); code != 0 || !strings.Contains(out, "renamed c to c2") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	bindings, _ = BoundRepositories(paths)
	if !samePath(bindings[0].Path, moved) || !equalStrings(bindings[0].Skills, []string{"a", "c2"}) {
		t.Fatalf("bindings after update: %#v", bindings)
	}
}

func TestUpdateCheckMissingFolderWithoutMoveStillFails(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	one := newUpdateRepo(t, paths, "one")
	if err := os.RemoveAll(one.clone); err != nil {
		t.Fatal(err)
	}
	if _, out := runUpdate(t, paths, true, "--check"); !strings.Contains(out, "folder is missing") {
		t.Fatalf("out=%s", out)
	}
}

// A rename map from skillRenames carries native separators. previewRenames
// must match it against slash-form bindings and print slash paths.
func TestPreviewRenamesMatchesNativeSeparatorsForNestedSkill(t *testing.T) {
	paths := testPaths(t)
	repository := BoundRepository{Path: filepath.Join(paths.Home, "repo"), Skills: []string{"team/foo"}}
	renames := map[string]string{filepath.FromSlash("team/foo"): filepath.FromSlash("team/bar")}
	changes := previewRenames(paths, repository, "", renames, map[string]bool{})
	if len(changes) != 1 || changes[0].Action != "would rename" || changes[0].Name != "foo" || changes[0].Message != "to bar" {
		t.Fatalf("changes = %#v", changes)
	}
	renames = map[string]string{filepath.FromSlash("team/foo"): filepath.FromSlash("other/foo")}
	changes = previewRenames(paths, repository, "", renames, map[string]bool{})
	if len(changes) != 1 || !strings.Contains(changes[0].Message, "from team/foo to other/foo") {
		t.Fatalf("moved changes = %#v", changes)
	}
}
