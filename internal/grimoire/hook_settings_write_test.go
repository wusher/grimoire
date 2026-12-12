package grimoire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sandbox only: every path lives under testPaths' temporary home.

func TestCastWritesThroughSettingsSymlink(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	dotfiles := filepath.Join(t.TempDir(), "dotfiles", "claude-settings.json")
	if err := os.MkdirAll(filepath.Dir(dotfiles), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dotfiles, []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	link := paths.ClaudeSettingsPath()
	if err := os.Symlink(dotfiles, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if code, out := runCLI(t, paths, true, "", "cast", "--yes", "hook:guard"); code != 0 {
		t.Fatalf("cast code=%d out=%s", code, out)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink replaced by regular file: %v %v", info, err)
	}
	if got, _ := os.Readlink(link); got != dotfiles {
		t.Fatalf("link now points at %q, want %q", got, dotfiles)
	}
	body, err := os.ReadFile(dotfiles)
	if err != nil || !strings.Contains(string(body), "run.sh") || !strings.Contains(string(body), `"theme": "dark"`) {
		t.Fatalf("dotfiles target not updated: %s %v", body, err)
	}
	backup, err := os.ReadFile(link + settingsBackupSuffix)
	if err != nil || string(backup) != `{"theme":"dark"}` {
		t.Fatalf("backup = %q, %v", backup, err)
	}
}

func TestWriteFileAtomicCreatesDanglingSymlinkTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real", "settings.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "settings.json")
	if err := os.Symlink(filepath.Join("real", "settings.json"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := writeFileAtomic(link, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link not retained: %v %v", info, err)
	}
	if body, err := os.ReadFile(target); err != nil || string(body) != "{}" {
		t.Fatalf("target = %q %v", body, err)
	}
}

func TestCastPreservesKeyOrderAndLiteralCharacters(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	existing := `{
  "zeta": 1,
  "model": "opus",
  "hooks": {
    "PostToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "a && b > /dev/null <in"}]}],
    "PreToolUse": [{"matcher": "Edit", "hooks": [{"type": "command", "command": "x & y"}]}]
  },
  "alpha": {"z": true, "a": "<tag>&"}
}`
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runCLI(t, paths, true, "", "cast", "--yes", "hook:guard"); code != 0 {
		t.Fatalf("cast code=%d out=%s", code, out)
	}
	raw, _ := os.ReadFile(paths.ClaudeSettingsPath())
	got := string(raw)
	for _, literal := range []string{"a && b > /dev/null <in", "x & y", "<tag>&"} {
		if !strings.Contains(got, literal) {
			t.Fatalf("%q was escaped or lost:\n%s", literal, got)
		}
	}
	if strings.Contains(got, `\u0026`) || strings.Contains(got, `\u003c`) || strings.Contains(got, `\u003e`) {
		t.Fatalf("HTML escaping present:\n%s", got)
	}
	assertOrder(t, got, `"zeta"`, `"model"`, `"hooks"`, `"alpha"`)
	assertOrder(t, got, `"PostToolUse"`, `"PreToolUse"`)
	assertOrder(t, got, `"z": true`, `"a": "<tag>&"`)
	if !strings.Contains(got, filepath.Join(dir, "bin/run.sh")+" --strict") {
		t.Fatalf("hook not added:\n%s", got)
	}

	if code, out := runCLI(t, paths, true, "", "banish", "hook:guard"); code != 0 {
		t.Fatalf("banish code=%d out=%s", code, out)
	}
	raw, _ = os.ReadFile(paths.ClaudeSettingsPath())
	got = string(raw)
	assertOrder(t, got, `"zeta"`, `"model"`, `"hooks"`, `"alpha"`)
	if !strings.Contains(got, "x & y") || strings.Contains(got, "run.sh") {
		t.Fatalf("banish result wrong:\n%s", got)
	}
}

func assertOrder(t *testing.T, body string, markers ...string) {
	t.Helper()
	last := -1
	for _, marker := range markers {
		at := strings.Index(body, marker)
		if at < 0 || at < last {
			t.Fatalf("%s out of order or missing in:\n%s", marker, body)
		}
		last = at
	}
}

func TestRepairHooksRestoreUndoesMultipleHooksInOneSettingsFile(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	second := filepath.Join(paths.Repo, "hooks", "second")
	if err := os.MkdirAll(filepath.Join(second, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: second\ndescription: Second\n" + guardFrontmatter + "---\n"
	if err := os.WriteFile(filepath.Join(second, "HOOK.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dotfiles := filepath.Join(t.TempDir(), "settings.json")
	original := `{"zeta": 1, "note": "a && b <c>", "hooks": {}}`
	if err := os.WriteFile(dotfiles, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	link := paths.ClaudeSettingsPath()
	if err := os.Symlink(dotfiles, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, name := range []string{"hook:guard", "hook:second"} {
		if code, out := runCLI(t, paths, true, "", "cast", "--yes", name); code != 0 {
			t.Fatalf("cast %s code=%d out=%s", name, code, out)
		}
	}
	// Move both hook folders so repair rewrites both records in one file.
	moved := filepath.Join(paths.Repo, "hooks", "relocated")
	if err := os.MkdirAll(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, filepath.Join(moved, "guard")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(second, filepath.Join(moved, "second")); err != nil {
		t.Fatal(err)
	}
	beforeSettings, _ := os.ReadFile(dotfiles)
	beforeOwnership, err := configuredOwnership(paths)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	ownership := beforeOwnership.clone()
	changes, restore, err := repairHooks(catalog, &ownership, false)
	if err != nil || len(changes) != 2 {
		t.Fatalf("changes=%v err=%v", changes, err)
	}
	if mid, _ := os.ReadFile(dotfiles); string(mid) == string(beforeSettings) {
		t.Fatal("repair did not change settings")
	}
	// A later Hone step fails: the caller restores.
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(dotfiles)
	if string(after) != string(beforeSettings) {
		t.Fatalf("settings not fully restored:\n%s\nwant:\n%s", after, beforeSettings)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink lost: %v %v", info, err)
	}
	if got, _ := os.Readlink(link); got != dotfiles {
		t.Fatalf("link = %q", got)
	}
	onDisk, err := configuredOwnership(paths)
	if err != nil || canonicalJSON(onDisk.Hooks) != canonicalJSON(beforeOwnership.Hooks) {
		t.Fatalf("ownership changed: %#v %v", onDisk.Hooks, err)
	}
}

func danglingSettingsLink(t *testing.T, paths Paths) (link, target string) {
	t.Helper()
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	target = filepath.Join(paths.ClaudeHome, "real", "target.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	link = paths.ClaudeSettingsPath()
	if err := os.Symlink(filepath.Join("real", "target.json"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return link, target
}

func assertDanglingRestored(t *testing.T, link, target string) {
	t.Helper()
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink not preserved: %v %v", info, err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("newly created target left behind: %v", err)
	}
}

func TestActivationFailureRestoresDanglingSettingsSymlink(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	link, target := danglingSettingsLink(t, paths)
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	hook, _ := catalog.Find("hook:guard")
	// Ownership reads as absent but its write target sits in an unwritable
	// directory, so the failure happens only after settings were saved.
	if os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced for root")
	}
	locked := filepath.Join(t.TempDir(), "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ConfigHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(locked, "ownership.json"), paths.OwnershipFile()); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	result := ActivateHook(paths, *hook)
	if result.Status != ActivationFailed || !strings.Contains(result.Message, "save ownership") {
		t.Fatalf("result = %#v", result)
	}
	assertDanglingRestored(t, link, target)
}

func TestSettingsRestoreDanglingSymlinkAfterSave(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	link, target := danglingSettingsLink(t, paths)
	doc, err := loadSettings(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("save did not create target: %v", err)
	}
	if err := doc.restore(); err != nil {
		t.Fatal(err)
	}
	assertDanglingRestored(t, link, target)
}

func TestSettingsRestoreRewritesExistingSymlinkTarget(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	link, target := danglingSettingsLink(t, paths)
	if err := os.WriteFile(target, []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := loadSettings(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(link, []byte(`{"b":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := doc.restore(); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(target); string(body) != `{"a":1}` {
		t.Fatalf("target = %s", body)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink not preserved: %v", err)
	}
}
