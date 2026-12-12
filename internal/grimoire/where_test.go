package grimoire

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runWhere(t *testing.T, paths Paths, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: true}}
	code := cli.Run(context.Background(), append([]string{"where"}, args...))
	return code, out.String()
}

func TestWhereResourceReportsSourceCatalogAndInstalledLinksFromAnyCwd(t *testing.T) {
	paths := testPaths(t)
	initGit(t, paths.Repo)
	makeSkill(t, paths, "", "alpha", "First")
	source := filepath.Join(paths.Repo, "skills", "alpha")
	linkTo := func(home string) string {
		link := filepath.Join(home, "alpha")
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(source, link); err != nil {
			t.Fatal(err)
		}
		return link
	}
	claudeLink := linkTo(filepath.Join(paths.ClaudeHome, "skills"))
	t.Chdir(t.TempDir())

	code, body := runWhere(t, paths, "alpha")
	if code != 0 {
		t.Fatalf("where alpha = %d: %s", code, body)
	}
	for _, want := range []string{
		"resource=skill:alpha\tsource=" + source + "\tmarker=" + filepath.Join(source, "SKILL.md") + "\n",
		"catalog_link=" + filepath.Join(paths.ConfigHome, "skills", "alpha") + "\tstatus=missing\n",
		"familiar=claude\tinstalled=" + claudeLink + "\n",
		"familiar=codex\tinstalled=not installed\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("output missing %q:\n%s", want, body)
		}
	}

	if code, body := runWhere(t, paths, "--source", "alpha"); code != 0 || body != source+"\n" {
		t.Fatalf("where --source = %d: %q", code, body)
	}
	if code, body := runWhere(t, paths, "--source"); code != 1 || !strings.Contains(body, "needs a resource") {
		t.Fatalf("where --source alone = %d: %q", code, body)
	}
	if code, body := runWhere(t, paths, "nope"); code != 1 || !strings.Contains(body, "no skill or hook called nope") {
		t.Fatalf("where unknown = %d: %q", code, body)
	}
}

func TestWhereFamiliarPrintsBothHomes(t *testing.T) {
	paths := testPaths(t)
	code, body := runWhere(t, paths, "familiar", "claude")
	want := "familiar=claude\tskills=" + filepath.Join(paths.ClaudeHome, "skills") + "\thooks=" + filepath.Join(paths.ClaudeHome, "hooks") + "\thook_activation=activated\tactive=true\n"
	if code != 0 || body != want {
		t.Fatalf("where familiar claude = %d: %q, want %q", code, body, want)
	}
	t.Setenv("GRIMOIRE_CLAUDE_HOME", paths.ClaudeHome)
	code, body = runWhere(t, paths, "familiar", "claude")
	if want := strings.TrimSuffix(want, "\n") + "\tenv=GRIMOIRE_CLAUDE_HOME=" + paths.ClaudeHome + "\n"; code != 0 || body != want {
		t.Fatalf("where familiar claude with env = %d: %q, want %q", code, body, want)
	}
	if code, body := runWhere(t, paths, "familiar", "bogus"); code != 1 || !strings.Contains(body, "unknown familiar") {
		t.Fatalf("bogus familiar = %d: %q", code, body)
	}
}

func TestWhereOverviewListsConfigHomesAndEnvOverrides(t *testing.T) {
	paths := testPaths(t)
	initGit(t, paths.Repo)
	makeSkill(t, paths, "", "alpha", "First")
	t.Setenv("GRIMOIRE_CLAUDE_HOME", paths.ClaudeHome)
	t.Setenv("GRIMOIRE_REPO", "")
	t.Setenv("GRIMOIRE_OUTPUT", "/tmp/out")
	code, body := runWhere(t, paths)
	if code != 0 {
		t.Fatalf("where = %d: %s", code, body)
	}
	if strings.Contains(body, "env=GRIMOIRE_CLAUDE_HOME\tvalue=") {
		t.Errorf("familiar env must not be a global row:\n%s", body)
	}
	if !strings.Contains(body, "env=GRIMOIRE_OUTPUT\tvalue=/tmp/out\n") {
		t.Errorf("global GRIMOIRE_OUTPUT row missing:\n%s", body)
	}
	for _, want := range []string{
		"grimoire_home=" + paths.ConfigHome + "\n",
		"bindings=" + paths.BindingsFile() + "\n",
		"catalog_skills=" + filepath.Join(paths.ConfigHome, "skills") + "\n",
		"catalog_hooks=" + filepath.Join(paths.ConfigHome, "hooks") + "\n",
		"familiar=claude\tskills=" + filepath.Join(paths.ClaudeHome, "skills") + "\thooks=" + filepath.Join(paths.ClaudeHome, "hooks") + "\thook_activation=activated\tactive=true\tenv=GRIMOIRE_CLAUDE_HOME=" + paths.ClaudeHome + "\n",
		"familiar=global\t",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("output missing %q:\n%s", want, body)
		}
	}
}

func TestWhereOverviewEmptyBindingsIsNotAnError(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	code, body := runWhere(t, paths)
	if code != 0 || strings.Contains(body, "no skills are bound") || strings.Contains(body, "repo=") {
		t.Fatalf("boring where with nothing bound = %d: %q", code, body)
	}
}

func TestWhereRichHasSectionsEmptyRepositoriesAndEnvOnFamiliar(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	t.Setenv("GRIMOIRE_REPO", "")
	t.Setenv("GRIMOIRE_CLAUDE_HOME", paths.ClaudeHome)
	t.Setenv("GRIMOIRE_OUTPUT", "/tmp/out")
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: false}}
	if code := cli.Run(context.Background(), []string{"where"}); code != 0 {
		t.Fatalf("rich where = %d: %s", code, out.String())
	}
	body := out.String()
	for _, want := range []string{"G R I M O I R E", "F A M I L I A R S", "R E P O S I T O R I E S", "none bound"} {
		if !strings.Contains(body, want) {
			t.Errorf("rich output missing %q:\n%s", want, body)
		}
	}
	familiars := strings.Index(body, "F A M I L I A R S")
	output := strings.Index(body, "GRIMOIRE_OUTPUT=")
	if output < 0 || output > familiars {
		t.Errorf("GRIMOIRE_OUTPUT not in Grimoire section:\n%s", body)
	}
	claude := strings.Index(body, "Claude Code")
	env := strings.Index(body, "GRIMOIRE_CLAUDE_HOME=")
	opencode := strings.Index(body, "OpenCode")
	if claude < 0 || env < claude || (opencode >= 0 && env > opencode) {
		t.Errorf("env override not under claude familiar:\n%s", body)
	}
}
