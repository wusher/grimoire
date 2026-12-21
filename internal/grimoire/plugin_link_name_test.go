package grimoire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pluginRepo makes a bound repository holding plugin <plugin> with skill <name>.
func pluginRepo(t *testing.T, paths Paths, repo, plugin, name string) Skill {
	t.Helper()
	root := filepath.Join(paths.Home, repo)
	initGit(t, root)
	writePlugin(t, root, `{"name":"`+plugin+`"}`)
	dir := filepath.Join(root, "skills", name)
	writeSkillDir(t, dir)
	return ReadSkill(dir, root, paths.SkillsHomes())
}

func TestPluginSkillLinkName(t *testing.T) {
	if got := (Skill{Kind: SkillKind, Name: "r", Namespace: "acme"}).LinkName(); got != "acme-r" {
		t.Fatal(got)
	}
	if got := (Skill{Kind: HookKind, Name: "r", Namespace: "acme"}).LinkName(); got != "r" {
		t.Fatal(got)
	}
	if got := (Skill{Kind: SkillKind, Name: "r"}).LinkName(); got != "r" {
		t.Fatal(got)
	}
}

func TestPluginSkillsSideBySide(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	a := pluginRepo(t, paths, "a", "acme", "review")
	b := pluginRepo(t, paths, "b", "other", "review")
	for _, s := range []Skill{a, b} {
		if r := BindSkills(paths, s.Repository, []Skill{s}); !r.OK() {
			t.Fatal(r.Message)
		}
		if r := Install(paths, s); r.Status != Installed {
			t.Fatalf("%#v", r)
		}
	}
	assertLinkTarget(t, filepath.Join(paths.Binding(), "acme-review"), a.Dir)
	assertLinkTarget(t, filepath.Join(paths.Binding(), "other-review"), b.Dir)
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "acme-review"), a.Dir)
	assertLinkTarget(t, filepath.Join(paths.ClaudeHome, "skills", "other-review"), b.Dir)
	ownership, _ := configuredOwnership(paths)
	if _, ok := ownership.target(filepath.Join(paths.ClaudeHome, "skills", "acme-review")); !ok {
		t.Fatal("not owned")
	}

	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Clashes) != 0 {
		t.Fatalf("clashes %v", catalog.Clashes)
	}
	for _, sel := range []string{"acme:review", "skill:acme:review"} {
		got, err := catalog.Find(sel)
		if err != nil || got == nil || got.Namespace != "acme" {
			t.Fatalf("%s: %v %v", sel, got, err)
		}
	}
	if _, err := catalog.Find("review"); err == nil {
		t.Fatal("want ambiguity")
	}

	changes, err := Hone(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if c.Action == "clash" || c.Action == "removed" || c.Action == "released" {
			t.Fatalf("hone %#v", c)
		}
	}

	if r := UnbindSkills(paths, []Skill{a}); r.Status != Unbound {
		t.Fatalf("%#v", r)
	}
	if _, err := os.Lstat(filepath.Join(paths.Binding(), "acme-review")); !os.IsNotExist(err) {
		t.Fatal("catalog link remains")
	}
	if r := Uninstall(paths, a); r.Status != Removed {
		t.Fatalf("%#v", r)
	}
	ownership, _ = configuredOwnership(paths)
	if _, ok := ownership.target(filepath.Join(paths.ClaudeHome, "skills", "acme-review")); ok {
		t.Fatal("still owned")
	}
}

func TestHoneReleasesMissingPluginLink(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	a := pluginRepo(t, paths, "a", "acme", "review")
	if r := BindSkills(paths, a.Repository, []Skill{a}); !r.OK() {
		t.Fatal(r.Message)
	}
	if r := Install(paths, a); r.Status != Installed {
		t.Fatalf("%#v", r)
	}
	if err := os.Remove(filepath.Join(paths.ClaudeHome, "skills", "acme-review")); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	for _, c := range changes {
		released = released || c.Action == "released" && c.Name == "acme-review"
	}
	if !released {
		t.Fatalf("%#v", changes)
	}
}

func TestPluginClashRules(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	a := pluginRepo(t, paths, "a", "acme", "review")
	b := pluginRepo(t, paths, "b", "acme", "review")
	for _, s := range []Skill{a, b} {
		if r := BindSkills(paths, s.Repository, []Skill{s}); r.OK() && s.Dir == b.Dir {
			t.Fatal("same namespaced name from two repositories must fail")
		}
	}
	c := Catalog{Clashes: map[string][]Skill{}, Skills: []Skill{a, b}}
	c.finish()
	if len(c.Clashes) != 1 {
		t.Fatalf("%v", c.Clashes)
	}
}

func TestWhereUsesPluginLinkName(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	a := pluginRepo(t, paths, "a", "acme", "review")
	if r := BindSkills(paths, a.Repository, []Skill{a}); !r.OK() {
		t.Fatal(r.Message)
	}
	if r := Install(paths, a); r.Status != Installed {
		t.Fatalf("%#v", r)
	}
	code, body := runWhere(t, paths, "acme:review")
	if code != 0 {
		t.Fatalf("where = %d: %s", code, body)
	}
	for _, want := range []string{
		"catalog_link=" + filepath.Join(paths.Binding(), "acme-review"),
		"status=linked",
		"installed=" + filepath.Join(paths.ClaudeHome, "skills", "acme-review"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}

func TestHoneAdoptsExistingPluginLink(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	a := pluginRepo(t, paths, "a", "acme", "review")
	if r := BindSkills(paths, a.Repository, []Skill{a}); !r.OK() {
		t.Fatal(r.Message)
	}
	link := filepath.Join(paths.ClaudeHome, "skills", "acme-review")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := createSymlink(a.Dir, link, true); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	adopted := false
	for _, c := range changes {
		if c.Action == "clash" || c.Action == "removed" || c.Action == "released" {
			t.Fatalf("hone %#v", c)
		}
		adopted = adopted || c.Action == "adopted"
	}
	if !adopted {
		t.Fatalf("%#v", changes)
	}
	ownership, _ := configuredOwnership(paths)
	if _, ok := ownership.target(link); !ok {
		t.Fatal("not owned")
	}
}

func TestRepositoryIssuesPluginSkillHealthy(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	a := pluginRepo(t, paths, "a", "acme", "review")
	if r := BindSkills(paths, a.Repository, []Skill{a}); !r.OK() {
		t.Fatal(r.Message)
	}
	bindings, err := configuredBindings(paths)
	if err != nil || len(bindings) != 1 {
		t.Fatalf("%v %v", bindings, err)
	}
	missing, broken, err := repositoryIssues(paths, bindings[0])
	if err != nil || missing != 0 || broken != 0 {
		t.Fatalf("%d %d %v", missing, broken, err)
	}
}
