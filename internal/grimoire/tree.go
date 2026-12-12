package grimoire

import (
	"fmt"
	"sort"
	"strings"
)

type PickerRow struct {
	Group       bool
	Name        string
	Description string
	Skills      []Skill
	Open        bool
}

type SkillTree struct {
	skills               []Skill
	groups               []string
	multipleRepositories bool
}

func NewSkillTree(skills []Skill) SkillTree {
	multipleRepositories := multipleSkillRepositories(skills)
	held := map[string]bool{}
	for _, skill := range skills {
		if group := treeGroupKey(skill, multipleRepositories); group != "" {
			held[group] = true
		}
	}
	groups := make([]string, 0, len(held))
	for group := range held {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	return SkillTree{skills: append([]Skill(nil), skills...), groups: groups, multipleRepositories: multipleRepositories}
}

func (t SkillTree) GroupNames() []string { return append([]string(nil), t.groups...) }

func (t SkillTree) Rows(query string, open map[string]bool) []PickerRow {
	byGroup := map[string][]Skill{}
	for _, skill := range t.skills {
		group := treeGroupKey(skill, t.multipleRepositories)
		byGroup[group] = append(byGroup[group], skill)
	}
	names := append([]string(nil), t.groups...)
	if len(byGroup[""]) > 0 {
		names = append([]string{""}, names...)
	}
	filtering := strings.TrimSpace(query) != ""
	var rows []PickerRow
	for _, group := range names {
		found := rankSkills(query, byGroup[group])
		if filtering {
			if _, groupMatches := MatchScore(query, group); groupMatches {
				found = append([]Skill(nil), byGroup[group]...)
			}
		}
		if len(found) == 0 {
			continue
		}
		if group == "" {
			for _, skill := range found {
				rows = append(rows, skillRow(skill))
			}
			continue
		}
		shown := filtering || open[group]
		rows = append(rows, PickerRow{
			Group:       true,
			Name:        group,
			Description: resourceCountLabel(found),
			Skills:      found,
			Open:        shown,
		})
		if shown {
			for _, skill := range found {
				rows = append(rows, skillRow(skill))
			}
		}
	}
	return rows
}

func skillRow(skill Skill) PickerRow {
	name := skill.Name
	if skill.Kind == HookKind {
		name = "hook:" + name
	}
	description := skill.Description
	if skill.Kind == HookKind {
		summary := skill.HookSummary()
		if description == "" {
			description = summary
		} else {
			description += " · " + summary
		}
	}
	return PickerRow{Name: name, Description: description, Skills: []Skill{skill}}
}

// treeGroupKey keeps hook groups apart from skill groups that share a name.
func treeGroupKey(skill Skill, multipleRepositories bool) string {
	group := skillGroupKey(skill, multipleRepositories)
	if group != "" && skill.Kind == HookKind {
		return "hook:" + group
	}
	return group
}

// resourceCountLabel counts skills and hooks separately: "2 skills, 1 hook".
func resourceCountLabel(resources []Skill) string {
	hooks := 0
	for _, resource := range resources {
		if resource.Kind == HookKind {
			hooks++
		}
	}
	skills := len(resources) - hooks
	switch {
	case hooks == 0:
		return fmt.Sprintf("%d skill%s", skills, plural(skills))
	case skills == 0:
		return fmt.Sprintf("%d hook%s", hooks, plural(hooks))
	}
	return fmt.Sprintf("%d skill%s, %d hook%s", skills, plural(skills), hooks, plural(hooks))
}

func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}
