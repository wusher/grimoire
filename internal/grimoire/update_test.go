package grimoire

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type updateFixture struct {
	paths  Paths
	origin string
	clone  string
}

// newUpdateRepo builds an isolated local remote and a bound clone with one
// skill and one hook, all under the test's temporary home.
func newUpdateRepo(t *testing.T, paths Paths, name string) updateFixture {
	t.Helper()
	origin := filepath.Join(paths.Home, name+"-origin")
	clone := filepath.Join(paths.Home, name)
	initGit(t, origin)
	makeSkillIn(t, origin, "", name+"-skill", "First")
	makeHookIn(t, origin, "", name+"-hook", "First")
	gitCommitAll(t, origin, "one")
	gitClone(t, origin, clone)
	skill := ReadSkill(filepath.Join(clone, name+"-skill"), clone, paths.SkillsHomes())
	hook := ReadHook(filepath.Join(clone, "hooks", name+"-hook"), clone, paths.HooksHomes())
	if result := BindSkills(paths, clone, []Skill{skill, hook}); !result.OK() {
		t.Fatal(result.Message)
	}
	return updateFixture{paths: paths, origin: origin, clone: clone}
}

func (f updateFixture) change(t *testing.T, name, message string) {
	t.Helper()
	for _, rel := range []string{filepath.Join(name+"-skill", "SKILL.md"), filepath.Join("hooks", name+"-hook", "HOOK.md")} {
		body := "---\nname: " + strings.TrimSuffix(filepath.Base(filepath.Dir(rel)), "") + "\ndescription: " + message + "\n---\n"
		if err := os.WriteFile(filepath.Join(f.origin, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitCommitAll(t, f.origin, message)
}

func runUpdate(t *testing.T, paths Paths, boring bool, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: boring}}
	code := cli.Run(context.Background(), append([]string{"update"}, args...))
	return code, out.String()
}

func TestUpdateCheckFetchesWithoutChangingTheWorktree(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	one := newUpdateRepo(t, paths, "one")
	before := repositoryRevision(one.clone)
	one.change(t, "one", "two")
	code, out := runUpdate(t, paths, true, "--check")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if after := repositoryRevision(one.clone); after != before {
		t.Fatalf("--check moved HEAD from %s to %s", before, after)
	}
	for _, want := range []string{"would update", "1 commit ", "changed skill one-skill", "changed hook one-hook"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if dirty, _ := worktreeChanges(one.clone); dirty != "" {
		t.Fatalf("worktree dirty after check: %s", dirty)
	}
	// A real update then applies the same range.
	code, out = runUpdate(t, paths, true)
	if code != 0 || repositoryRevision(one.clone) == before || !strings.Contains(out, "changed hook one-hook") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

func TestUpdateScopesToOneRepositoryByNameResourceAndPath(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	one := newUpdateRepo(t, paths, "one")
	two := newUpdateRepo(t, paths, "two")
	revisionTwo := repositoryRevision(two.clone)
	one.change(t, "one", "next")
	two.change(t, "two", "next")
	for _, selector := range []string{"one", "one-skill", "hook:one-hook", one.clone} {
		code, out := runUpdate(t, paths, true, "--check", selector)
		if code != 0 || !strings.Contains(out, "one-skill") || strings.Contains(out, "two-skill") {
			t.Fatalf("selector %s code=%d out=%s", selector, code, out)
		}
	}
	if code, out := runUpdate(t, paths, true, "one"); code != 0 || !strings.Contains(out, "changed skill one-skill") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if repositoryRevision(two.clone) != revisionTwo {
		t.Fatal("scoped update touched another repository")
	}
	if code, out := runUpdate(t, paths, true); code != 0 || !strings.Contains(out, "two-skill") || repositoryRevision(two.clone) == revisionTwo {
		t.Fatalf("all-repo update code=%d out=%s", code, out)
	}
	if code, _ := runUpdate(t, paths, true, "nothing-here"); code != 1 {
		t.Fatalf("unknown selector code=%d", code)
	}
	if code, _ := runUpdate(t, paths, true, "--bogus"); code != 1 {
		t.Fatalf("bad option code=%d", code)
	}
}

func TestUpdateHooksPrintRedBeforeTheSummary(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	one := newUpdateRepo(t, paths, "one")
	one.change(t, "one", "next")
	if (ChangedResource{Hook: true}).color() != Red || (ChangedResource{}).color() == Red {
		t.Fatal("changed hooks must be red and skills must not")
	}
	var out bytes.Buffer
	cli := NewCLI(strings.NewReader(""), &out, &out)
	cli.Paths = paths
	cli.Config.Boring = false
	if code := cli.Run(context.Background(), []string{"update"}); code != 0 {
		t.Fatalf("code=%d out=%s", code, out.String())
	}
	text := out.String()
	hook := strings.Index(text, "changed hook one-hook")
	summary := strings.Index(text, "pulled")
	if hook < 0 || summary < 0 || hook > summary {
		t.Fatalf("hook line must precede the summary:\n%s", text)
	}
}

func TestUpdateKeepsRenameRepairAndIndexRefresh(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	one := newUpdateRepo(t, paths, "one")
	if err := os.Rename(filepath.Join(one.origin, "one-skill"), filepath.Join(one.origin, "renamed")); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, one.origin, "rename")
	if code, out := runUpdate(t, paths, true); code != 0 || !strings.Contains(out, "renamed one-skill to renamed") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	bindings, err := BoundRepositories(paths)
	if err != nil || len(bindings) != 1 || !equalStrings(bindings[0].Skills, []string{"renamed"}) {
		t.Fatalf("bindings=%#v err=%v", bindings, err)
	}
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: true}}
	if code := cli.Run(context.Background(), []string{"index", "--refresh"}); code != 0 || !strings.Contains(out.String(), "already up to date") {
		t.Fatalf("index --refresh code=%d out=%s", code, out.String())
	}
}

func TestUpdateCheckLeavesDirtyAndUnsafeRepositoriesAlone(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	one := newUpdateRepo(t, paths, "one")
	one.change(t, "one", "next")
	if err := os.WriteFile(filepath.Join(one.clone, "scratch"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runUpdate(t, paths, true, "--check"); code != 0 || !strings.Contains(out, "uncommitted changes") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}
