package grimoire

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type CLI struct {
	In          io.Reader
	Out         io.Writer
	Err         io.Writer
	Paths       Paths
	Config      Config
	setupErr    error
	familiarErr error
	configErr   error
}

func NewCLI(in io.Reader, out, errOut io.Writer) *CLI {
	paths, err := PathsFromEnv()
	var familiarErr error
	var config Config
	var configErr error
	if err == nil {
		paths.Familiar, familiarErr = configuredFamiliar(paths)
		config, configErr = configuredOptions(paths)
	}
	return &CLI{In: in, Out: out, Err: errOut, Paths: paths, Config: config, setupErr: err, familiarErr: familiarErr, configErr: configErr}
}

func (c *CLI) Run(_ context.Context, args []string) int {
	command := "help"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	help := command == "help" || command == "-h" || command == "--help"
	if c.setupErr != nil && !help {
		c.trouble(c.setupErr.Error())
		return 1
	}
	if c.familiarErr != nil && !help && command != "familiar" {
		c.trouble(c.familiarErr.Error())
		return 1
	}
	if c.configErr != nil && !help && command != "config" {
		c.trouble(c.configErr.Error())
		return 1
	}
	if commandNeedsFamiliar(command) && c.Paths.Familiar == "" {
		ready, err := c.ensureFamiliar()
		if err != nil {
			c.trouble(err.Error())
			return 1
		}
		if !ready {
			return 0
		}
	}
	var err error
	var code int
	switch command {
	case "help", "-h", "--help":
		c.help(c.Out)
	case "toc", "list", "ls":
		err = c.toc(args)
	case "familiar":
		code, err = c.configureFamiliar(args)
	case "config":
		code, err = c.configure(args)
	case "cast":
		code, err = c.cast(args)
	case "banish":
		code, err = c.banish(args)
	case "volley":
		code, err = c.volley(args)
	case "hone":
		err = c.hone(args)
	case "bind", "bond":
		code, err = c.bind(args)
	case "unbind", "unbond":
		code, err = c.unbind(args)
	case "index":
		code, err = c.index(args)
	case "update":
		code, err = c.update(args)
	case "where":
		code, err = c.where(args)
	case "effigy":
		code, err = c.effigy(args)
	default:
		c.trouble("no command called " + command)
		c.help(c.Err)
		return 1
	}
	if err != nil {
		c.trouble(err.Error())
		return 1
	}
	return code
}

type helpEntry struct {
	name, rich, plain string
}

type helpSection struct {
	title   string
	entries []helpEntry
}

var helpSections = []helpSection{
	{"the book", []helpEntry{
		{"toc | list | ls", "Opens the searchable catalog.", "List bound skills and hooks."},
	}},
	{"the spells", []helpEntry{
		{"cast [RESOURCE]", "Links one bound skill or hook; a Claude hook with activation metadata asks first (--yes confirms). Without a selector, opens the tree.", "Link one skill or hook; RESOURCE required; --yes confirms."},
		{"banish [RESOURCE]", "Removes one linked resource. Without a selector, opens the tree.", "Remove one linked skill or hook; RESOURCE required."},
		{"volley", "Links every skill and hook in the book.", "Link all bound skills and hooks."},
		{"effigy [RESOURCE]", "Zips one bound skill or hook. Without a selector, opens a picker.", "Write one resource zip file; RESOURCE required."},
	}},
	{"the binding", []helpEntry{
		{"bind [SELECTOR...]", "Adds and installs skills and hooks from this Git repository. Alias: bond.", "Add and install resources from this repository. Alias: bond."},
		{"unbind [SELECTOR...]", "Forgets bound skills. Hook selectors work too. Without selectors, opens the tree. Alias: unbond.", "Unbind resources; SELECTOR required. Alias: unbond."},
		{"  --replace-legacy-root", "Approves replacement of an old catalog-root link.", "Approve replacement of an old catalog-root link."},
		{"index", "Lists bound repositories and every familiar home.", "List repositories and familiar homes."},
		{"  --refresh", "Refreshes now and repairs managed links.", "Refresh now and repair managed links."},
		{"update [RESOURCE|REPO]", "Pulls bound repositories and reports changed skills and hooks. Without a selector, updates every repository.", "Pull repos; RESOURCE or REPO limits."},
		{"  --check", "Fetches only and reports what would change. Changes nothing.", "Fetch only; change nothing."},
		{"where [RESOURCE]", "Prints paths for Grimoire, a familiar, or one resource. --source prints only its source.", "Print paths; --source prints one source path."},
		{"  --source", "Prints only the source folder of RESOURCE.", "Print only the RESOURCE source path."},
		{"  familiar NAME", "Prints both homes for one familiar.", "Print one familiar's skills and hooks homes."},
		{"familiar [NAME]", "Chooses Global, Claude, OpenCode, or Codex.", "Set global, claude, opencode, or codex."},
		{"config boring [true|false]", "Turns minimal, non-interactive output on or off.", "Set minimal, non-interactive output."},
		{"config hookreview [true|false|on|off]", "Turns review of changed active hooks on or off (default on).", "Review changed active hooks on update."},
		{"hone", "Repairs the links you already installed.", "Repair installed links."},
		{"  --dry-run", "Shows the report. Changes nothing.", "Show the report without changes."},
		{"help | -h | --help", "Shows this page.", "Show this help."},
	}},
}

func (c *CLI) help(out io.Writer) {
	if c.Config.Boring {
		c.boringHelp(out)
		return
	}
	theme := c.theme(out)
	page := NewPage(theme)
	content := page
	body := []string{}
	if page.Inner >= 58 {
		body = drawSigil(tomeSigil, page, theme, Violet)
	} else {
		body = append(body, page.Centered(theme.Paint("❦", Violet)))
	}
	if len(body) > 0 {
		body = append(body, "")
	}
	help := []string{content.Section("how to say it"), ""}
	help = append(help, content.Centered(theme.Paint("grimoire", Violet)+" "+theme.Paint("<command> [arguments]", Dim)), "")
	for _, section := range helpSections {
		rows := make([][2]string, 0, len(section.entries))
		for _, entry := range section.entries {
			rows = append(rows, [2]string{entry.name, entry.rich})
		}
		help = appendHelpBlock(help, content, theme, section.title, rows)
	}
	help = append(help, content.Section("worth knowing"), "")
	for _, note := range []string{
		"Bind finds SKILL.md recursively and HOOK.md only below the top-level hooks/ folder.",
		"Use skill:NAME, hook:NAME or acme:NAME (plugin skill) when a bare name or path is ambiguous.",
		"The old unbind [SKILL...] form remains valid; hooks use hook:NAME.",
		"Only Claude hooks can be activated (cast asks first). Global, OpenCode and Codex hook links are storage only.",
		"Refresh can change code used by separately activated hooks; review updates before refreshing.",
		"Full-screen views redraw after a terminal resize.",
		"Pass names or paths to skip pickers in scripts.",
		"Global uses ~/.agents/skills and ~/.agents/hooks and is the default familiar.",
		"NO_COLOR=1 turns color off. GRIMOIRE_ICONS=0 turns icons off.",
	} {
		lines := wrapWords(note, max(1, content.Inner-8))
		for index, line := range lines {
			marker := "      "
			if index == 0 {
				marker = "   " + theme.Paint("·", Amber) + "  "
			}
			help = append(help, marker+theme.Paint(line, Grey))
		}
	}
	contentPad := strings.Repeat(" ", max(0, (page.Inner-content.Inner)/2))
	for _, line := range help {
		if line == "" {
			body = append(body, "")
		} else {
			body = append(body, contentPad+line)
		}
	}
	fmt.Fprintln(out)
	writeLines(out, page.Bind(body, "grimoire", "keeps agent resources in one book", "grimoire toc  ·  grimoire cast"))
	fmt.Fprintln(out)
}

func (c *CLI) boringHelp(out io.Writer) {
	fmt.Fprintln(out, "Usage: grimoire <command> [arguments]")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Commands:")
	for _, section := range helpSections {
		for _, entry := range section.entries {
			line := plainHelpLine(entry, plainHelpColumn())
			if visibleWidth(line) > c.theme(out).columns {
				c.writeResponsive(out, "", Grey, strings.TrimSpace(line), Grey)
			} else {
				fmt.Fprintln(out, line)
			}
		}
	}
}

