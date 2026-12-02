package grimoire

import (
	"os"
	"strings"
	"testing"
)

// Only Claude hooks can be activated. Global, OpenCode and Codex hook links are
// storage only, and every command must say so. No hook runs and no real agent
// configuration is touched.
func TestStorageOnlyFamiliarsNeverClaimInstalledOrActivate(t *testing.T) {
	for _, familiar := range []string{"global", "opencode", "codex"} {
		t.Run(familiar, func(t *testing.T) {
			paths, _ := activationFixture(t, guardFrontmatter)
			paths.Familiar = familiar

			code, out := runCLI(t, paths, false, "yes\n", "cast", "hook:guard")
			if code != 0 || !strings.Contains(out, "storage only") || !strings.Contains(out, "not activated") {
				t.Fatalf("cast code=%d out=%s", code, out)
			}
			if strings.Contains(out, "hook:guard installed") || strings.Contains(out, "Add 1 hook") {
				t.Fatalf("cast claims install or asks to activate: %s", out)
			}
			if _, err := os.Stat(paths.ClaudeSettingsPath()); !os.IsNotExist(err) {
				t.Fatalf("claude settings touched: %v", err)
			}

			code, out = runCLI(t, paths, true, "", "toc")
			if code != 0 || !strings.Contains(out, "linked") || !strings.Contains(out, "activation=storage-only") || strings.Contains(out, "\tactive\t") {
				t.Fatalf("boring toc code=%d out=%s", code, out)
			}
			code, out = runCLI(t, paths, false, "", "toc")
			if code != 0 || !strings.Contains(out, "storage only") || strings.Contains(out, "active in Claude") {
				t.Fatalf("rich toc code=%d out=%s", code, out)
			}

			code, out = runCLI(t, paths, true, "", "where", "familiar", familiar)
			if code != 0 || !strings.Contains(out, "hook_activation=storage-only") {
				t.Fatalf("where familiar code=%d out=%s", code, out)
			}
			code, out = runCLI(t, paths, true, "", "where", "hook:guard")
			if code != 0 || !strings.Contains(out, "familiar="+familiar+"\tinstalled=") || !strings.Contains(out, "hook_activation=storage-only") {
				t.Fatalf("where hook code=%d out=%s", code, out)
			}
		})
	}
}

func TestClaudeKeepsActivatedHookLabels(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	paths.Familiar = "claude"
	code, out := runCLI(t, paths, true, "", "cast", "--yes", "hook:guard")
	if code != 0 || !strings.Contains(out, "activated") {
		t.Fatalf("cast code=%d out=%s", code, out)
	}
	code, out = runCLI(t, paths, true, "", "toc")
	if code != 0 || !strings.Contains(out, "\tactive\t") || !strings.Contains(out, "activation=activated") {
		t.Fatalf("toc code=%d out=%s", code, out)
	}
	if _, out = runCLI(t, paths, true, "", "where", "familiar", "claude"); !strings.Contains(out, "hook_activation=activated") {
		t.Fatalf("where = %s", out)
	}
}
