package grimoire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrimPathLeftKeepsTheTail(t *testing.T) {
	if got := trimPathLeft("~/code/repo/skills/foo", 40); got != "~/code/repo/skills/foo" {
		t.Fatalf("short path changed: %q", got)
	}
	got := trimPathLeft("~/code/repo/skills/foo", 16)
	if got != ".../skills/foo" {
		t.Fatalf("trimmed path = %q", got)
	}
	if got := trimPathLeft("~/code/repo/skills/foo", 3); got != "foo" {
		t.Fatalf("tiny path = %q", got)
	}
	if got := trimPathLeft("averyveryverylongname", 10); got != "...ongname" {
		t.Fatalf("no-separator path = %q", got)
	}
}

func TestTildePathShortensHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := tildePath(filepath.Join(home, "code", "repo")); got != "~/code/repo" {
		t.Fatalf("tilde path = %q", got)
	}
	if got := tildePath("/elsewhere/skill"); got != "/elsewhere/skill" {
		t.Fatalf("outside home = %q", got)
	}
}

func tocPathFixture(t *testing.T) (Skill, Skill, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	source := filepath.Join(home, "code", "organization", "repository", "skills", "foo")
	other := filepath.Join(home, "code", "organization", "repository", "skills", "bar")
	for _, dir := range []string{source, other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	skillsHome := filepath.Join(home, ".claude", "skills")
	if err := os.MkdirAll(skillsHome, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(skillsHome, "foo")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	installed := Skill{Name: "foo", Dir: source, homes: []string{skillsHome}}
	missing := Skill{Name: "bar", Dir: other, homes: []string{skillsHome}}
	return installed, missing, link
}

func TestTocEntriesShowSourceOrLinkPath(t *testing.T) {
	installed, missing, _ := tocPathFixture(t)
	if got := tocPaths(missing); len(got) != 1 || got[0] != (tocPathLine{"source", "~/code/organization/repository/skills/bar"}) {
		t.Fatalf("not-installed paths = %v", got)
	}
	got := tocPaths(installed)
	if len(got) != 2 || got[0] != (tocPathLine{"source", "~/code/organization/repository/skills/foo"}) || got[1] != (tocPathLine{"link", "~/.claude/skills/foo"}) {
		t.Fatalf("installed must show source AND link: %v", got)
	}
	theme := Theme{columns: 80}
	body, _ := tocSkillBody(newPageWidth(theme, 80), theme, []Skill{installed, missing}, false)
	text := strings.Join(body, "\n")
	for _, want := range []string{"link   ~/.claude/skills/foo", "source ~/code/organization/repository/skills/foo", "source ~/code/organization/repository/skills/bar"} {
		if !strings.Contains(text, want) {
			t.Fatalf("toc lacks %q:\n%s", want, text)
		}
	}
	narrow := Theme{columns: 40}
	body, _ = tocSkillBody(newPageWidth(narrow, 40), narrow, []Skill{missing}, false)
	if text := strings.Join(body, "\n"); !strings.Contains(text, ".../skills/bar") || strings.Contains(text, "~/code") {
		t.Fatalf("narrow toc did not trim the left:\n%s", text)
	}
	for _, line := range body {
		if visibleWidth(line) > 40 {
			t.Fatalf("line wider than page: %q", line)
		}
	}
}

func TestTocSearchMatchesPath(t *testing.T) {
	_, missing, _ := tocPathFixture(t)
	missing.Description = "unrelated"
	if got := filterCatalogSkills("organization", []Skill{missing}); len(got) != 1 {
		t.Fatalf("path search found %d", len(got))
	}
	installed, _, _ := tocPathFixture(t)
	installed.Description = "unrelated"
	for _, query := range []string{"organization", ".claude"} {
		if got := filterCatalogSkills(query, []Skill{installed}); len(got) != 1 {
			t.Fatalf("installed search %q found %d (source and link must match)", query, len(got))
		}
	}
	if got := filterCatalogSkills("zzzz", []Skill{missing}); len(got) != 0 {
		t.Fatalf("unrelated search found %d", len(got))
	}
}

func TestCatalogBrowserDetailMatchesWhere(t *testing.T) {
	installed, _, _ := tocPathFixture(t)
	paths := Paths{Home: os.Getenv("HOME"), ClaudeHome: filepath.Join(os.Getenv("HOME"), ".claude"), ConfigHome: filepath.Join(os.Getenv("HOME"), "cfg")}
	browser := CatalogBrowser{Theme: Theme{columns: 120}, Paths: paths}
	text := strings.Join(browser.detailFrame(installed, 120, 24), "\n")
	if !strings.Contains(text, "where foo") || !strings.Contains(text, "resource=skill:foo") {
		t.Fatalf("detail frame lacks the resource:\n%s", text)
	}
	whole := strings.Join(detailLines(paths, installed, 500), "\n")
	for _, fields := range whereResourceLines(paths, installed) {
		for _, field := range fields {
			if !strings.Contains(whole, field) {
				t.Fatalf("detail lacks %q:\n%s", field, whole)
			}
		}
	}
	for _, line := range detailLines(paths, installed, 30) {
		if visibleWidth(line) > 30 {
			t.Fatalf("detail line too wide: %q", line)
		}
	}
	lines, _, _ := browser.frameAt([]Skill{installed}, "", 0, 0, 120, 24)
	if !strings.Contains(strings.Join(lines, "\n"), "▸") {
		t.Fatal("selected entry is not marked")
	}
}