// plainHelpColumn returns the column where plain help descriptions start.
func plainHelpColumn() int {
	width := 0
	for _, section := range helpSections {
		for _, entry := range section.entries {
			if measured := visibleWidth(strings.TrimSpace(entry.name)); measured > width {
				width = measured
			}
		}
	}
	return 2 + width + 1
}

// plainHelpLine renders one plain help row and keeps the indent of sub-commands.
func plainHelpLine(entry helpEntry, column int) string {
	name := strings.TrimSpace(entry.name)
	indent := 2 + len(entry.name) - len(name)
	padding := column - indent - visibleWidth(name)
	if padding < 1 {
		padding = 1
	}
	return strings.Repeat(" ", indent) + name + strings.Repeat(" ", padding) + entry.plain
}

func appendHelpBlock(body []string, page Page, theme Theme, name string, rows [][2]string) []string {
	body = append(body, page.Section(name), "")
	for _, row := range rows {
		color := Violet
		if strings.HasPrefix(row[0], " ") {
			color = Amber
		}
		if page.Inner < 56 || visibleWidth(row[0]) > 22 {
			head := "    " + theme.Paint(strings.TrimSpace(row[0]), color)
			body = append(body, head)
			for _, line := range wrapWords(row[1], max(1, page.Inner-8)) {
				body = append(body, "        "+theme.Paint(line, Dim))
			}
			continue
		}
		head := "    " + theme.Paint(fmt.Sprintf("%-22s", row[0]), color)
		description := wrapWords(row[1], page.Inner-26)
		if len(description) == 0 {
			body = append(body, head)
			continue
		}
		body = append(body, head+theme.Paint(description[0], Dim))
		for _, line := range description[1:] {
			body = append(body, strings.Repeat(" ", 26)+theme.Paint(line, Dim))
		}
	}
	return append(body, "")
}

func (c *CLI) toc(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("toc takes no arguments")
	}
	catalog, err := LoadCatalog(c.Paths)
	if err != nil {
		return err
	}
	if !c.Config.Boring && len(catalog.Skills) > 0 {
		if input, output, ok := terminalFiles(c.In, c.Out); ok {
			err := (CatalogBrowser{In: input, Out: output, Theme: c.theme(output), Familiar: c.Paths.Familiar, Paths: c.Paths, Upstream: c.upstreamLines(catalogRepositories(catalog.Skills))}).Browse(catalog.Skills)
			c.warnCatalog(catalog)
			return err
		}
	}
	c.printTOC(catalog)
	c.warnCatalog(catalog)
	return nil
}

func (c *CLI) printTOC(catalog Catalog) {
	if c.Config.Boring {
		if len(catalog.Skills) == 0 {
			c.writeResponsive(c.Out, "", Grey, "no bound skills or hooks", Grey)
			return
		}
		for _, skill := range catalog.Skills {
			status := "not installed"
			switch {
			case skill.HookActive():
				status = "active"
			case skill.Kind == HookKind && skill.Installed():
				status = "linked"
			case skill.Installed():
				status = "installed"
			}
			link := ""
			if skill.Installed() {
				if links := skill.LinkPaths(); len(links) > 0 {
					link = links[0]
				}
			}
			// Columns stay on one line so scripts can split them on tabs.
			line := resourceDisplayName(skill) + "\t" + status + "\tsource=" + skill.Dir + "\tlink=" + link
			if skill.Kind == HookKind {
				line += "\t" + strings.Join(hookFields(skill), "\t")
				line += "\tactivation=" + hookActivationLabel(c.Paths.Familiar)
			}
			fmt.Fprintln(c.Out, line)
		}
		for _, line := range c.upstreamLines(catalogRepositories(catalog.Skills)) {
			fmt.Fprintln(c.Out, "upstream\t"+line[0]+"\t"+line[1])
		}
		return
	}
	theme := c.theme(c.Out)
	page := newPageWidth(theme, theme.columns)
	body := []string{}
	installed := 0
	if len(catalog.Skills) == 0 {
		body = append(body,
			page.Centered(theme.Paint("no skills or hooks in this book yet", Grey)),
			"",
			page.Centered(theme.Paint("add them with: grimoire bind", Dim)),
		)
	} else {
		body, installed, _ = tocSkillBodyFor(c.Paths.Familiar, page, theme, catalog.Skills, multipleSkillRepositories(catalog.Skills), "")
		body = append(upstreamBody(page, theme, c.upstreamLines(catalogRepositories(catalog.Skills))), body...)
	}
	folio := "an empty book"
	if len(catalog.Skills) > 0 {
		folio = tocFolioFor(catalog.Skills, installed, c.Paths.Familiar)
	} else if c.Paths.Familiar != "" {
		folio += "  ·  familiar: " + c.Paths.Familiar
	}
	fmt.Fprintln(c.Out)
	writeLines(c.Out, page.Bind(body, "grimoire", "table of contents", folio))
	fmt.Fprintln(c.Out)
}

func tocFolio(installed, total int, familiar string) string {
	return fmt.Sprintf("%d of %d installed  ·  ❦  ·  familiar: %s", installed, total, familiar)
}

// tocFolioFor reports skills as installed and hooks as active or linked, so a
// linked-only hook is never counted as installed.
func tocFolioFor(skills []Skill, installedSkills int, familiar string) string {
	hooks, active, linked := hookCounts(skills)
	if hooks == 0 {
		return tocFolio(installedSkills, len(skills), familiar)
	}
	return fmt.Sprintf("%d of %d skills installed  ·  hooks: %d active, %d linked of %d  ·  ❦  ·  familiar: %s", installedSkills, len(skills)-hooks, active, linked, hooks, familiar)
}

func hookCounts(skills []Skill) (hooks, active, linked int) {
	for _, skill := range skills {
		if skill.Kind != HookKind {
			continue
		}
		hooks++
		if skill.HookActive() {
			active++
		} else if skill.HookLinked() {
			linked++
		}
	}
	return hooks, active, linked
}

// hookFields lists a hook's event, matcher and command as key=value fields.
func hookFields(skill Skill) []string {
	spec := skill.Hook
	if spec == nil || !spec.Declared || spec.Problem != "" {
		return []string{"event=", "matcher=", "command="}
	}
	return []string{"event=" + spec.Event, "matcher=" + spec.Matcher, "command=" + spec.Command}
}

func tocSkillBody(page Page, theme Theme, skills []Skill, multipleRepositories bool) ([]string, int) {
	body, installed, _ := tocSkillBodyAt(page, theme, skills, multipleRepositories, "")
	return body, installed
}

// tocSkillBodyAt also marks the selected entry (by identity) and reports the
// first line of every entry so a viewport can follow the selection.
func tocSkillBodyAt(page Page, theme Theme, skills []Skill, multipleRepositories bool, selected string) ([]string, int, map[string]int) {
	return tocSkillBodyFor("", page, theme, skills, multipleRepositories, selected)
}

