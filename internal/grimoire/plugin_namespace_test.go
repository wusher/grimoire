package grimoire

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePlugin(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude-plugin", "plugin.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSkillDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: x\ndescription: d\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPluginNamespace(t *testing.T) {
	long := strings.Repeat("a", 65)
	tests := []struct {
		name, outer, inner string
		wantNS             string
		wantProblem        bool
	}{
		{"root plugin", `{"name":"acme"}`, "", "acme", false},
		{"no plugin", "", "", "", false},
		{"nested nearest wins", `{"name":"outer"}`, `{"name":"inner"}`, "inner", false},
		{"bad json", `{`, "", "", true},
		{"unsafe dots", `{"name":"../x"}`, "", "", true},
		{"space", `{"name":"a b"}`, "", "", true},
		{"too long", `{"name":"` + long + `"}`, "", "", true},
		{"empty", `{"name":""}`, "", "", true},
		{"missing", `{}`, "", "", true},
		{"non-string", `{"name":3}`, "", "", true},
		{"bad nearest no fallback", `{"name":"outer"}`, `{`, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			if tt.outer != "" {
				writePlugin(t, repo, tt.outer)
			}
			skill := filepath.Join(repo, "skills", "alpha")
			writeSkillDir(t, skill)
			if tt.inner != "" {
				writePlugin(t, filepath.Join(repo, "skills"), tt.inner)
			}
			got := readResource(skill, filepath.Join(repo, "skills"), repo, nil, SkillKind)
			if got.Namespace != tt.wantNS || (got.namespaceProblem != "") != tt.wantProblem {
				t.Fatalf("ns=%q problem=%q", got.Namespace, got.namespaceProblem)
			}
			if tt.wantNS != "" && got.QualifiedName() != tt.wantNS+":alpha" {
				t.Fatalf("qualified %q", got.QualifiedName())
			}
		})
	}
}

func TestQualifiedNameWithoutNamespace(t *testing.T) {
	if (Skill{Name: "a"}).QualifiedName() != "a" {
		t.Fatal("expected bare name")
	}
}

func TestPluginNamespaceOutsideRootAndSymlink(t *testing.T) {
	repo := t.TempDir()
	other := t.TempDir()
	writePlugin(t, repo, `{"name":"acme"}`)
	if ns, _ := pluginNamespace(other, repo); ns != "" {
		t.Fatalf("outside dir got %q", ns)
	}
	writePlugin(t, other, `{"name":"own"}`)
	if ns, _ := pluginNamespace(other, repo); ns != "own" {
		t.Fatalf("own dir got %q", ns)
	}
	real := filepath.Join(t.TempDir(), "real.json")
	if err := os.WriteFile(real, []byte(`{"name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := t.TempDir()
	if err := os.MkdirAll(filepath.Join(link, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(link, ".claude-plugin", "plugin.json")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if ns, problem := pluginNamespace(link, link); ns != "" || problem == "" {
		t.Fatalf("symlink accepted: %q %q", ns, problem)
	}
	dirRepo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirRepo, ".claude-plugin", "plugin.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if ns, problem := pluginNamespace(dirRepo, dirRepo); ns != "" || problem == "" {
		t.Fatalf("dir accepted")
	}
	big := t.TempDir()
	writePlugin(t, big, `{"name":"a","x":"`+strings.Repeat("y", maxPluginManifestSize)+`"}`)
	if ns, problem := pluginNamespace(big, big); ns != "" || problem == "" {
		t.Fatalf("big accepted")
	}
}

func TestBadPluginWarningInCLIAndDiscover(t *testing.T) {
	paths := testPaths(t)
	writePlugin(t, paths.Repo, `{"name":"a b"}`)
	writeSkillDir(t, filepath.Join(paths.Repo, "skills", "alpha"))
	_, out := runCLI(t, paths, true, "", "list")
	if !strings.Contains(out, ".claude-plugin/plugin.json") && !strings.Contains(out, filepath.Join(".claude-plugin", "plugin.json")) {
		t.Fatalf("no warning: %s", out)
	}
	catalog, err := LoadCatalog(paths)
	if err != nil || len(catalog.BadPlugins) != 1 || catalog.Skills[0].Namespace != "" {
		t.Fatalf("%v %v", err, catalog.BadPlugins)
	}
}

func TestSymlinkedPluginFolderRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "plugin.json"), []byte(`{"name":"evil"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".claude-plugin")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	ns, problem := pluginNamespace(root, root)
	if ns != "" || !strings.Contains(problem, "plugin.json") || !strings.Contains(problem, "real folder") {
		t.Fatalf("ns=%q problem=%q", ns, problem)
	}
}

func TestPluginFolderIsFileRejected(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".claude-plugin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ns, problem := pluginNamespace(root, root); ns != "" || problem == "" {
		t.Fatalf("ns=%q problem=%q", ns, problem)
	}
}

func TestBadPluginDiscoverDiagnosticsAndStderr(t *testing.T) {
	paths := testPaths(t)
	initGit(t, paths.Repo)
	writePlugin(t, paths.Repo, `{"name":"a b"}`)
	writeSkillDir(t, filepath.Join(paths.Repo, "skills", "alpha"))
	_, _, diags, err := DiscoverRepositoryResourcesWithDiagnostics(paths, paths.Repo)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range diags {
		if strings.Contains(d, "plugin.json") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("diagnostics = %q", diags)
	}
	var out, errBuf bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &errBuf, Paths: paths, Config: Config{Boring: true}}
	cli.Run(context.Background(), []string{"list"})
	if !strings.Contains(errBuf.String(), "plugin.json") || strings.Contains(out.String(), "plugin.json") {
		t.Fatalf("out=%q err=%q", out.String(), errBuf.String())
	}
}

func TestPluginHookNotNamespaced(t *testing.T) {
	repo := t.TempDir()
	writePlugin(t, repo, `{"name":"acme"}`)
	hookDir := filepath.Join(repo, "hooks", "guard")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hookDir, "HOOK.md"), []byte("---\nname: guard\ndescription: d\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hook := readResource(hookDir, filepath.Join(repo, "hooks"), repo, nil, HookKind)
	if got := hook.QualifiedName(); got != "guard" {
		t.Fatalf("QualifiedName = %q", got)
	}
	for _, line := range whereResourceLines(Paths{}, hook) {
		for _, f := range line {
			if strings.HasPrefix(f, "namespace=") {
				t.Fatalf("hook has %q", f)
			}
		}
	}
	if _, ok := skillMatchScoreWith("acme", hook); ok {
		t.Fatal("search for plugin name matched hook")
	}
	skill := Skill{Kind: SkillKind, Name: "review", Namespace: "acme"}
	if _, ok := skillMatchScoreWith("acme", skill); !ok {
		t.Fatal("skill should match plugin name")
	}
}
