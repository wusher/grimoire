package grimoire

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Isolated temp homes and a local origin; no real settings or hooks are used.

func reviewFixture(t *testing.T) (Paths, string, string) {
	t.Helper()
	paths := testPaths(t)
	paths.Repo = ""
	origin := filepath.Join(paths.Home, "rev-origin")
	clone := filepath.Join(paths.Home, "rev")
	initGit(t, origin)
	dir := filepath.Join(origin, "hooks", "guard")
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: guard\ndescription: Guard\n" + guardFrontmatter + "---\n"
	if err := os.WriteFile(filepath.Join(dir, "HOOK.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "run.sh"), []byte("#!/bin/sh\necho one\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, origin, "one")
	gitClone(t, origin, clone)
	hook := ReadHook(filepath.Join(clone, "hooks", "guard"), clone, paths.HooksHomes())
	if result := BindSkills(paths, clone, []Skill{hook}); !result.OK() {
		t.Fatal(result.Message)
	}
	if code, out := runCLI(t, paths, false, "y\n", "cast", "hook:guard"); code != 0 || !strings.Contains(out, "activated") {
		t.Fatalf("cast code=%d out=%s", code, out)
	}
	return paths, origin, clone
}

func changeRunScript(t *testing.T, origin string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(origin, "hooks", "guard", "bin", "run.sh"), []byte("#!/bin/sh\necho two\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, origin, "two")
}

func TestActivationRecordsHookFolderHash(t *testing.T) {
	paths, _, clone := reviewFixture(t)
	ownership, err := configuredOwnership(paths)
	if err != nil || len(ownership.Hooks) != 1 {
		t.Fatalf("ownership=%#v err=%v", ownership, err)
	}
	if got := ownership.Hooks[0].Hash; got == "" || got != HashHookFolder(filepath.Join(clone, "hooks", "guard")) {
		t.Fatalf("hash=%q", got)
	}
}

func TestUpdateDeactivatesChangedHookUntilRecast(t *testing.T) {
	for _, command := range []string{"update", "index"} {
		paths, origin, _ := reviewFixture(t)
		changeRunScript(t, origin)
		args := []string{"update"}
		if command == "index" {
			args = []string{"index", "--refresh"}
		}
		code, out := runCLI(t, paths, true, "", args...)
		if code != 0 || !strings.Contains(out, "-echo one") || !strings.Contains(out, "+echo two") || !strings.Contains(out, "deactivated") {
			t.Fatalf("%s code=%d out=%s", command, code, out)
		}
		if len(preToolUse(t, paths)) != 0 {
			t.Fatalf("%s left hook active: %v", command, preToolUse(t, paths))
		}
		if ownership, _ := configuredOwnership(paths); len(ownership.Hooks) != 0 {
			t.Fatalf("ownership kept: %#v", ownership)
		}
		if code, out = runCLI(t, paths, false, "y\n", "cast", "hook:guard"); code != 0 || !strings.Contains(out, "activated") || len(preToolUse(t, paths)) != 1 {
			t.Fatalf("recast code=%d out=%s", code, out)
		}
		// Re-cast records the new hash, so the next refresh leaves it active.
		if code, out = runCLI(t, paths, true, "", args...); code != 0 || strings.Contains(out, "deactivated") || len(preToolUse(t, paths)) != 1 {
			t.Fatalf("after recast code=%d out=%s", code, out)
		}
	}
}

func TestUpdateKeepsUnchangedHookActive(t *testing.T) {
	paths, origin, _ := reviewFixture(t)
	if err := os.WriteFile(filepath.Join(origin, "README"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, origin, "unrelated")
	if code, out := runCLI(t, paths, true, "", "update"); code != 0 || strings.Contains(out, "deactivated") || len(preToolUse(t, paths)) != 1 {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

func TestHookReviewConfigOffSkipsAndDefaultsOn(t *testing.T) {
	paths, origin, _ := reviewFixture(t)
	if !(Config{}).ReviewHooks() {
		t.Fatal("hookreview must default on")
	}
	if code, out := runCLI(t, paths, true, "", "config", "hookreview", "off"); code != 0 || !strings.Contains(out, "hookreview=false") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if config, err := configuredOptions(paths); err != nil || config.ReviewHooks() {
		t.Fatalf("config=%#v err=%v", config, err)
	}
	changeRunScript(t, origin)
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: true}}
	cli.Config, _ = configuredOptions(paths)
	cli.Config.Boring = true
	if code := cli.Run(context.Background(), []string{"update"}); code != 0 || strings.Contains(out.String(), "deactivated") || len(preToolUse(t, paths)) != 1 {
		t.Fatalf("code=%d out=%s", code, out.String())
	}
}