// tocSkillBodyFor also states, for a familiar that cannot activate hooks, that
// its linked hooks are storage only.
func tocSkillBodyFor(familiar string, page Page, theme Theme, skills []Skill, multipleRepositories bool, selected string) ([]string, int, map[string]int) {
	body := []string{}
	starts := map[string]int{}
	installed := 0
	var plain, hooks []Skill
	for _, skill := range skills {
		if skill.Kind == HookKind {
			hooks = append(hooks, skill)
		} else {
			plain = append(plain, skill)
		}
	}
	groups := orderedGroupsFor(plain, multipleRepositories)
	if len(hooks) > 0 {
		groups = append(groups, skillGroup{name: hooksChapter, skills: hooks})
	}
	for index, group := range groups {
		label := group.name
		if label == "" {
			label = "loose leaves"
		}
		hookChapter := len(hooks) > 0 && index == len(groups)-1
		note := ""
		if hookChapter {
			_, active, linked := hookCounts(group.skills)
			note = fmt.Sprintf("%d active · %d linked of %d", active, linked, len(group.skills))
			if hookStorageOnly(familiar) {
				note = fmt.Sprintf("%d linked of %d · storage only", linked, len(group.skills))
			}
		} else {
			groupInstalled := 0
			for _, skill := range group.skills {
				if skill.Installed() {
					groupInstalled++
				}
			}
			note = fmt.Sprintf("%d of %d installed", groupInstalled, len(group.skills))
		}
		body = append(body, page.Chapter(index+1, label, note)...)
		for _, skill := range group.skills {
			isInstalled := skill.Installed()
			status := theme.Tag("skull", Red) + theme.Paint(fmt.Sprintf("%-9s", "not cast"), Blood)
			switch {
			case skill.HookActive():
				isInstalled = true
				status = theme.Tag("candle", Amber) + theme.Paint(fmt.Sprintf("%-9s", "active"), Green)
			case skill.Kind == HookKind && isInstalled:
				status = theme.Tag("candle", Amber) + theme.Paint(fmt.Sprintf("%-9s", "linked"), Amber)
			case isInstalled:
				status = theme.Tag("candle", Amber) + theme.Paint(fmt.Sprintf("%-9s", "installed"), Green)
			}
			if skill.Kind != HookKind && isInstalled {
				installed++
			}
			name := skill.QualifiedName()
			if skill.Kind == HookKind {
				name = theme.Tag("hook", Magenta) + "hook:" + name
			}
			starts[skill.identity()] = len(body)
			body = append(body, page.EntryMarked(name, status, isInstalled, selected != "" && skill.identity() == selected))
			for _, line := range tocPaths(skill) {
				body = append(body, page.PathLine(line.label, line.path))
			}
			if skill.Description != "" {
				body = append(body, page.Blurb(skill.Description)...)
			}
			if skill.Kind == HookKind {
				for _, line := range tocHookLines(skill) {
					body = append(body, page.TextLine(line.label, line.path))
				}
				if hookStorageOnly(familiar) {
					body = append(body, page.TextLine("activation", "storage only · "+hookStorageNote(familiar)))
				}
			}
		}
		if index < len(groups)-1 {
			body = append(body, "")
		}
	}
	return body, installed, starts
}

const hooksChapter = "hooks"

type skillGroup struct {
	name   string
	skills []Skill
}

func orderedGroups(skills []Skill) []skillGroup {
	return orderedGroupsFor(skills, multipleSkillRepositories(skills))
}

func orderedGroupsFor(skills []Skill, multipleRepositories bool) []skillGroup {
	held := map[string][]Skill{}
	for _, skill := range skills {
		group := skillGroupKey(skill, multipleRepositories)
		held[group] = append(held[group], skill)
	}
	names := make([]string, 0, len(held))
	for name := range held {
		if name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if _, ok := held[""]; ok {
		names = append([]string{""}, names...)
	}
	groups := make([]skillGroup, 0, len(names))
	for _, name := range names {
		groups = append(groups, skillGroup{name: name, skills: held[name]})
	}
	return groups
}

func roman(number int) string {
	values := []struct {
		value int
		mark  string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
	var out strings.Builder
	for _, item := range values {
		for number >= item.value {
			out.WriteString(item.mark)
			number -= item.value
		}
	}
	return out.String()
}

func (c *CLI) cast(args []string) (int, error) {
	yes := false
	rest := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--yes" {
			yes = true
			continue
		}
		rest = append(rest, arg)
	}
	args = rest
	catalog, err := LoadCatalog(c.Paths)
	if err != nil {
		return 1, err
	}
	if len(catalog.Clashes) > 0 {
		c.warnCatalog(catalog)
		return 1, fmt.Errorf("nothing was installed")
	}
	chosen, err := c.choose(args, catalog, catalog.Available(), "install")
	if err != nil {
		return 1, err
	}
	if len(chosen) == 0 {
		c.note("nothing picked")
		return 0, nil
	}
	var activations []Skill
	for _, resource := range chosen {
		if _, ok := HookActivation(c.Paths, resource); ok {
			activations = append(activations, resource)
		}
	}
	confirmed := false
	if len(activations) > 0 {
		if c.Config.Boring && !yes {
			return 1, fmt.Errorf("activating a hook edits %s; rerun with --yes to confirm in boring mode", c.Paths.ClaudeSettingsPath())
		}
		confirmed = yes || c.confirmActivation(activations)
	}
	code, err := c.installResources(chosen, true)
	if err != nil || code != 0 {
		return code, err
	}
	if len(activations) > 0 && !confirmed {
		c.note("hook linked but not activated; run grimoire cast again and confirm to edit settings.json")
	}
	for _, resource := range activations {
		if !confirmed {
			break
		}
		result := ActivateHook(c.Paths, resource)
		c.writeResponsive(c.Out, "hook", Grey, "hook:"+resource.Name+" "+string(result.Status)+": "+result.Message, Grey)
		if result.Status == ActivationFailed {
			code = 1
		}
	}
	return code, nil
}

// confirmActivation shows exactly what will run and asks for an explicit yes.
func (c *CLI) confirmActivation(hooks []Skill) bool {
	for _, resource := range hooks {
		want, _ := HookActivation(c.Paths, resource)
		fmt.Fprintf(c.Err, "hook:%s will run on Claude %s", resource.Name, want.Event)
		if want.Matcher != "" {
			fmt.Fprintf(c.Err, " (matcher %s)", want.Matcher)
		}
		fmt.Fprintf(c.Err, ":\n  %s\n", want.Command)
	}
	fmt.Fprintf(c.Err, "Add %d hook entr%s to %s? Hooks run arbitrary commands. [y/N] ", len(hooks), map[bool]string{true: "y", false: "ies"}[len(hooks) == 1], c.Paths.ClaudeSettingsPath())
	line := make([]byte, 0, 16)
	one := make([]byte, 1)
	for len(line) < 64 {
		n, err := c.In.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				break
			}
			line = append(line, one[0])
		}
		if err != nil {
			break
		}
	}
	answer := strings.ToLower(strings.TrimSpace(string(line)))
	return answer == "y" || answer == "yes"
}

func (c *CLI) installResources(chosen []Skill, showArt bool) (int, error) {
	results := make([]InstallResult, 0, len(chosen))
	blocked := false
	for _, resource := range chosen {
		result := Install(c.Paths, resource)
		results = append(results, result)
		blocked = blocked || result.Status == InstallBlocked
		c.writeInstallResult(result)
	}
	if showArt && !blocked && !c.Config.Boring {
		theme := c.theme(c.Out)
		page := NewPage(theme)
		if art := drawSigil(wandSigil, page, theme, Violet); len(art) > 0 {
			fmt.Fprintln(c.Out)
			for _, line := range art {
				fmt.Fprintln(c.Out, page.Indent(line))
			}
		}
	}
	if !c.Config.Boring {
		c.installSummary(results, "linked into")
	}
	if blocked && !showArt {
		c.note("binding saved; fix the blocked destination, then rerun grimoire bind to retry installation")
	}
	if blocked {
		return 1, nil
	}
	return 0, nil
}

func (c *CLI) banish(args []string) (int, error) {
	catalog, err := LoadCatalog(c.Paths)
	if err != nil {
		return 1, err
	}
	chosen, err := c.choose(args, catalog, catalog.Installed(), "remove")
	if err != nil {
		return 1, err
	}
	if len(chosen) == 0 {
		c.note("nothing picked")
		return 0, nil
	}
	results := make([]InstallResult, 0, len(chosen))
	blocked := false
	for _, skill := range chosen {
		result := Uninstall(c.Paths, skill)
		results = append(results, result)
		blocked = blocked || result.Status == InstallBlocked
		c.writeInstallResult(result)
		if skill.Kind == HookKind && result.Status != InstallBlocked {
			if activation := DeactivateHook(c.Paths, skill); activation.Status != ActivationAbsent || activation.Message != "no settings entry owned by Grimoire" {
				c.writeResponsive(c.Out, "hook", Grey, "hook:"+skill.Name+" "+string(activation.Status)+": "+activation.Message, Grey)
				blocked = blocked || activation.Status == ActivationFailed
			}
		}
	}
	if !blocked && !c.Config.Boring {
		theme := c.theme(c.Out)
		page := NewPage(theme)
		if art := drawSigil(bladeSigil, page, theme, Violet); len(art) > 0 {
			fmt.Fprintln(c.Out)
			for _, line := range art {
				fmt.Fprintln(c.Out, page.Indent(line))
			}
		}
	}
	if !c.Config.Boring {
		c.installSummary(results, "cut from")
	}
	if blocked {
		return 1, nil
	}
	return 0, nil
}

