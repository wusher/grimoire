package grimoire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every fixture here lives under the test's temporary home with a local
// file-based remote: no network, no live settings and no hook execution.

func commitUpstream(t *testing.T, f updateFixture, message string, edit func()) {
	t.Helper()
	edit()
	gitCommitAll(t, f.origin, message)
}

func boundSelections(t *testing.T, paths Paths) BoundRepository {
	t.Helper()
	bindings, err := BoundRepositories(paths)
	if err != nil || len(bindings) != 1 {
		t.Fatalf("bindings=%#v err=%v", bindings, err)
	}
	return bindings[0]
}

func TestUpdateReportsNewUnboundSkillAndHookWithoutBinding(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	before := boundSelections(t, paths)
	commitUpstream(t, f, "add", func() {
		makeSkillIn(t, filepath.Join(f.origin, "skills"), "", "new-thing", "Fresh")
		makeHookIn(t, f.origin, "", "new-hook", "Fresh")
	})
	code, out := runUpdate(t, paths, true)
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	for _, want := range []string{"new: skills/new-thing", "new: hook:new-hook", "to bind: cd ", "grimoire bind hook:new-hook skills/new-thing"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "removed:") || strings.Contains(out, "to unbind") {
		t.Errorf("nothing was removed:\n%s", out)
	}
	after := boundSelections(t, paths)
	if !equalStrings(before.Skills, after.Skills) || !equalStrings(before.Hooks, after.Hooks) {
		t.Fatalf("update changed the binding: %#v -> %#v", before, after)
	}
	// The suggested command works: bind by the reported names.
	if _, discovered, err := DiscoverRepositoryResources(paths, f.clone); err != nil {
		t.Fatal(err)
	} else if chosen, err := (&CLI{}).chooseSkills([]string{"skills/new-thing", "hook:new-hook"}, discovered, "discovered", "bind"); err != nil || len(chosen) != 2 {
		t.Fatalf("reported names do not select: %v %v", chosen, err)
	}
}

func TestUpdateCheckReportsNewAndRemovedWithoutChanges(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	revision := repositoryRevision(f.clone)
	commitUpstream(t, f, "swap", func() {
		makeSkillIn(t, filepath.Join(f.origin, "skills"), "", "new-thing", "Fresh")
		if err := os.RemoveAll(filepath.Join(f.origin, "one-skill")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(f.origin, "hooks", "one-hook")); err != nil {
			t.Fatal(err)
		}
	})
	code, out := runUpdate(t, paths, true, "--check")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	for _, want := range []string{"new: skills/new-thing", "removed: one-skill (still bound)", "removed: hook:one-hook (still bound)", "to unbind: grimoire unbind hook:one-hook one-skill"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if repositoryRevision(f.clone) != revision {
		t.Fatal("--check moved HEAD")
	}
	if got := boundSelections(t, paths); len(got.Skills) != 1 || len(got.Hooks) != 1 {
		t.Fatalf("--check changed the binding: %#v", got)
	}
}

func TestUpdateRemovedBoundResourcesStayBoundUntilUserUnbinds(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	commitUpstream(t, f, "remove", func() {
		if err := os.RemoveAll(filepath.Join(f.origin, "one-skill")); err != nil {
			t.Fatal(err)
		}
	})
	_, out := runUpdate(t, paths, true)
	if !strings.Contains(out, "removed: one-skill (still bound)") || !strings.Contains(out, "grimoire unbind one-skill") {
		t.Fatalf("removal not reported:\n%s", out)
	}
	if got := boundSelections(t, paths); len(got.Skills) != 1 || got.Skills[0] != "one-skill" {
		t.Fatalf("update must not unbind: %#v", got)
	}
	// The hint runs and unbinds only because the user asked for it.
	if code, out := runUpdate(t, paths, true); code != 0 || strings.Contains(out, "removed:") {
		t.Fatalf("second update repeats the report: %d %s", code, out)
	}
}

func TestUpdateIgnoresRenamedResources(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	if err := os.Rename(filepath.Join(f.origin, "one-skill"), filepath.Join(f.origin, "renamed")); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, f.origin, "rename")
	if _, out := runUpdate(t, paths, true); strings.Contains(out, "new:") || strings.Contains(out, "removed:") {
		t.Fatalf("rename reported as new/removed:\n%s", out)
	}
}

func TestIndexRefreshReportsNewResources(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	commitUpstream(t, f, "add", func() { makeSkillIn(t, f.origin, "", "extra", "More") })
	var out strings.Builder
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: true}}
	if code, _ := cli.index([]string{"--refresh"}); code != 0 || !strings.Contains(out.String(), "new: extra") {
		t.Fatalf("code=%d out=%s", code, out.String())
	}
}

func TestDiscoveryHintsQuoteUnsafeNames(t *testing.T) {
	result := RefreshResult{Repo: "/tmp/my repo", New: []DiscoveredResource{{Name: "it's here", Rel: "it's here"}}}
	got := strings.Join(discoveryHints(result, "/nowhere"), "\n")
	if !strings.Contains(got, `cd '/tmp/my repo' && grimoire bind 'it'\''s here'`) {
		t.Fatalf("hint not shell safe: %s", got)
	}
}

func TestUpdateStopsReportingOnceTheUserBindsTheNewResource(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	commitUpstream(t, f, "add", func() { makeSkillIn(t, f.origin, "", "extra", "More") })
	if _, out := runUpdate(t, paths, true); !strings.Contains(out, "new: extra") {
		t.Fatalf("new resource not reported:\n%s", out)
	}
	extra := ReadSkill(filepath.Join(f.clone, "extra"), f.clone, paths.SkillsHomes())
	if result := BindSkills(paths, f.clone, []Skill{extra}); !result.OK() {
		t.Fatal(result.Message)
	}
	commitUpstream(t, f, "another", func() { makeSkillIn(t, f.origin, "", "other", "More") })
	_, out := runUpdate(t, paths, true)
	if strings.Contains(out, "new: extra") || !strings.Contains(out, "new: other") {
		t.Fatalf("bound resource reported again or new one missed:\n%s", out)
	}
}
