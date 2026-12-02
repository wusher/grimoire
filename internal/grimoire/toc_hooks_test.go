package grimoire

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hookStateFixture builds three hooks in an isolated temp home: guard is
// registered in settings.json (active) and linked, notes is linked only
// (storage only, no event), idle is neither. No hook command ever runs.
func hookStateFixture(t *testing.T) (Paths, []BoundRepository) {
	t.Helper()
	paths, _ := activationFixture(t, guardFrontmatter)
	for _, name := range []string{"notes", "idle"} {
		dir := filepath.Join(paths.Repo, "hooks", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: " + name + "\ndescription: " + name + " hook\n---\n"
		if name == "idle" {
			body = "---\nname: idle\ndescription: idle hook\nevent: Stop\ncommand: run.sh\n---\n"
		}
		if err := os.WriteFile(filepath.Join(dir, "HOOK.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := runCLI(t, paths, false, "yes\n", "cast", "hook:guard"); code != 0 {
		t.Fatalf("cast guard: %s", out)
	}
	if code, out := runCLI(t, paths, true, "", "cast", "hook:notes"); code != 0 {
		t.Fatalf("cast notes: %s", out)
	}
	repositories := []BoundRepository{{Path: paths.Repo, Hooks: []string{"hooks/guard", "hooks/notes", "hooks/idle"}}}
	return paths, repositories
}

func TestTocBoringSeparatesActiveLinkedAndNotCast(t *testing.T) {
	paths, _ := hookStateFixture(t)
	_, out := runCLI(t, paths, true, "", "toc")
	rows := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Split(line, "\t")
		rows[fields[0]] = fields
	}
	guard := rows["hook:guard"]
	if len(guard) < 7 || guard[1] != "active" || guard[4] != "event=PreToolUse" || guard[5] != "matcher=Bash" || guard[6] != "command=bin/run.sh --strict" {
		t.Fatalf("guard row = %q\n%s", guard, out)
	}
	if notes := rows["hook:notes"]; len(notes) < 2 || notes[1] != "linked" {
		t.Fatalf("linked-only hook row = %q", notes)
	}
	if idle := rows["hook:idle"]; len(idle) < 2 || idle[1] != "not installed" {
		t.Fatalf("idle row = %q", idle)
	}
	if strings.Contains(out, "hook:notes\tinstalled") {
		t.Fatal("linked-only hook reported installed")
	}
}

func TestTocRichHooksChapterShowsStateEventMatcherCommand(t *testing.T) {
	paths, _ := hookStateFixture(t)
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	skills := append([]Skill(nil), catalog.Skills...)
	skills = append(skills, Skill{Name: "plain", Dir: filepath.Join(paths.Repo, "skills", "plain")})
	theme := Theme{columns: 90}
	body, installed, _ := tocSkillBodyAt(newPageWidth(theme, 90), theme, skills, false, "")
	text := strings.Join(body, "\n")
	for _, want := range []string{"loose leaves", "II.", "hooks", "1 active · 1 linked of 3", "hook:guard", "active", "linked", "not cast",
		"event  PreToolUse · matcher Bash", "command bin/run.sh --strict", "source ", "link   ", "storage only"} {
		if !strings.Contains(text, want) {
			t.Fatalf("toc lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "installed") && !strings.Contains(text, "0 of 1 installed") {
		t.Fatalf("hooks must not be counted installed:\n%s", text)
	}
	if installed != 0 {
		t.Fatalf("installed counts hooks: %d", installed)
	}
	if folio := tocFolioFor(skills, installed, "claude"); !strings.Contains(folio, "hooks: 1 active, 1 linked of 3") || !strings.Contains(folio, "0 of 1 skills installed") {
		t.Fatalf("folio = %s", folio)
	}
	guardIndex := strings.Index(text, "hook:guard")
	plainIndex := strings.Index(text, "plain")
	if plainIndex < 0 || guardIndex < plainIndex {
		t.Fatalf("hooks chapter must follow skill chapters:\n%s", text)
	}
}

func TestTocSearchMatchesHookEventAndCommand(t *testing.T) {
	paths, _ := hookStateFixture(t)
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := filterCatalogSkills("PreToolUse", catalog.Skills); len(got) != 1 || got[0].Name != "guard" {
		t.Fatalf("event search = %v", got)
	}
	if got := filterCatalogSkills("hooks", catalog.Skills); len(got) != 3 {
		t.Fatalf("chapter search = %d", len(got))
	}
}

func TestHookStateTracksSettingsNotLinks(t *testing.T) {
	paths, _ := hookStateFixture(t)
	catalog, _ := LoadCatalog(paths)
	state := map[string][2]bool{}
	for _, skill := range catalog.Skills {
		state[skill.Name] = [2]bool{skill.HookActive(), skill.HookLinked()}
	}
	if state["guard"] != [2]bool{true, false} || state["notes"] != [2]bool{false, true} || state["idle"] != [2]bool{false, false} {
		t.Fatalf("state = %v", state)
	}
	// Removing only the link leaves the settings entry, so guard stays active.
	if err := os.Remove(filepath.Join(paths.HooksHomes()[0], "guard")); err != nil {
		t.Fatal(err)
	}
	catalog, _ = LoadCatalog(paths)
	for _, skill := range catalog.Skills {
		if skill.Name == "guard" && (!skill.HookActive() || skill.Installed()) {
			t.Fatalf("guard active=%v installed=%v", skill.HookActive(), skill.Installed())
		}
	}
	// A broken settings.json never reports active.
	if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, _ = LoadCatalog(paths)
	for _, skill := range catalog.Skills {
		if skill.HookActive() {
			t.Fatalf("%s active with broken settings", skill.Name)
		}
	}
	// Other familiars never register hooks in Claude settings.
	other := paths
	other.Familiar = "codex"
	if HookRegistered(other, Skill{Kind: HookKind}) {
		t.Fatal("empty hook registered")
	}
}

func TestIndexListsActiveHooksSeparatelyFromLinked(t *testing.T) {
	paths, repositories := hookStateFixture(t)
	indexed := indexFamiliars(paths, repositories)
	var claude indexedFamiliar
	for _, familiar := range indexed {
		if familiar.Name == "claude" {
			claude = familiar
		} else if len(familiar.Active) != 0 {
			t.Fatalf("%s lists active hooks", familiar.Name)
		}
	}
	if len(claude.Active) != 1 || claude.Active[0].Name != "guard" || claude.Active[0].Event != "PreToolUse" || claude.Active[0].Matcher != "Bash" || claude.Active[0].Link == "" {
		t.Fatalf("active = %#v", claude.Active)
	}
	if len(claude.Skills) != 1 || claude.Skills[0].Name != "notes" || claude.Skills[0].Kind != HookKind {
		t.Fatalf("linked = %#v", claude.Skills)
	}

	var out bytes.Buffer
	cli := &CLI{Out: &out, Err: &out, Paths: paths, Config: Config{Boring: true}}
	cli.showIndex(repositories)
	// Responsive wrapping may fold long rows; compare on collapsed whitespace.
	boring := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"hooks_active=1 hooks_linked=1", "hook=guard state=active event=PreToolUse matcher=Bash command=bin/run.sh --strict", "hook=notes link=", "state=linked"} {
		if !strings.Contains(boring, want) {
			t.Fatalf("boring index lacks %q:\n%s", want, boring)
		}
	}

	out.Reset()
	cli.Config.Boring = false
	cli.showIndex(repositories)
	text := out.String()
	for _, want := range []string{"hooks: 1 active, 1 linked of 3 bound", "active hooks", "hook:guard", "event PreToolUse · matcher Bash", "linked hooks", "storage only, not registered", "hook:notes"} {
		if !strings.Contains(text, want) {
			t.Fatalf("rich index lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "installed") && strings.Contains(text, "hooks installed") {
		t.Fatalf("index says hooks are installed:\n%s", text)
	}
	if strings.Index(text, "active hooks") > strings.Index(text, "linked hooks") {
		t.Fatalf("active must precede linked:\n%s", text)
	}
}