func (c *CLI) choose(args []string, catalog Catalog, pool []Skill, verb string) ([]Skill, error) {
	if len(args) > 1 {
		return nil, fmt.Errorf("%s accepts at most one resource selector", verb)
	}
	if len(args) == 1 {
		skill, err := catalog.Find(args[0])
		if err != nil {
			return nil, err
		}
		if skill == nil {
			return nil, fmt.Errorf("no skill or hook called %s", args[0])
		}
		return []Skill{*skill}, nil
	}
	if len(pool) == 0 {
		c.note("no skills left to " + verb + "; no hooks left")
		return nil, nil
	}
	if c.Config.Boring {
		command := map[string]string{"install": "cast", "remove": "banish", "pack": "effigy"}[verb]
		return nil, fmt.Errorf("boring mode has no picker; use grimoire %s SKILL or hook:NAME", command)
	}
	inFile, inOK := c.In.(*os.File)
	errFile, errOK := c.Err.(*os.File)
	if !inOK || !errOK {
		return nil, fmt.Errorf("this terminal cannot show a picker. Pass a name instead")
	}
	return (Picker{In: inFile, Out: errFile, Prompt: verb + " which?", Theme: c.theme(errFile)}).Pick(pool)
}

func (c *CLI) installSummary(results []InstallResult, where string) {
	theme := c.theme(c.Out)
	page := NewPage(theme)
	counts := map[InstallStatus]int{}
	names := make([]string, 0, len(results))
	for _, result := range results {
		counts[result.Status]++
		names = append(names, resourceDisplayName(result.Skill))
	}
	words := []string{}
	order := []struct {
		status InstallStatus
		word   string
		color  Color
	}{{Installed, "installed", Green}, {AlreadyStatus, "already there", Grey}, {Removed, "removed", Cyan}, {Missing, "not installed", Grey}, {InstallBlocked, "blocked", Red}}
	for _, item := range order {
		if count := counts[item.status]; count > 0 {
			words = append(words, theme.Paint(strconv.Itoa(count)+" "+item.word, item.color))
		}
	}
	rule := theme.Paint(strings.Repeat("─", 12)+" ✦ "+strings.Repeat("─", 12), Dim)
	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, page.Indent(page.Centered(clipVisible(rule, page.Inner))))
	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, page.Indent(page.Centered(theme.Paint(theme.Trim(strings.Join(names, "  ·  "), page.Inner), Violet))))
	fmt.Fprintln(c.Out, page.Indent(page.Centered(clipVisible(strings.Join(words, theme.Paint("  ·  ", Dim)), page.Inner))))
	fmt.Fprintln(c.Out)
	homes := map[string]bool{}
	for _, result := range results {
		for _, home := range result.Skill.LinkPaths() {
			homes[filepath.Dir(home)] = true
		}
	}
	orderedHomes := make([]string, 0, len(homes))
	for home := range homes {
		orderedHomes = append(orderedHomes, home)
	}
	sort.Strings(orderedHomes)
	for index, home := range orderedHomes {
		lead := "and"
		if index == 0 {
			lead = where
		}
		line := theme.Trim(lead+" "+shortPath(home, c.Paths.Home)+"/", page.Inner)
		fmt.Fprintln(c.Out, page.Indent(page.Centered(page.Quiet(line))))
	}
}

func installResultStyle(status InstallStatus) (string, Color) {
	icon, color := "cross", Red
	switch status {
	case Installed:
		icon, color = "check", Green
	case Removed:
		icon, color = "trash", Cyan
	case AlreadyStatus:
		icon, color = "star", Grey
	case Missing:
		icon, color = "circle", Grey
	}
	return icon, color
}

func (c *CLI) writeInstallResult(result InstallResult) {
	icon, color := installResultStyle(result.Status)
	if c.Config.Boring {
		icon = ""
	}
	message := result.Message
	if result.Skill.Kind == HookKind && hookStorageOnly(c.Paths.Familiar) {
		switch result.Status {
		case Installed:
			message = "linked (storage only; not activated: " + hookStorageNote(c.Paths.Familiar) + ")"
		case AlreadyStatus:
			message += " (storage only; not activated)"
		}
	}
	c.writeResponsive(c.Out, icon, color, resourceDisplayName(result.Skill)+" "+message, color)
	for _, change := range result.Changes {
		c.writePathChange(c.Out, change)
	}
}

func (c *CLI) volley(args []string) (int, error) {
	if len(args) != 0 {
		return 1, fmt.Errorf("volley takes no arguments")
	}
	catalog, err := LoadCatalog(c.Paths)
	if err != nil {
		return 1, err
	}
	if len(catalog.Clashes) > 0 {
		c.warnCatalog(catalog)
		return 1, fmt.Errorf("nothing was installed")
	}
	installed, skipped := []InstallResult{}, []InstallResult{}
	failed := []InstallResult{}
	for _, skill := range catalog.Skills {
		result := Install(c.Paths, skill)
		switch result.Status {
		case Installed:
			installed = append(installed, result)
		case AlreadyStatus:
			skipped = append(skipped, result)
		default:
			failed = append(failed, result)
		}
	}
	if c.Config.Boring {
		for _, result := range installed {
			c.writeInstallResult(result)
		}
		for _, result := range failed {
			c.writeInstallResult(result)
		}
		if len(skipped) > 0 {
			c.note(fmt.Sprintf("%d already installed", len(skipped)))
		}
		c.writeResponsive(c.Out, "", Grey, fmt.Sprintf("installed=%d skipped=%d failed=%d", len(installed), len(skipped), len(failed)), Grey)
	} else {
		theme := c.theme(c.Out)
		input, inputOK := c.In.(*os.File)
		output, outputOK := c.Out.(*os.File)
		if inputOK && outputOK {
			names := make([]string, 0, len(catalog.Skills))
			for _, skill := range catalog.Skills {
				names = append(names, skill.Name)
			}
			playFireworks(input, output, theme, names)
		}
		for _, result := range installed {
			c.writeInstallResult(result)
		}
		for _, result := range failed {
			c.writeInstallResult(result)
		}
		if len(skipped) > 0 {
			c.note(fmt.Sprintf("%d already installed", len(skipped)))
		}
		c.writeResponsive(c.Out, "flame", Amber, fmt.Sprintf("installed %d, skipped %d, failed %d", len(installed), len(skipped), len(failed)), map[bool]Color{true: Red, false: Grey}[len(failed) > 0])
	}
	if len(failed) > 0 {
		return 1, nil
	}
	return 0, nil
}

var playFireworks = runFireworks

