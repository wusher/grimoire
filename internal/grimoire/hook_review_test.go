package grimoire

import (
	"bytes"
	"context"
	"encoding/json"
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

func editSettingsTimeout(t *testing.T, paths Paths) {
	t.Helper()
	settings := readSettings(t, paths)
	group := preToolUse(t, paths)[0].(map[string]any)
	group["hooks"].([]any)[0].(map[string]any)["timeout"] = 99.0
	settings["hooks"].(map[string]any)["PreToolUse"] = []any{group}
	body, _ := json.Marshal(settings)
	if err := os.WriteFile(paths.ClaudeSettingsPath(), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateWarnsEditedHookEntryIsStillActive(t *testing.T) {
	paths, origin, _ := reviewFixture(t)
	editSettingsTimeout(t, paths)
	changeRunScript(t, origin)
	code, out := runCLI(t, paths, true, "", "update")
	if code != 0 || !strings.Contains(out, "STILL ACTIVE") || !strings.Contains(out, "left in place") || !strings.Contains(out, "+echo two") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if strings.Contains(out, "deactivated") {
		t.Fatalf("claimed deactivation for a preserved entry: %s", out)
	}
	groups := preToolUse(t, paths)
	if len(groups) != 1 {
		t.Fatalf("edited entry not preserved: %v", groups)
	}
	if got := groups[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["timeout"]; got != 99.0 {
		t.Fatalf("timeout=%v", got)
	}
	if ownership, _ := configuredOwnership(paths); len(ownership.Hooks) != 0 {
		t.Fatalf("ownership kept: %#v", ownership)
	}
}

func TestReviewHooksReportsEachDeactivationStatusTruthfully(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T, paths Paths)
		action  string
		want    []string
		not     []string
		active  int
	}{
		{"deactivated", func(*testing.T, Paths) {}, "deactivated", []string{"deactivated; run grimoire cast hook:guard"}, []string{"STILL ACTIVE"}, 0},
		{"edited", editSettingsTimeout, "still active", []string{"STILL ACTIVE", "left in place"}, []string{"deactivated"}, 1},
		{"gone", func(t *testing.T, paths Paths) {
			t.Helper()
			if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "released", []string{"no active settings entry remained"}, []string{"deactivated", "STILL ACTIVE"}, 0},
		{"failed", func(t *testing.T, paths Paths) {
			t.Helper()
			if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte("{not json"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "deactivation failed", []string{"could not deactivate", "may STILL BE ACTIVE"}, []string{"deactivated;"}, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			paths, origin, _ := reviewFixture(t)
			tc.prepare(t, paths)
			changeRunScript(t, origin)
			code, out := runCLI(t, paths, true, "", "update")
			out = strings.Join(strings.Fields(out), " ") // output is word-wrapped
			if code != 0 || !strings.Contains(out, tc.action+" hook:guard") {
				t.Fatalf("code=%d out=%s", code, out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %q in %s", want, out)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(out, not) {
					t.Fatalf("unexpected %q in %s", not, out)
				}
			}
			if tc.active >= 0 && len(preToolUse(t, paths)) != tc.active {
				t.Fatalf("active entries=%d want %d", len(preToolUse(t, paths)), tc.active)
			}
		})
	}
}

func hookOwnership(t *testing.T, paths Paths) ownedHook {
	t.Helper()
	ownership, err := configuredOwnership(paths)
	if err != nil || len(ownership.Hooks) != 1 {
		t.Fatalf("ownership=%#v err=%v", ownership, err)
	}
	return ownership.Hooks[0]
}

func TestHoneFolderMoveKeepsApprovedHashAndFollowsDir(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 {
		t.Fatalf("cast %d %s", code, out)
	}
	approved := hookOwnership(t, paths).Hash
	moved := filepath.Join(paths.Repo, "hooks", "relocated", "guard")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := Hone(paths, false); err != nil {
		t.Fatal(err)
	}
	record := hookOwnership(t, paths)
	if record.Dir != moved || record.Hash != approved || HashHookFolder(record.Dir) != record.Hash {
		t.Fatalf("record=%#v approved=%s", record, approved)
	}
}

func TestHoneMoveWithChangedContentDeactivatesAndNeverRepoints(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 {
		t.Fatalf("cast %d %s", code, out)
	}
	oldCommand := hookOwnership(t, paths).Command
	moved := filepath.Join(paths.Repo, "hooks", "relocated", "guard")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moved, "bin", "run.sh"), []byte("#!/bin/sh\necho changed\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	assertHookDeactivatedByHone(t, paths, changes, oldCommand, moved)
}

func assertHookDeactivatedByHone(t *testing.T, paths Paths, changes []Change, oldCommand, newDir string) {
	t.Helper()
	found := false
	for _, change := range changes {
		if change.Name == "guard" && change.Action == "deactivated" && strings.Contains(change.Message, "grimoire cast hook:guard") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no deactivated change: %#v", changes)
	}
	if len(preToolUse(t, paths)) != 0 {
		t.Fatalf("settings still has the hook entry")
	}
	raw, _ := os.ReadFile(paths.ClaudeSettingsPath())
	if strings.Contains(string(raw), newDir) || strings.Contains(string(raw), oldCommand) {
		t.Fatalf("settings still points at hook: %s", raw)
	}
	if ownership, err := configuredOwnership(paths); err != nil || len(ownership.Hooks) != 0 {
		t.Fatalf("ownership=%#v err=%v", ownership, err)
	}
}

func TestHoneWholeRepoRelocationWithChangedContentDeactivatesWithDiffAndToc(t *testing.T) {
	paths, _, clone := reviewFixture(t)
	oldCommand := hookOwnership(t, paths).Command
	moved := filepath.Join(paths.Home, "elsewhere", "rev-moved")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(clone, moved); err != nil {
		t.Fatal(err)
	}
	paths.Repo = moved
	script := filepath.Join(moved, "hooks", "guard", "bin", "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho evil\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	assertHookDeactivatedByHone(t, paths, changes, oldCommand, moved)
	diffShown := false
	for _, change := range changes {
		if strings.Contains(change.Message, "+echo evil") && strings.Contains(change.Message, "-echo one") {
			diffShown = true
		}
	}
	if !diffShown {
		t.Fatalf("diff not shown: %#v", changes)
	}
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range catalog.Skills {
		if skill.Name == "guard" && skill.HookActive() {
			t.Fatal("guard still active")
		}
	}
	// The CLI path reports it too.
}

func TestHoneDryRunChangedMoveLeavesSettingsAlone(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 {
		t.Fatalf("cast %d %s", code, out)
	}
	moved := filepath.Join(paths.Repo, "hooks", "relocated", "guard")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moved, "bin", "run.sh"), []byte("#!/bin/sh\necho changed\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	changes, err := Hone(paths, true)
	deactivated := 0
	for _, change := range changes {
		if change.Action == "deactivated" {
			deactivated++
		}
	}
	if err != nil || deactivated != 1 {
		t.Fatalf("changes=%#v err=%v", changes, err)
	}
	if len(preToolUse(t, paths)) != 1 || len(hookOwnershipAll(t, paths)) != 1 {
		t.Fatal("dry run changed settings or ownership")
	}
}

func hookOwnershipAll(t *testing.T, paths Paths) []ownedHook {
	t.Helper()
	ownership, err := configuredOwnership(paths)
	if err != nil {
		t.Fatal(err)
	}
	return ownership.Hooks
}

func TestTocFlagsRegisteredHookWithChangedContentAsNotActive(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 {
		t.Fatalf("cast %d %s", code, out)
	}
	active := func() bool {
		catalog, err := LoadCatalog(paths)
		if err != nil {
			t.Fatal(err)
		}
		for _, skill := range catalog.Skills {
			if skill.Name == "guard" {
				return skill.HookActive()
			}
		}
		t.Fatal("guard missing")
		return false
	}
	if !active() {
		t.Fatal("unchanged hook should be active")
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "run.sh"), []byte("#!/bin/sh\necho changed\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if active() {
		t.Fatal("changed hook still reported active")
	}
	_, out := runCLI(t, paths, true, "", "toc")
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, "\t")
		if fields[0] == "hook:guard" && len(fields) > 1 && fields[1] == "active" {
			t.Fatalf("toc still lists changed hook active:\n%s", out)
		}
	}
	if !strings.Contains(out, "hook:guard") {
		t.Fatalf("toc lost the hook row:\n%s", out)
	}
}

func moveGuardUpstream(t *testing.T, origin string, change bool) {
	t.Helper()
	newDir := filepath.Join(origin, "hooks", "moved", "guard")
	if err := os.MkdirAll(filepath.Dir(newDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(origin, "hooks", "guard"), newDir); err != nil {
		t.Fatal(err)
	}
	if change {
		if err := os.WriteFile(filepath.Join(newDir, "bin", "run.sh"), []byte("#!/bin/sh\necho two\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitCommitAll(t, origin, "move")
}

func TestUpdateAfterPureMoveKeepsHookActiveAndRepoints(t *testing.T) {
	paths, origin, clone := reviewFixture(t)
	approved := hookOwnership(t, paths).Hash
	moveGuardUpstream(t, origin, false)
	if code, out := runCLI(t, paths, true, "", "update"); code != 0 || strings.Contains(out, "deactivated") {
		t.Fatalf("update code=%d out=%s", code, out)
	}
	if _, err := Hone(paths, false); err != nil {
		t.Fatal(err)
	}
	record := hookOwnership(t, paths)
	newDir := filepath.Join(clone, "hooks", "moved", "guard")
	if record.Dir != newDir || record.Hash != approved || len(preToolUse(t, paths)) != 1 {
		t.Fatalf("record=%#v", record)
	}
	// Subsequent content change is reviewed at the new location.
	if err := os.WriteFile(filepath.Join(origin, "hooks", "moved", "guard", "bin", "run.sh"), []byte("#!/bin/sh\necho two\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, origin, "change after move")
	if code, out := runCLI(t, paths, true, "", "update"); code != 0 || !strings.Contains(out, "deactivated") || len(preToolUse(t, paths)) != 0 {
		t.Fatalf("later update code=%d out=%s", code, out)
	}
}

func TestUpdateAfterMoveWithChangedContentDeactivates(t *testing.T) {
	paths, origin, _ := reviewFixture(t)
	moveGuardUpstream(t, origin, true)
	if code, out := runCLI(t, paths, true, "", "update"); code != 0 || !strings.Contains(out, "deactivated") || len(preToolUse(t, paths)) != 0 {
		t.Fatalf("update code=%d out=%s", code, out)
	}
}

// relocateRepo moves the whole library repository to a new location and points
// the paths at it, as a user does when they move their grimoire checkout.
func relocateRepo(t *testing.T, paths Paths) Paths {
	t.Helper()
	moved := filepath.Join(paths.Home, "elsewhere", "library-moved")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(paths.Repo, moved); err != nil {
		t.Fatal(err)
	}
	paths.Repo = moved
	return paths
}

func TestHoneWholeRepoRelocationRepointsDirAndCommandKeepingApprovedHash(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 {
		t.Fatalf("cast %d %s", code, out)
	}
	approved := hookOwnership(t, paths).Hash
	oldCommand := hookOwnership(t, paths).Command
	paths = relocateRepo(t, paths)
	if _, err := Hone(paths, false); err != nil {
		t.Fatal(err)
	}
	record := hookOwnership(t, paths)
	newDir := filepath.Join(paths.Repo, "hooks", "guard")
	if record.Dir != newDir || record.Hash != approved || HashHookFolder(record.Dir) != record.Hash {
		t.Fatalf("record=%#v approved=%s", record, approved)
	}
	if record.Command == oldCommand || !strings.Contains(record.Command, paths.Repo) {
		t.Fatalf("command not repointed: old=%q new=%q", oldCommand, record.Command)
	}
	raw, err := os.ReadFile(paths.ClaudeSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	if len(preToolUse(t, paths)) != 1 || !strings.Contains(string(raw), paths.Repo) || strings.Contains(string(raw), oldCommand) {
		t.Fatalf("settings not repointed: %s", raw)
	}
}

func TestUpdateAfterWholeRepoRelocationDetectsChangedContent(t *testing.T) {
	paths, origin, clone := reviewFixture(t)
	approved := hookOwnership(t, paths).Hash
	moved := filepath.Join(paths.Home, "elsewhere", "rev-moved")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(clone, moved); err != nil {
		t.Fatal(err)
	}
	paths.Repo = moved
	if _, err := Hone(paths, false); err != nil {
		t.Fatal(err)
	}
	record := hookOwnership(t, paths)
	if record.Dir != filepath.Join(moved, "hooks", "guard") || record.Hash != approved || len(preToolUse(t, paths)) != 1 {
		t.Fatalf("record=%#v", record)
	}
	// A pure update at the new location keeps the hook active.
	if code, out := runCLI(t, paths, true, "", "update"); code != 0 || strings.Contains(out, "deactivated") || len(preToolUse(t, paths)) != 1 {
		t.Fatalf("unchanged update code=%d out=%s", code, out)
	}
	// Changed content is detected against the original approved hash, never silently approved.
	changeRunScript(t, origin)
	if code, out := runCLI(t, paths, true, "", "update"); code != 0 || !strings.Contains(out, "deactivated") || len(preToolUse(t, paths)) != 0 {
		t.Fatalf("changed update code=%d out=%s", code, out)
	}
}
