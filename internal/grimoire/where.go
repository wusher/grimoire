package grimoire

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// where prints locations as plain tab-separated key=value lines so scripts can
// read them from any working directory. It never changes anything.
func (c *CLI) where(args []string) (int, error) {
	sourceOnly := false
	var rest []string
	for _, arg := range args {
		if arg == "--source" {
			sourceOnly = true
		} else if strings.HasPrefix(arg, "--") {
			return 1, fmt.Errorf("unknown where option %s", arg)
		} else {
			rest = append(rest, arg)
		}
	}
	if len(rest) > 0 && rest[0] == "familiar" && len(rest) == 2 {
		if sourceOnly {
			return 1, fmt.Errorf("--source needs a resource, not a familiar")
		}
		return 0, c.whereFamiliar(rest[1])
	}
	if len(rest) > 1 {
		return 1, fmt.Errorf("where accepts at most one resource selector, or: familiar NAME")
	}
	if len(rest) == 0 {
		if sourceOnly {
			return 1, fmt.Errorf("--source needs a resource selector")
		}
		return 0, c.whereOverview()
	}
	return 0, c.whereResource(rest[0], sourceOnly)
}

func (c *CLI) kv(fields ...string) { fmt.Fprintln(c.Out, strings.Join(fields, "\t")) }

func (c *CLI) whereFamiliar(raw string) error {
	name, err := normalizeFamiliar(raw)
	if err != nil {
		return err
	}
	for _, familiar := range familiarMetadata {
		if familiar.name == name {
			c.kv("familiar="+name, "skills="+familiar.resourceHome(c.Paths, SkillKind), "hooks="+familiar.resourceHome(c.Paths, HookKind), "hook_activation="+hookActivationLabel(name), fmt.Sprintf("active=%t", c.Paths.Familiar == name))
		}
	}
	return nil
}

func (c *CLI) whereOverview() error {
	p := c.Paths
	c.kv("grimoire_home=" + p.ConfigHome)
	c.kv("config=" + p.ConfigFile())
	c.kv("bindings=" + p.BindingsFile())
	c.kv("familiar_marker=" + p.FamiliarFile())
	c.kv("catalog_skills=" + p.CatalogRoot(SkillKind))
	c.kv("catalog_hooks=" + p.CatalogRoot(HookKind))
	for _, name := range []string{"GRIMOIRE_HOME", "GRIMOIRE_CLAUDE_HOME", "GRIMOIRE_OPENCODE_HOME", "GRIMOIRE_CODEX_HOME", "GRIMOIRE_REPO", "GRIMOIRE_OUTPUT"} {
		if value := os.Getenv(name); value != "" {
			c.kv("env="+name, "value="+value)
		}
	}
	for _, familiar := range familiarMetadata {
		c.kv("familiar="+familiar.name, "skills="+familiar.resourceHome(p, SkillKind), "hooks="+familiar.resourceHome(p, HookKind), "hook_activation="+hookActivationLabel(familiar.name), fmt.Sprintf("active=%t", p.Familiar == familiar.name))
	}
	repositories, err := BoundRepositories(p)
	if err != nil {
		return err
	}
	for _, repository := range repositories {
		c.kv("repo=" + repository.Path)
	}
	return nil
}

func (c *CLI) whereResource(selector string, sourceOnly bool) error {
	catalog, err := LoadCatalog(c.Paths)
	if err != nil {
		return err
	}
	skill, err := catalog.Find(selector)
	if err != nil {
		return err
	}
	if skill == nil {
		return fmt.Errorf("no skill or hook called %s", selector)
	}
	if sourceOnly {
		fmt.Fprintln(c.Out, skill.Dir)
		return nil
	}
	for _, line := range whereResourceLines(c.Paths, *skill) {
		c.kv(line...)
	}
	return nil
}

// whereResourceLines is shared by `grimoire where NAME` and the toc detail view.
func whereResourceLines(paths Paths, skill Skill) [][]string {
	lines := [][]string{{"resource=" + skill.Selector(), "source=" + skill.Dir, "marker=" + skill.MarkerPath()}}
	catalogLink := filepath.Join(paths.CatalogRoot(skill.Kind), skill.Name)
	state := "linked"
	switch verifyInstalledLink(catalogLink, skill.Dir) {
	case linkAbsent:
		state = "missing"
	case linkBlocked:
		state = "blocked"
	}
	lines = append(lines, []string{"catalog_link=" + catalogLink, "status=" + state})
	for _, familiar := range familiarMetadata {
		link := filepath.Join(familiar.resourceHome(paths, skill.Kind), skill.Name)
		if verifyInstalledLink(link, skill.Dir) == linkVerified {
			installedLine := []string{"familiar=" + familiar.name, "installed=" + link}
			if skill.Kind == HookKind {
				installedLine = append(installedLine, "hook_activation="+hookActivationLabel(familiar.name))
			}
			lines = append(lines, installedLine)
		} else {
			lines = append(lines, []string{"familiar=" + familiar.name, "installed=not installed"})
		}
	}
	return lines
}