func (c *CLI) hone(args []string) error {
	dryRun := false
	for _, arg := range args {
		if arg != "--dry-run" {
			return fmt.Errorf("unknown hone option %s", arg)
		}
		dryRun = true
	}
	changes, err := Hone(c.Paths, dryRun)
	if err != nil {
		changes = nil
	}
	if c.Config.Boring {
		if dryRun {
			c.writeResponsive(c.Out, "", Grey, "dry run; nothing was changed", Grey)
		}
		if err == nil && len(changes) == 0 {
			c.writeResponsive(c.Out, "", Grey, "nothing to repair", Grey)
		}
		for _, change := range changes {
			action := change.Action
			if dryRun {
				switch action {
				case "fixed":
					action = "would fix"
				case "removed":
					action = "would remove"
				case "adopted":
					action = "would adopt"
				case "renamed":
					action = "would rename"
				case "catalog":
					action = "would move"
				case "released":
					action = "would release"
				case "deactivated":
					action = "would deactivate"
				}
			}
			c.writeResponsive(c.Out, "", Grey, fmt.Sprintf("%s %s: %s (%s)", action, change.Name, change.Message, shortPath(filepath.Join(change.Home, change.Name), c.Paths.Home)), Grey)
		}
		catalog, loadErr := LoadCatalog(c.Paths)
		if loadErr == nil {
			c.warnTooDeep(catalog)
		}
		return err
	}
	theme := c.theme(c.Out)
	c.writeResponsive(c.Out, "wrench", Magenta, "hone", Magenta)
	if dryRun {
		c.writeResponsive(c.Out, "star", Grey, "dry run. Nothing was changed.", Grey)
	}
	if err == nil && len(changes) == 0 {
		c.writeResponsive(c.Out, "star", Grey, "nothing to repair", Grey)
	}
	counts := map[string]int{}
	for _, change := range changes {
		counts[change.Action]++
		icon, color := "warn", Red
		action := change.Action
		switch change.Action {
		case "fixed":
			icon, color = "wrench", Cyan
			if dryRun {
				action = "would fix"
			}
		case "removed":
			icon, color = "trash", Amber
			if dryRun {
				action = "would remove"
			}
		case "renamed", "catalog":
			icon, color = "wrench", Cyan
			if dryRun {
				action = "would rename"
				if change.Action == "catalog" {
					action = "would move"
				}
			}
		case "skipped":
			icon, color = "circle", Grey
		case "adopted":
			icon, color = "check", Green
			if dryRun {
				action = "would adopt"
			}
		case "released":
			icon, color = "circle", Grey
			if dryRun {
				action = "would release"
			}
		case "deactivated":
			icon, color = "trash", Amber
			if dryRun {
				action = "would deactivate"
			}
		}
		message := fmt.Sprintf("%s %s: %s (%s)", action, change.Name, change.Message, shortPath(filepath.Join(change.Home, change.Name), c.Paths.Home))
		c.writeResponsive(c.Out, icon, color, message, color)
	}
	if len(changes) > 0 {
		words := []string{}
		if count := counts["fixed"]; count > 0 {
			verb := "repaired"
			if dryRun {
				verb = "to repair"
			}
			words = append(words, theme.Paint(fmt.Sprintf("%d %s", count, verb), Cyan))
		}
		if count := counts["renamed"]; count > 0 {
			verb := "renamed"
			if dryRun {
				verb = "to rename"
			}
			words = append(words, theme.Paint(fmt.Sprintf("%d %s", count, verb), Cyan))
		}
		if count := counts["removed"]; count > 0 {
			verb := "removed"
			if dryRun {
				verb = "to remove"
			}
			words = append(words, theme.Paint(fmt.Sprintf("%d %s", count, verb), Amber))
		}
		if count := counts["clash"]; count > 0 {
			words = append(words, theme.Paint(fmt.Sprintf("%d blocked", count), Red))
		}
		if count := counts["adopted"]; count > 0 {
			words = append(words, theme.Paint(fmt.Sprintf("%d ownership recorded", count), Green))
		}
		if count := counts["released"]; count > 0 {
			words = append(words, theme.Paint(fmt.Sprintf("%d ownership released", count), Grey))
		}
		c.writeResponsive(c.Out, "", Grey, ansiPattern.ReplaceAllString(strings.Join(words, "  ·  "), ""), Grey)
	}
	catalog, loadErr := LoadCatalog(c.Paths)
	if loadErr == nil {
		c.warnTooDeep(catalog)
	}
	return err
}

func (c *CLI) effigy(args []string) (int, error) {
	catalog, err := LoadCatalog(c.Paths)
	if err != nil {
		return 1, err
	}
	chosen, err := c.choose(args, catalog, catalog.Skills, "pack")
	if err != nil {
		return 1, err
	}
	if len(chosen) == 0 {
		c.note("nothing packed")
		return 0, nil
	}
	failed := false
	for _, skill := range chosen {
		path, packErr := Pack(c.Paths, skill)
		if packErr != nil {
			failed = true
			c.writeResponsive(c.Err, "cross", Red, skill.Name+" "+packErr.Error(), Red)
			continue
		}
		info, _ := os.Stat(path)
		c.writeResponsive(c.Out, "plus", Green, fmt.Sprintf("packed %s to %s (%s)", skill.Name, shortPath(path, c.Paths.Home), weight(info.Size())), Green)
	}
	if failed {
		return 1, nil
	}
	return 0, nil
}

