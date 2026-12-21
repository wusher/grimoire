package grimoire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseResourceSelectorForms(t *testing.T) {
	tests := []struct {
		raw       string
		kind      ResourceKind
		namespace string
		value     string
		qualified bool
	}{
		{"review", SkillKind, "", "review", false},
		{"acme:review", SkillKind, "acme", "review", true},
		{"skill:acme:review", SkillKind, "acme", "review", true},
		{"skill:review", SkillKind, "", "review", true},
		{"hook:guard", HookKind, "", "guard", true},
		{"hook:acme:x", HookKind, "", "acme:x", true},
		{"skill:group/review", SkillKind, "", "group/review", true},
		{"acme:group/review", SkillKind, "acme", "group/review", true},
	}
	for _, test := range tests {
		got := parseResourceSelector(test.raw)
		if got.kind != test.kind || got.namespace != test.namespace || got.value != test.value || got.qualified != test.qualified {
			t.Errorf("parse(%q)=%+v", test.raw, got)
		}
	}
}

func pluginSkills() []Skill {
	return []Skill{
		{Kind: SkillKind, Name: "review", Namespace: "acme", Dir: "/r/a/review", Repository: "/r"},
		{Kind: SkillKind, Name: "review", Namespace: "beta", Dir: "/r/b/review", Repository: "/r"},
		{Kind: SkillKind, Name: "solo", Namespace: "acme", Dir: "/r/a/solo", Repository: "/r"},
		{Kind: SkillKind, Name: "plain", Dir: "/r/plain", Repository: "/r"},
	}
}

func TestChooseSkillsNamespaced(t *testing.T) {
	skills := pluginSkills()
	cli := &CLI{}
	for _, want := range []string{"acme:review", "skill:acme:review", "beta:review", "solo", "acme:solo", "plain"} {
		chosen, err := cli.chooseSkills([]string{want}, skills, "bound", "cast")
		if err != nil || len(chosen) != 1 {
			t.Fatalf("%s: %v %v", want, chosen, err)
		}
	}
	chosen, _ := cli.chooseSkills([]string{"beta:review"}, skills, "bound", "cast")
	if chosen[0].Namespace != "beta" {
		t.Fatal(chosen[0])
	}
	_, err := cli.chooseSkills([]string{"review"}, skills, "bound", "cast")
	if err == nil || !strings.Contains(err.Error(), "acme:review or beta:review") {
		t.Fatalf("ambiguity: %v", err)
	}
	if _, err := cli.chooseSkills([]string{"gamma:review"}, skills, "bound", "cast"); err == nil {
		t.Fatal("wrong namespace matched")
	}
}

func TestCatalogFindNamespaced(t *testing.T) {
	catalog := Catalog{Skills: pluginSkills()}
	skill, err := catalog.Find("skill:acme:review")
	if err != nil || skill == nil || skill.Namespace != "acme" {
		t.Fatal(skill, err)
	}
	if skill, err = catalog.Find("beta:review"); err != nil || skill.Namespace != "beta" {
		t.Fatal(skill, err)
	}
	_, err = catalog.Find("review")
	if err == nil || !strings.Contains(err.Error(), "acme:review or beta:review") {
		t.Fatal(err)
	}
}

func TestNamespaceSearchAndDisplay(t *testing.T) {
	skills := pluginSkills()
	for _, query := range []string{"acme", "acme:review", "acme review"} {
		found := filterCatalogSkills(query, skills)
		hit := false
		for _, skill := range found {
			hit = hit || skill.QualifiedName() == "acme:review"
		}
		if !hit {
			t.Errorf("%q did not find acme:review", query)
		}
	}
	for _, skill := range filterCatalogSkills("gamma", skills) {
		t.Errorf("gamma found %s", skill.QualifiedName())
	}
	if resourceDisplayName(skills[0]) != "acme:review" || resourceDisplayName(skills[3]) != "plain" {
		t.Fatal("display name")
	}
}

func TestWhereNamespaceLine(t *testing.T) {
	paths := Paths{Home: t.TempDir()}
	skills := pluginSkills()
	if line := strings.Join(whereResourceLines(paths, skills[0])[0], "\t"); !strings.Contains(line, "resource=skill:") || !strings.Contains(line, "\tnamespace=acme\t") {
		t.Fatal(line)
	}
	if line := strings.Join(whereResourceLines(paths, skills[3])[0], "\t"); strings.Contains(line, "namespace=") {
		t.Fatal(line)
	}
}

func TestIndexShowsPluginNamespace(t *testing.T) {
	paths := testPaths(t)
	target := makeSkill(t, paths, "", "alpha", "First")
	writePlugin(t, paths.Repo, `{"name":"acme"}`)
	openCodeHome := filepath.Join(paths.OpenCodeHome, "skills")
	if err := os.MkdirAll(openCodeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(openCodeHome, "acme-alpha")); err != nil {
		t.Fatal(err)
	}
	repositories := []BoundRepository{{Path: paths.Repo, Skills: []string{filepath.Join("skills", "alpha")}}}
	for _, familiar := range indexFamiliars(paths, repositories) {
		if familiar.Name == "opencode" {
			if len(familiar.Skills) != 1 || familiar.Skills[0].Namespace != "acme" {
				t.Fatalf("skills = %#v", familiar.Skills)
			}
			if resourceDisplayName(Skill{Kind: SkillKind, Name: "alpha", Namespace: "acme"}) != "acme:alpha" {
				t.Fatal("display")
			}
		}
	}
}
