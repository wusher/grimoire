package grimoire

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
)

type CatalogBrowser struct {
	In       *os.File
	Out      *os.File
	Theme    Theme
	Familiar string
	Paths    Paths
	// Upstream holds precomputed "path, status" lines shown above the chapters.
	Upstream [][2]string
}

// Browse shows the book page in a searchable, full-screen view.
func (b CatalogBrowser) Browse(skills []Skill) error {
	if b.In == nil || b.Out == nil || !term.IsTerminal(int(b.In.Fd())) || !term.IsTerminal(int(b.Out.Fd())) {
		return fmt.Errorf("this terminal cannot show the table of contents")
	}
	old, err := term.MakeRaw(int(b.In.Fd()))
	if err != nil {
		return fmt.Errorf("open table of contents: %w", err)
	}
	defer term.Restore(int(b.In.Fd()), old) //nolint:errcheck
	_, _ = fmt.Fprint(b.Out, "\x1b[?1049h\x1b[?25l")
	defer func() { _, _ = fmt.Fprint(b.Out, "\x1b[?25h\x1b[?1049l") }()

	query := ""
	scroll := 0
	cursor := 0
	detail := false
	reader := bufio.NewReader(b.In)
	drawn := false
	lastSize := viewport{}
	for {
		size := terminalViewport(b.Out)
		if !drawn || size != lastSize {
			found := filterCatalogSkills(query, skills)
			cursor = min(max(0, cursor), max(0, len(found)-1))
			if detail && len(found) > 0 {
				drawViewport(b.Out, b.detailFrame(found[cursor], size.columns, size.rows), size)
			} else {
				detail = false
				_, scroll = b.drawAt(skills, query, scroll, cursor, size)
			}
			drawn = true
			lastSize = size
		}
		if reader.Buffered() == 0 && inputPollingSupported() && !inputWaiting(b.In, 100) {
			continue
		}
		key, err := readKey(reader, b.In)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		switch key {
		case "interrupt":
			return nil
		case "escape":
			if !detail {
				return nil
			}
			detail = false
		case "enter":
			if detail {
				detail = false
			} else if len(filterCatalogSkills(query, skills)) > 0 {
				detail = true
			} else {
				return nil
			}
		case "up":
			if !detail {
				cursor = max(0, cursor-1)
			}
		case "down":
			if !detail {
				cursor++
			}
		default:
			if detail {
				continue
			}
			var changed bool
			query, changed = editCatalogQuery(query, key)
			if changed {
				scroll = 0
				cursor = 0
			}
		}
		drawn = false
	}
}

func editCatalogQuery(query, key string) (string, bool) {
	switch key {
	case "backspace":
		if query == "" {
			return query, false
		}
		_, size := utf8.DecodeLastRuneInString(query)
		return query[:len(query)-size], true
	case "space":
		return query + " ", true
	default:
		if utf8.RuneCountInString(key) == 1 {
			return query + key, true
		}
		return query, false
	}
}

func (b CatalogBrowser) drawAt(skills []Skill, query string, scroll, cursor int, size viewport) (int, int) {
	lines, maxScroll, scroll := b.frameAt(skills, query, scroll, cursor, size.columns, size.rows)
	drawViewport(b.Out, lines, size)
	return maxScroll, scroll
}

func (b CatalogBrowser) frame(skills []Skill, query string, scroll, columns, height int) ([]string, int) {
	lines, maxScroll, _ := b.frameAt(skills, query, scroll, -1, columns, height)
	return lines, maxScroll
}

// detailFrame shows what `grimoire where NAME` prints for one resource.
func (b CatalogBrowser) detailFrame(skill Skill, columns, height int) []string {
	minimum := viewport{columns: 40, rows: 13}
	size := viewport{columns: columns, rows: height}
	if columns < minimum.columns || height < minimum.rows {
		return smallViewportFrame(size, minimum)
	}
	theme := b.Theme
	theme.columns = columns
	page := newPageWidth(theme, columns)
	body := []string{""}
	for _, line := range detailLines(b.Paths, skill, page.Inner-4) {
		body = append(body, "  "+line)
	}
	body = append(body, "", page.Centered(page.Quiet(theme.Trim("enter or esc returns to the list", page.Inner))))
	return fitViewport(page.Bind(body, "grimoire", "where "+skill.QualifiedName(), ""), size)
}

// detailLines puts each `where` field on its own line and wraps long values
// instead of cutting them, so the detail keeps the full content of `where`.
func detailLines(paths Paths, skill Skill, room int) []string {
	room = max(8, room)
	lines := []string{}
	for _, fields := range whereResourceLines(paths, skill) {
		for index, field := range fields {
			indent := "    "
			if index == 0 {
				indent = ""
			}
			runes := []rune(field)
			for len(runes) > 0 {
				take := min(len(runes), max(1, room-len(indent)))
				for take < len(runes) && runewidth.StringWidth(string(runes[:take])) > room-len(indent) && take > 1 {
					take--
				}
				lines = append(lines, indent+string(runes[:take]))
				runes = runes[take:]
				indent = "      "
			}
		}
	}
	return lines
}