func (c *CLI) bind(args []string) (int, error) {
	options, args, err := parseBindingOptions(args)
	if err != nil {
		return 1, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	root, discovered, diagnostics, err := DiscoverRepositoryResourcesWithDiagnostics(c.Paths, cwd)
	if err != nil {
		return 1, err
	}
	for _, diagnostic := range diagnostics {
		c.note(diagnostic)
	}
	if len(discovered) == 0 {
		return 1, fmt.Errorf("no skills or hooks found (hooks must be below the top-level hooks/ folder)")
	}
	chosen, err := c.chooseSkills(args, discovered, "discovered", "bind")
	if err != nil {
		return 1, err
	}
	if len(chosen) == 0 {
		c.note("nothing picked")
		return 0, nil
	}
	result := BindSkillsWithOptions(c.Paths, root, chosen, options)
	if !result.OK() {
		return c.showBindingResults("bind", "the book takes your hand", []BindResult{result}, true)
	}
	if _, err := c.showBindingResults("bind", "the book takes your hand", []BindResult{result}, false); err != nil {
		return 1, err
	}
	return c.installResources(chosen, false)
}

func (c *CLI) chooseSkills(args []string, skills []Skill, scope, command string) ([]Skill, error) {
	if len(args) > 0 {
		chosen := make([]Skill, 0, len(args))
		seen := map[string]bool{}
		for _, wanted := range args {
			sel := parseResourceSelector(wanted)
			matches := matchResourceSelectors(skills, sel, &sel.kind)
			if !sel.qualified || len(matches) == 0 {
				matches = matchResourceSelectors(skills, resourceSelector{value: wanted}, nil)
			}
			if len(matches) == 0 {
				return nil, fmt.Errorf("no %s skill called %s (or hook with that selector)", scope, wanted)
			}
			if len(matches) > 1 {
				if sel.qualified && sel.namespace == "" && !hasNamespaced(matches) {
					return nil, fmt.Errorf("%s matches more than one resource; use the repository path, for example %s:<group>/%s", wanted, sel.kind.Name(), sel.value)
				}
				return nil, fmt.Errorf("%s matches more than one resource; use %s", wanted, ambiguityHint(matches))
			}
			if !seen[matches[0].identity()] {
				seen[matches[0].identity()] = true
				chosen = append(chosen, matches[0])
			}
		}
		return chosen, nil
	}
	if c.Config.Boring {
		return nil, fmt.Errorf("boring mode has no picker; use grimoire %s NAME or hook:NAME", command)
	}
	inFile, inOK := c.In.(*os.File)
	errFile, errOK := c.Err.(*os.File)
	if !inOK || !errOK {
		return nil, fmt.Errorf("this terminal cannot show a picker. Pass skill names or paths instead; hooks use hook:NAME or hook:path")
	}
	picker := Picker{In: inFile, Out: errFile, Prompt: command + " which?", Theme: c.theme(errFile)}
	if command == "bind" {
		picker.SelectAllLabel = "bind all"
	}
	return picker.Pick(skills)
}

func matchResourceSelectors(resources []Skill, sel resourceSelector, kind *ResourceKind) []Skill {
	var matches []Skill
	for _, index := range indexesOf(resources, sel, kind) {
		matches = append(matches, resources[index])
	}
	return matches
}

func hasNamespaced(resources []Skill) bool {
	for _, resource := range resources {
		if resource.Namespace != "" {
			return true
		}
	}
	return false
}

func resourceDisplayName(resource Skill) string {
	if resource.Kind == HookKind {
		return "hook:" + resource.Name
	}
	return resource.QualifiedName()
}

func (c *CLI) index(args []string) (int, error) {
	refresh := false
	for _, arg := range args {
		if arg != "--refresh" {
			return 1, fmt.Errorf("unknown index option %s", arg)
		}
		refresh = true
	}
	repositories, err := BoundRepositories(c.Paths)
	if err != nil {
		return 1, err
	}
	if !refresh {
		c.showIndex(repositories)
		if c.Config.Boring {
			c.writeResponsive(c.Out, "", Grey, "run grimoire index --refresh to refresh repositories", Grey)
			return 0, nil
		}
		refresh, err = c.confirmIndexRefresh()
		if err != nil {
			return 1, err
		}
		if !refresh {
			return 0, nil
		}
	}
	results := make([]RefreshResult, 0, len(repositories))
	failed := false
	for _, repository := range repositories {
		result := RefreshRepository(c.Paths, repository)
		c.reviewHooks(&result)
		results = append(results, result)
		if result.Status == RefreshFailed {
			failed = true
		}
	}
	c.showRefresh(results)
	c.offerResourceChanges(results)
	if failed {
		return 1, nil
	}
	return 0, nil
}

func (c *CLI) showIndex(repositories []BoundRepository) {
	paths := make([]string, len(repositories))
	for i, repository := range repositories {
		paths[i] = repository.Path
	}
	c.maybeAutofetch(paths)
	now := time.Now()
	familiars := indexFamiliars(c.Paths, repositories)
	if c.Config.Boring {
		for _, repository := range repositories {
			status := selectionMessage(repository.Skills, repository.Hooks, "bound")
			if len(repository.Skills)+len(repository.Hooks) == 0 {
				status = "whole repository"
			}
			if info, err := os.Stat(repository.Path); err != nil || !info.IsDir() {
				status = "missing folder"
			} else if missing, broken, issueErr := repositoryIssues(c.Paths, repository); issueErr != nil {
				status = "inspection failed: " + issueErr.Error()
			} else if missing > 0 || broken > 0 {
				issues := []string{}
				if missing > 0 {
					issues = append(issues, fmt.Sprintf("%d missing resource%s", missing, plural(missing)))
				}
				if broken > 0 {
					issues = append(issues, fmt.Sprintf("%d broken link%s", broken, plural(broken)))
				}
				status = strings.Join(issues, ", ")
			}
			if text := UpstreamStatus(repository.Path).Text(now); text != "" {
				status += "\t" + text
			}
			c.writeResponsive(c.Out, "", Grey, shortPath(repository.Path, c.Paths.Home)+"\t"+status, Grey)
		}
		for _, familiar := range familiars {
			skillLinks, hookLinks := familiar.linkCounts()
			message := fmt.Sprintf("familiar=%s\tskills=%s\thooks=%s\tinstalled=%d\tbound=%d\tblocked=%d\thooks_active=%d\thooks_linked=%d", familiar.Name, shortPath(familiar.Home, c.Paths.Home), shortPath(familiar.HookHome, c.Paths.Home), skillLinks, familiar.Bound, familiar.Blocked, len(familiar.Active), hookLinks)
			c.writeResponsive(c.Out, "", Grey, message, Grey)
			for _, hook := range familiar.Active {
				line := "hook=" + hook.Name + "\tstate=active\tevent=" + hook.Event + "\tmatcher=" + hook.Matcher + "\tcommand=" + hook.Command + "\tsettings=" + shortPath(hook.Settings, c.Paths.Home)
				if hook.Link != "" {
					line += "\tlink=" + shortPath(hook.Link, c.Paths.Home) + "\ttarget=" + shortPath(hook.Target, c.Paths.Home)
				}
				c.writeResponsive(c.Out, "", Grey, line, Grey)
			}
			for _, skill := range familiar.Skills {
				line := skill.Kind.Name() + "=" + skill.Name + "\tlink=" + shortPath(skill.Link, c.Paths.Home) + "\ttarget=" + shortPath(skill.Target, c.Paths.Home)
				if skill.Kind == HookKind {
					line += "\tstate=linked"
				}
				c.writeResponsive(c.Out, "", Grey, line, Grey)
			}
		}
		return
	}
	theme := c.theme(c.Out)
	page := NewPage(theme)
	body := []string{}
	for index, repository := range repositories {
		status := theme.Paint(selectionMessage(repository.Skills, repository.Hooks, "bound"), Green)
		if len(repository.Skills)+len(repository.Hooks) == 0 {
			status = theme.Paint("whole repository", Grey)
		}
		if info, err := os.Stat(repository.Path); err != nil || !info.IsDir() {
			status = theme.Tag("warn", Red) + theme.Paint("missing folder", Red)
		} else if missing, broken, issueErr := repositoryIssues(c.Paths, repository); issueErr != nil {
			status = theme.Tag("warn", Red) + theme.Paint("inspection failed: "+issueErr.Error(), Red)
		} else if missing > 0 || broken > 0 {
			issues := []string{}
			if missing > 0 {
				issues = append(issues, fmt.Sprintf("%d missing resource%s", missing, plural(missing)))
			}
			if broken > 0 {
				issues = append(issues, fmt.Sprintf("%d broken link%s", broken, plural(broken)))
			}
			status = theme.Tag("warn", Amber) + theme.Paint(strings.Join(issues, ", "), Amber)
		}
		if text := UpstreamStatus(repository.Path).Text(now); text != "" {
			status += theme.Paint("  ·  "+text, Grey)
		}
		entry := theme.Paint(fmt.Sprintf("%5s", roman(index+1)+"."), Amber) + " " + theme.Paint(shortPath(repository.Path, c.Paths.Home), Violet)
		body = append(body, page.Fill(entry, status, "· "))
	}
	body = append(body, "", page.Section("familiar homes"), "")
	for _, familiar := range familiars {
		entry := theme.Paint(familiar.Label, Amber)
		home := theme.Paint("skills "+shortPath(familiar.Home, c.Paths.Home)+"  ·  hooks "+shortPath(familiar.HookHome, c.Paths.Home), Violet)
		body = append(body, page.Fill(entry, home, "· "))
		skillLinks, hookLinks := familiar.linkCounts()
		status := fmt.Sprintf("%d of %d bound skill%s installed", skillLinks, familiar.SkillBound, plural(familiar.SkillBound))
		if familiar.SkillBound == 0 {
			status = ""
		}
		if familiar.HookBound > 0 {
			hooks := fmt.Sprintf("hooks: %d active, %d linked of %d bound", len(familiar.Active), hookLinks, familiar.HookBound)
			if status != "" {
				status += "  ·  "
			}
			status += hooks
		}
		if familiar.Blocked > 0 {
			status += fmt.Sprintf("  ·  %d blocked", familiar.Blocked)
		}
		if status == "" {
			status = "nothing bound"
		}
		body = append(body, "    "+theme.Paint(status, Dim))
		var skills, linked []indexedFamiliarSkill
		for _, skill := range familiar.Skills {
			if skill.Kind == HookKind {
				linked = append(linked, skill)
			} else {
				skills = append(skills, skill)
			}
		}
		appendLink := func(name string, color Color, link, target string) {
			body = append(body, "    "+theme.Paint(name, color))
			for _, line := range wrapWords(shortPath(link, c.Paths.Home)+" -> "+shortPath(target, c.Paths.Home), max(1, page.Inner-8)) {
				body = append(body, "        "+theme.Paint(line, Dim))
			}
		}
		for _, skill := range skills {
			appendLink(resourceDisplayName(Skill{Kind: skill.Kind, Name: skill.Name, Namespace: skill.Namespace}), Green, skill.Link, skill.Target)
		}
		if len(familiar.Active) > 0 {
			body = append(body, "    "+theme.Paint("active hooks · registered in "+shortPath(familiar.Active[0].Settings, c.Paths.Home), Amber))
			for _, hook := range familiar.Active {
				body = append(body, "      "+theme.Paint("hook:"+hook.Name, Green))
				event := hook.Event
				if hook.Matcher != "" {
					event += " · matcher " + hook.Matcher
				}
				for _, line := range wrapWords("event "+event, max(1, page.Inner-10)) {
					body = append(body, "        "+theme.Paint(line, Dim))
				}
				for _, line := range wrapWords("command "+hook.Command, max(1, page.Inner-10)) {
					body = append(body, "        "+theme.Paint(line, Dim))
				}
				if hook.Link != "" {
					for _, line := range wrapWords("link "+shortPath(hook.Link, c.Paths.Home)+" -> "+shortPath(hook.Target, c.Paths.Home), max(1, page.Inner-10)) {
						body = append(body, "        "+theme.Paint(line, Dim))
					}
				}
			}
		}
		if len(linked) > 0 {
			body = append(body, "    "+theme.Paint("linked hooks · storage only, not registered", Amber))
			for _, hook := range linked {
				appendLink("  hook:"+hook.Name, Violet, hook.Link, hook.Target)
			}
		}
	}
	fmt.Fprintln(c.Out)
	writeLines(c.Out, page.Bind(body, "index", "repositories and familiar homes", fmt.Sprintf("%d repositories  ·  %d familiars", len(repositories), len(familiars))))
	fmt.Fprintln(c.Out)
}

type indexedFamiliar struct {
	Name       string
	Label      string
	Home       string
	HookHome   string
	Bound      int
	SkillBound int
	HookBound  int
	Blocked    int
	// Skills holds verified links. Hooks that are also registered appear in
	// Active instead of here, so a hook is listed once.
	Skills []indexedFamiliarSkill
	// Active lists hooks registered in the familiar's agent config.
	Active []indexedActiveHook
}

// indexedActiveHook is a hook the Claude settings.json registers. Link and
// Target are set only when the hook is also linked.
type indexedActiveHook struct {
	Name, Event, Matcher, Command, Settings, Link, Target string
}

type indexedFamiliarSkill struct {
	Name      string
	Namespace string
	Kind      ResourceKind
	Link      string
	Target    string
}

// linkCounts returns verified skill links and linked-only hook links.
func (f indexedFamiliar) linkCounts() (skills, hooks int) {
	for _, link := range f.Skills {
		if link.Kind == HookKind {
			hooks++
		} else {
			skills++
		}
	}
	return skills, hooks
}

type linkState int

const (
	linkAbsent linkState = iota
	linkBlocked
	linkVerified
)

// verifyInstalledLink reports whether link is absent, occupied by something
// other than a symlink to target, or a verified link to target.
func verifyInstalledLink(link, target string) linkState {
	if _, err := os.Lstat(link); err != nil {
		if os.IsNotExist(err) {
			return linkAbsent
		}
		return linkBlocked
	}
	actual, err := linkTarget(link)
	if err != nil || !samePath(actual, target) {
		return linkBlocked
	}
	return linkVerified
}

func indexFamiliars(paths Paths, repositories []BoundRepository) []indexedFamiliar {
	familiars := availableFamiliars(paths)
	indexed := make([]indexedFamiliar, 0, len(familiars))
	for _, familiar := range familiars {
		entry := indexedFamiliar{Name: familiar.Name, Label: familiar.Label, Home: familiar.Home, HookHome: filepath.Join(filepath.Dir(familiar.Home), "hooks")}
		for _, repository := range repositories {
			for _, resource := range repositoryResources(repository) {
				rel, kind := resource.path, resource.kind
				entry.Bound++
				if kind == HookKind {
					entry.HookBound++
				} else {
					entry.SkillBound++
				}
				target := filepath.Join(repository.Path, rel)
				home := entry.Home
				if kind == HookKind {
					home = entry.HookHome
				}
				link := filepath.Join(home, repoLinkName(kind, repository.Path, rel))
				state := verifyInstalledLink(link, target)
				if kind == HookKind && entry.Name == "claude" {
					hook := ReadHook(target, repository.Path, nil)
					claude := paths
					claude.Familiar = "claude"
					if want, ok := HookActivation(claude, hook); ok && HookRegistered(paths, hook) {
						active := indexedActiveHook{Name: hook.Name, Event: want.Event, Matcher: want.Matcher, Command: hook.Hook.Command, Settings: want.Settings}
						switch state {
						case linkVerified:
							active.Link, active.Target = link, target
						case linkBlocked:
							entry.Blocked++
						}
						entry.Active = append(entry.Active, active)
						continue
					}
				}
				switch state {
				case linkAbsent:
					continue
				case linkBlocked:
					entry.Blocked++
					continue
				}
				namespace := ""
				if kind == SkillKind {
					namespace, _ = pluginNamespace(target, repository.Path)
				}
				entry.Skills = append(entry.Skills, indexedFamiliarSkill{Name: filepath.Base(rel), Namespace: namespace, Kind: kind, Link: link, Target: target})
			}
		}
		sort.Slice(entry.Skills, func(i, j int) bool {
			if entry.Skills[i].Name == entry.Skills[j].Name {
				return entry.Skills[i].Kind.Name() < entry.Skills[j].Kind.Name()
			}
			return entry.Skills[i].Name < entry.Skills[j].Name
		})
		sort.Slice(entry.Active, func(i, j int) bool { return entry.Active[i].Name < entry.Active[j].Name })
		indexed = append(indexed, entry)
	}
	return indexed
}

func (c *CLI) showRefresh(results []RefreshResult) {
	if c.Config.Boring {
		current, pulled, skipped, failed, repaired := 0, 0, 0, 0, 0
		for _, result := range results {
			switch result.Status {
			case CurrentBranch:
				current++
			case RefreshSkipped:
				skipped++
			case RefreshFailed:
				failed++
			case Pulled:
				pulled++
			}
			c.writeResponsive(c.Out, "", Grey, shortPath(result.Repo, c.Paths.Home)+" "+result.Message, Grey)
			if line := commitSummary(result); line != "" {
				c.writeResponsive(c.Out, "", Grey, line, Grey)
			}
			for _, resource := range result.Resources {
				c.writeResponsive(c.Out, "", Grey, resourceSummary(resource), Grey)
			}
			for _, line := range discoveryLines(result, c.Paths.Home) {
				c.writeResponsive(c.Out, "", Grey, line, Grey)
			}
			for _, change := range result.Changes {
				label := change.Action
				if change.Name != "" {
					label += " " + change.Name
				}
				c.writeResponsive(c.Out, "", Grey, label+" "+change.Message, Grey)
			}
			repaired += result.repaired
		}
		c.writeResponsive(c.Out, "", Grey, fmt.Sprintf("pulled=%d current=%d skipped=%d failed=%d repaired=%d", pulled, current, skipped, failed, repaired), Grey)
		return
	}
	theme := c.theme(c.Out)
	page := NewPage(theme)
	current, pulled, skipped, failed, repaired := 0, 0, 0, 0, 0
	for _, result := range results {
		icon, color := "check", Green
		switch result.Status {
		case CurrentBranch:
			icon, color = "star", Grey
			current++
		case RefreshSkipped:
			icon, color = "warn", Amber
			skipped++
		case RefreshFailed:
			icon, color = "cross", Red
			failed++
		case Pulled:
			pulled++
		}
		c.writeResponsive(c.Out, icon, color, shortPath(result.Repo, c.Paths.Home)+" "+result.Message, color)
		if line := commitSummary(result); line != "" {
			c.writeResponsive(c.Out, "", Grey, line, Grey)
		}
		for _, resource := range result.Resources {
			resourceColor := resource.color()
			c.writeResponsive(c.Out, "wrench", resourceColor, resourceSummary(resource), resourceColor)
		}
		for _, resource := range result.New {
			c.writeResponsive(c.Out, "plus", Green, "new: "+resource.Display(), Green)
		}
		for _, resource := range result.Removed {
			c.writeResponsive(c.Out, "cross", Amber, "removed: "+resource.Display()+" (still bound)", Amber)
		}
		for _, line := range discoveryHints(result, c.Paths.Home) {
			c.writeResponsive(c.Out, "", Grey, line, Grey)
		}
		for _, change := range result.Changes {
			changeColor := Cyan
			if change.Action == "renamed" || change.Action == "moved" {
				changeColor = Magenta
			}
			label := change.Action
			if change.Name != "" {
				label += " " + change.Name
			}
			c.writeResponsive(c.Out, "wrench", changeColor, label+" "+change.Message, changeColor)
		}
		repaired += result.repaired
	}
	words := []string{
		theme.Paint(fmt.Sprintf("%d pulled", pulled), Green),
		theme.Paint(fmt.Sprintf("%d current", current), Grey),
	}
	if skipped > 0 {
		words = append(words, theme.Paint(fmt.Sprintf("%d skipped", skipped), Amber))
	}
	if failed > 0 {
		words = append(words, theme.Paint(fmt.Sprintf("%d failed", failed), Red))
	}
	if repaired > 0 {
		words = append(words, theme.Paint(fmt.Sprintf("%d link%s repaired", repaired, plural(repaired)), Cyan))
	}
	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, page.Indent(page.Centered(clipVisible(strings.Join(words, theme.Paint("  ·  ", Dim)), page.Inner))))
}

