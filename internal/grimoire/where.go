package grimoire

import (
	"errors"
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
			c.kv(familiarLine(c.Paths, familiar)...)
		}
	}
	return nil
}

// familiarLine is the boring key=value line for one familiar. A set
// GRIMOIRE_<FAMILIAR>_HOME override rides on the familiar's own line.
func familiarLine(p Paths, familiar familiarDefinition) []string {
	fields := []string{"familiar=" + familiar.name, "skills=" + familiar.resourceHome(p, SkillKind), "hooks=" + familiar.resourceHome(p, HookKind), "hook_activation=" + hookActivationLabel(familiar.name), fmt.Sprintf("active=%t", p.Familiar == familiar.name)}
	if name := familiarEnv[familiar.name]; name != "" {
		if value := os.Getenv(name); value != "" {
			fields = append(fields, "env="+name+"="+value)
		}
	}
	return fields
}

var familiarEnv = map[string]string{"claude": "GRIMOIRE_CLAUDE_HOME", "opencode": "GRIMOIRE_OPENCODE_HOME", "codex": "GRIMOIRE_CODEX_HOME"}

func (c *CLI) whereOverview() error {
	p := c.Paths
	if !c.Config.Boring {
		return c.whereRich()
	}
	c.kv("grimoire_home=" + p.ConfigHome)
	c.kv("config=" + p.ConfigFile())
	c.kv("bindings=" + p.BindingsFile())
	c.kv("familiar_marker=" + p.FamiliarFile())
	c.kv("catalog_skills=" + p.CatalogRoot(SkillKind))
	c.kv("catalog_hooks=" + p.CatalogRoot(HookKind))
	for _, name := range []string{"GRIMOIRE_HOME", "GRIMOIRE_REPO", "GRIMOIRE_OUTPUT"} {
		if value := os.Getenv(name); value != "" {
			c.kv("env="+name, "value="+value)
		}
	}
	for _, familiar := range familiarMetadata {
		c.kv(familiarLine(p, familiar)...)
	}
	repositories, err := whereRepositories(p)
	if err != nil {
		return err
	}
	for _, repository := range repositories {
		c.kv("repo=" + repository.Path)
	}
	return nil
}

// whereRepositories treats "nothing bound" as an empty list, not an error.
func whereRepositories(p Paths) ([]BoundRepository, error) {
	repositories, err := BoundRepositories(p)
	if errors.Is(err, errNoLibraryBound) {
		return nil, nil
	}
	return repositories, err
}

func (c *CLI) whereRich() error {
	p := c.Paths
	theme := c.theme(c.Out)
	page := newPageWidth(theme, theme.columns)
	row := func(label, value string) string {
		prefix := ""
		if key, rest, ok := strings.Cut(value, "="); ok && label == "env" {
			prefix, value = key+"=", rest
		}
		return "   " + theme.Paint(fmt.Sprintf("%-9s", label)+prefix+trimPathLeft(value, max(1, page.Inner-14-len(prefix))), Dim)
	}
	body := []string{page.Section("Grimoire")}
	for _, r := range [][2]string{{"home", p.ConfigHome}, {"config", p.ConfigFile()}, {"bindings", p.BindingsFile()}, {"familiar", p.FamiliarFile()}, {"skills", p.CatalogRoot(SkillKind)}, {"hooks", p.CatalogRoot(HookKind)}} {
		body = append(body, row(r[0], r[1]))
	}
	for _, name := range []string{"GRIMOIRE_HOME", "GRIMOIRE_OUTPUT"} {
		if value := os.Getenv(name); value != "" {
			body = append(body, row("env", name+"="+value))
		}
	}
	body = append(body, "", page.Section("Familiars"))
	for _, familiar := range familiarMetadata {
		title := theme.Paint(familiar.label, Cyan)
		if p.Familiar == familiar.name {
			title += theme.Paint("  (active)", Dim)
		}
		body = append(body, "  "+title,
			row("skills", familiar.resourceHome(p, SkillKind)),
			row("hooks", familiar.resourceHome(p, HookKind)))
		if name := familiarEnv[familiar.name]; name != "" {
			if value := os.Getenv(name); value != "" {
				body = append(body, row("env", name+"="+value))
			}
		}
	}
	body = append(body, "", page.Section("Repositories"))
	repositories, err := whereRepositories(p)
	if err != nil {
		return err
	}
	if len(repositories) == 0 {
		body = append(body, "   "+page.Quiet("none bound"))
	}
	for _, repository := range repositories {
		body = append(body, row("repo", repository.Path))
	}
	if value := os.Getenv("GRIMOIRE_REPO"); value != "" {
		body = append(body, row("env", "GRIMOIRE_REPO="+value))
	}
	fmt.Fprintln(c.Out)
	writeLines(c.Out, page.Bind(body, "grimoire", "where", ""))
	fmt.Fprintln(c.Out)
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
	head := []string{"resource=" + skill.Selector()}
	if skill.Namespace != "" && skill.Kind == SkillKind {
		head = append(head, "namespace="+skill.Namespace)
	}
	lines := [][]string{append(head, "source="+skill.Dir, "marker="+skill.MarkerPath())}
	catalogLink := filepath.Join(paths.CatalogRoot(skill.Kind), skill.LinkName())
	state := "linked"
	switch verifyInstalledLink(catalogLink, skill.Dir) {
	case linkAbsent:
		state = "missing"
	case linkBlocked:
		state = "blocked"
	}
	lines = append(lines, []string{"catalog_link=" + catalogLink, "status=" + state})
	for _, familiar := range familiarMetadata {
		link := filepath.Join(familiar.resourceHome(paths, skill.Kind), skill.LinkName())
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