func (b CatalogBrowser) frameAt(skills []Skill, query string, scroll, cursor, columns, height int) ([]string, int, int) {
	minimum := viewport{columns: 40, rows: 13}
	size := viewport{columns: columns, rows: height}
	if columns < minimum.columns || height < minimum.rows {
		return smallViewportFrame(size, minimum), max(0, scroll), max(0, scroll)
	}
	theme := b.Theme
	theme.columns = columns
	page := newPageWidth(theme, columns)
	multipleRepositories := multipleSkillRepositories(skills)
	found := filterCatalogSkills(query, skills)
	selected := ""
	if cursor >= 0 && len(found) > 0 {
		selected = found[min(cursor, len(found)-1)].identity()
	}
	content, _, starts := tocSkillBodyFor(b.Familiar, page, theme, found, multipleRepositories, selected)
	if strings.TrimSpace(query) == "" && len(found) > 0 {
		prefix := upstreamBody(page, theme, b.Upstream)
		content = append(prefix, content...)
		for key := range starts {
			starts[key] += len(prefix)
		}
	}
	if len(found) == 0 {
		content = []string{
			"",
			page.Centered(theme.Paint("nothing matches this search", Grey)),
		}
	}

	bodyHeight := max(4, height-9)
	viewHeight := max(1, bodyHeight-3)
	maxScroll := max(0, len(content)-viewHeight)
	if start, ok := starts[selected]; ok && selected != "" {
		// Keep the selected entry (name, path and blurb) in view.
		if start < scroll {
			scroll = start
		} else if start+3 > scroll+viewHeight {
			scroll = start + 3 - viewHeight
		}
	}
	scroll = min(max(0, scroll), maxScroll)
	end := min(len(content), scroll+viewHeight)
	visible := append([]string(nil), content[scroll:end]...)
	for len(visible) < viewHeight {
		visible = append(visible, "")
	}

	matchText := fmt.Sprintf("%d of %d found", len(found), len(skills))
	prompt := theme.Tag("wand", Magenta) + theme.Paint("search", Bold)
	queryRoom := max(1, page.Inner-visibleWidth(prompt)-visibleWidth(matchText)-5)
	shownQuery := theme.Trim(query, queryRoom)
	if shownQuery == "" {
		shownQuery = theme.Paint("type to search", Dim)
	} else {
		shownQuery = theme.Paint(shownQuery, Amber)
	}
	searchLine := page.Fill("  "+prompt+"  "+shownQuery, theme.Paint(matchText, Grey), "· ")
	controls := "↑ ↓ select  ·  type to search  ·  enter opens  ·  esc closes"
	if maxScroll > 0 {
		controls = fmt.Sprintf("↑ ↓ select %d/%d  ·  type to search  ·  enter opens  ·  esc closes", scroll+1, maxScroll+1)
	}
	body := []string{searchLine, ""}
	body = append(body, visible...)
	body = append(body, page.Centered(page.Quiet(theme.Trim(controls, page.Inner))))
	folio := tocFolioFor(skills, installedSkillCount(skills), b.Familiar)
	return fitViewport(page.Bind(body, "grimoire", "table of contents", folio), size), maxScroll, scroll
}

func filterCatalogSkills(query string, skills []Skill) []Skill {
	if strings.TrimSpace(query) == "" {
		return append([]Skill(nil), skills...)
	}
	multipleRepositories := multipleSkillRepositories(skills)
	found := make([]Skill, 0, len(skills))
	for _, skill := range skills {
		group := skillGroupKey(skill, multipleRepositories)
		if skill.Kind == HookKind {
			group = hooksChapter
		} else if group == "" {
			group = "loose leaves"
		}
		searchable := skill
		searchable.Group = group
		extra := []string{skill.Dir}
		for _, line := range tocPaths(skill) {
			extra = append(extra, line.path)
		}
		if skill.Kind == HookKind {
			for _, line := range tocHookLines(skill) {
				extra = append(extra, line.path)
			}
		}
		if _, ok := skillMatchScoreWith(query, searchable, extra...); ok {
			found = append(found, skill)
		}
	}
	return found
}

func installedSkillCount(skills []Skill) int {
	installed := 0
	for _, skill := range skills {
		if skill.Kind != HookKind && skill.Installed() {
			installed++
		}
	}
	return installed
}

func terminalFiles(input io.Reader, output io.Writer) (*os.File, *os.File, bool) {
	in, inOK := input.(*os.File)
	out, outOK := output.(*os.File)
	if !inOK || !outOK {
		return nil, nil, false
	}
	return in, out, term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
}

// upstreamBody lists each repository's cached behind count and fetch age.
func upstreamBody(page Page, theme Theme, lines [][2]string) []string {
	if len(lines) == 0 {
		return nil
	}
	body := []string{}
	for _, line := range lines {
		body = append(body, page.Fill(theme.Paint(line[0], Violet), theme.Paint(line[1], Grey), "· "))
	}
	return append(body, "")
}