func (c *CLI) unbind(args []string) (int, error) {
	options, args, err := parseBindingOptions(args)
	if err != nil {
		return 1, err
	}
	bound, err := BoundSkills(c.Paths)
	if err != nil {
		return 1, err
	}
	if len(bound) == 0 {
		if len(args) > 0 {
			return 1, fmt.Errorf("no bound skill called %s", args[0])
		}
		c.note("no skills are bound; no hooks are bound")
		return 0, nil
	}
	chosen, err := c.chooseSkills(args, bound, "bound", "unbind")
	if err != nil {
		return 1, err
	}
	if len(chosen) == 0 {
		c.note("nothing picked")
		return 0, nil
	}
	result := UnbindSkillsWithOptions(c.Paths, chosen, options)
	if !result.OK() {
		return c.showBindingResults("unbind", "the book lets go", []BindResult{result}, true)
	}
	results := make([]BindResult, 0, len(chosen))
	for _, skill := range chosen {
		results = append(results, BindResult{Status: Unbound, Path: c.Paths.Binding(), Target: skill.Dir, Message: "unbound"})
	}
	results[0].Changes = result.Changes
	return c.showBindingResults("unbind", "the book lets go", results, false)
}

func parseBindingOptions(args []string) (BindingOptions, []string, error) {
	options := BindingOptions{}
	names := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--replace-legacy-root" {
			options.ReplaceLegacyCatalogRoot = true
			continue
		}
		if strings.HasPrefix(arg, "--") {
			return BindingOptions{}, nil, fmt.Errorf("unknown binding option %s", arg)
		}
		names = append(names, arg)
	}
	return options, names, nil
}

