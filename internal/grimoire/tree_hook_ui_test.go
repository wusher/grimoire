package grimoire

import (
	"strings"
	"testing"
)

func TestHookGroupsStayDistinctFromSkillGroups(t *testing.T) {
	skills := []Skill{
		{Name: "a", Dir: "/r/skills/g/a", Group: "skills/g", Repository: "/r"},
		{Name: "b", Dir: "/r/hooks/g/b", Group: "hooks/g", Kind: HookKind, Repository: "/r"},
		{Name: "c", Dir: "/r/hooks/g/c", Group: "hooks/g", Kind: HookKind, Repository: "/r"},
	}
	rows := NewSkillTree(skills).Rows("", map[string]bool{"g": true, "hook:g": true})
	var groups []PickerRow
	for _, row := range rows {
		if row.Group {
			groups = append(groups, row)
		}
	}
	if len(groups) != 2 || groups[0].Name == groups[1].Name {
		t.Fatalf("groups = %#v", groups)
	}
	counts := groups[0].Description + "|" + groups[1].Description
	if !strings.Contains(counts, "1 skill") || !strings.Contains(counts, "2 hooks") {
		t.Fatalf("counts = %s", counts)
	}
}

func TestResourceCountLabelMixed(t *testing.T) {
	got := resourceCountLabel([]Skill{{Name: "a"}, {Name: "b", Kind: HookKind}})
	if got != "1 skill, 1 hook" {
		t.Fatal(got)
	}
}

func TestTextLineKeepsCommandStart(t *testing.T) {
	page := Page{Inner: 40, theme: Theme{}}
	line := page.TextLine("command", "run-guard.sh --flag /very/long/path/that/goes/on/and/on")
	if !strings.Contains(line, "run-guard.sh") {
		t.Fatal(line)
	}
}

func TestAmbiguousQualifiedSelectorSuggestsRepositoryPath(t *testing.T) {
	skills := []Skill{{Name: "x", Dir: "/a/x", Group: "one"}, {Name: "x", Dir: "/b/x", Group: "two"}}
	_, err := (&CLI{}).chooseSkills([]string{"skill:x"}, skills, "bound", "bind")
	if err == nil || strings.Contains(err.Error(), "use skill:x or hook:x") || !strings.Contains(err.Error(), "repository path") {
		t.Fatal(err)
	}
}