func (c *CLI) showBindingResults(command, subtitle string, results []BindResult, failed bool) (int, error) {
	if c.Config.Boring {
		for _, result := range results {
			label := shortPath(result.Target, c.Paths.Home)
			if command == "unbind" && result.Target != "" {
				label = filepath.Base(result.Target)
			}
			if label == "" {
				label = shortPath(result.Path, c.Paths.Home)
			}
			c.writeResponsive(c.Out, "", Grey, strings.TrimSpace(label+" "+result.Message), Grey)
			for _, change := range result.Changes {
				c.writePathChange(c.Out, change)
			}
			c.writeBindWarnings(result)
		}
		if failed {
			return 1, nil
		}
		return 0, nil
	}
	folio := ""
	if command == "unbind" && len(results) == 1 && results[0].Target != "" {
		folio = filepath.Base(results[0].Target)
	} else if command == "unbind" && len(results) > 1 {
		folio = fmt.Sprintf("%d skills", len(results))
	} else if len(results) == 1 {
		folio = shortPath(results[0].Target, c.Paths.Home)
		if folio == "" {
			folio = shortPath(results[0].Path, c.Paths.Home)
		}
	} else {
		folio = fmt.Sprintf("%d repositories", len(results))
	}
	if input, ok := c.In.(*os.File); ok {
		if output, ok := c.Out.(*os.File); ok {
			runCackle(input, output, func(art []string, hue Color, size viewport) []string {
				minimum := viewport{columns: 40, rows: 12}
				if size.columns < minimum.columns || size.rows < minimum.rows {
					return smallViewportFrame(size, minimum)
				}
				theme := c.theme(output)
				theme.columns = size.columns
				page := NewPage(theme)
				frameFolio := theme.Trim(folio, page.Inner)
				lines := page.Bind(c.bindingBody(page, theme, art, hue, command), command, subtitle, frameFolio)
				if len(lines) > size.rows {
					lines = page.Bind(c.bindingBody(page, theme, nil, hue, command), command, subtitle, frameFolio)
				}
				return fitViewport(lines, size)
			})
		}
	}
	theme := c.theme(c.Out)
	page := NewPage(theme)
	folio = theme.Trim(folio, page.Inner)
	body := c.bindingBody(page, theme, sealSigil, Violet, command)
	fmt.Fprintln(c.Out)
	writeLines(c.Out, page.Bind(body, command, subtitle, folio))
	fmt.Fprintln(c.Out)
	for _, result := range results {
		icon, color := "flame", Amber
		if result.Status == Already || result.Status == NotBound {
			icon, color = "star", Grey
		} else if result.Status == Unbound {
			icon, color = "trash", Amber
		} else if !result.OK() {
			icon, color = "cross", Red
		}
		label := shortPath(result.Target, c.Paths.Home)
		if command == "unbind" && result.Target != "" {
			label = filepath.Base(result.Target)
		}
		if label == "" {
			label = "skills/"
		}
		c.writeResponsive(c.Out, icon, color, label+" "+result.Message, color)
		for _, change := range result.Changes {
			c.writePathChange(c.Out, change)
		}
		c.writeBindWarnings(result)
	}
	if failed {
		return 1, nil
	}
	return 0, nil
}

func (c *CLI) bindingBody(page Page, theme Theme, art []string, hue Color, command string) []string {
	body := drawSigil(art, page, theme, hue)
	if len(body) > 0 {
		body = append(body, "")
	}
	omens := []string{
		"the chosen resources now answer from the book",
		"their source stays in this repository",
		"bind again here to add more resources",
	}
	if command == "unbind" {
		omens = []string{
			"the book forgets the selected resources",
			"the source folders and installed links remain",
			"the other bound resources remain connected",
		}
	}
	for _, omen := range omens {
		body = append(body, page.Centered(page.Quiet(theme.Trim(omen, page.Inner))))
	}
	return body
}

func (c *CLI) warnCatalog(catalog Catalog) {
	names := make([]string, 0, len(catalog.Clashes))
	for name := range catalog.Clashes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		paths := make([]string, 0, len(catalog.Clashes[name]))
		for _, skill := range catalog.Clashes[name] {
			paths = append(paths, skill.RepoPath())
		}
		c.trouble(fmt.Sprintf("%s is used by %s. Rename one.", name, strings.Join(paths, " and ")))
	}
	c.warnTooDeep(catalog)
}

func (c *CLI) writeBindWarnings(result BindResult) {
	for _, warning := range result.Warnings {
		c.writeResponsive(c.Err, "warn", Amber, warning, Amber)
	}
}

func (c *CLI) warnTooDeep(catalog Catalog) {
	for _, path := range catalog.TooDeep {
		message := path + " sits too deep. One group folder is the limit."
		c.writeResponsive(c.Err, "warn", Amber, message, Amber)
	}
	for _, problem := range catalog.BadPlugins {
		c.writeResponsive(c.Err, "warn", Amber, problem, Amber)
	}
	for _, problem := range catalog.Unsafe {
		c.writeResponsive(c.Err, "warn", Amber, "Skipped unsafe hook "+problem, Amber)
	}
}

func (c *CLI) trouble(message string) {
	c.writeResponsive(c.Err, "cross", Red, message, Red)
}

func (c *CLI) note(message string) {
	c.writeResponsive(c.Out, "star", Grey, message, Grey)
}

func (c *CLI) writePathChange(output io.Writer, change PathChange) {
	message := change.Action + " " + shortPath(change.Path, c.Paths.Home)
	if change.Target != "" {
		message += " -> " + shortPath(change.Target, c.Paths.Home)
	}
	c.writeResponsive(output, "wrench", Cyan, message, Cyan)
}

func (c *CLI) writeResponsive(output io.Writer, icon string, iconColor Color, message string, color Color) {
	theme := c.theme(output)
	prefix := theme.Tag(icon, iconColor)
	if visibleWidth(prefix) >= theme.columns {
		prefix = ""
	}
	width, margin := theme.columns, 0
	if !c.Config.Boring {
		page := NewPage(theme)
		width, margin = page.Width, page.Margin
	}
	if visibleWidth(prefix) >= width {
		prefix = ""
	}
	room := max(1, width-visibleWidth(prefix))
	lines := []string{message}
	if visibleWidth(message) > room {
		lines = wrapWords(message, room)
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	gutter := strings.Repeat(" ", margin)
	indent := strings.Repeat(" ", visibleWidth(prefix))
	for index, line := range lines {
		lead := indent
		if index == 0 {
			lead = prefix
		}
		fmt.Fprintln(output, gutter+lead+theme.Paint(line, color))
	}
}

func writeLines(output io.Writer, lines []string) {
	for _, line := range lines {
		fmt.Fprintln(output, line)
	}
}

func shortPath(path, home string) string {
	if home != "" && (path == home || strings.HasPrefix(path, home+string(filepath.Separator))) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

func weight(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	kb := float64(bytes) / 1024
	if kb < 1024 {
		return fmt.Sprintf("%.1f KB", kb)
	}
	return fmt.Sprintf("%.1f MB", kb/1024)
}
