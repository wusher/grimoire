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

// All tests use temporary homes; no real ~/.claude is read or written and no hook runs.

func activationFixture(t *testing.T, frontmatter string) (Paths, string) {
	t.Helper()
	paths := testPaths(t)
	dir := filepath.Join(paths.Repo, "hooks", "guard")
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: guard\ndescription: Guard\n" + frontmatter + "---\n"
	if err := os.WriteFile(filepath.Join(dir, "HOOK.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return paths, dir
}

const guardFrontmatter = "event: PreToolUse\nmatcher: Bash\ncommand: bin/run.sh --strict\ntimeout: 15\n"

func runCLI(t *testing.T, paths Paths, boring bool, input string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(input), Out: &out, Err: &out, Paths: paths, Config: Config{Boring: boring}}
	code := cli.Run(context.Background(), args)
	return code, out.String()
}

func readSettings(t *testing.T, paths Paths) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(paths.ClaudeSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	return settings
}

func preToolUse(t *testing.T, paths Paths) []any {
	t.Helper()
	hooks, _ := readSettings(t, paths)["hooks"].(map[string]any)
	groups, _ := hooks["PreToolUse"].([]any)
	return groups
}

func TestCastActivatesClaudeHookWithConfirmationAndOwnsEntry(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	existing := `{"theme":"dark","hooks":{"PreToolUse":[{"matcher":"Edit","hooks":[{"type":"command","command":"/usr/bin/user-hook"}]}]}}`
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}

	code, out := runCLI(t, paths, false, "n\n", "cast", "hook:guard")
	if code != 0 || !strings.Contains(out, filepath.Join(dir, "bin/run.sh")+" --strict") || !strings.Contains(out, "not activated") {
		t.Fatalf("declined cast code=%d out=%s", code, out)
	}
	if len(preToolUse(t, paths)) != 1 {
		t.Fatal("declined confirmation changed settings")
	}
	if _, err := os.Stat(paths.ClaudeSettingsPath() + settingsBackupSuffix); !os.IsNotExist(err) {
		t.Fatal("backup written without a settings write")
	}

	if code, out = runCLI(t, paths, false, "yes\n", "cast", "hook:guard"); code != 0 || !strings.Contains(out, "activated") {
		t.Fatalf("confirmed cast code=%d out=%s", code, out)
	}
	groups := preToolUse(t, paths)
	if len(groups) != 2 {
		t.Fatalf("groups = %v", groups)
	}
	got, _ := json.Marshal(groups[1])
	want := `{"hooks":[{"command":"` + filepath.Join(dir, "bin/run.sh") + ` --strict","timeout":15,"type":"command"}],"matcher":"Bash"}`
	if string(got) != want {
		t.Fatalf("entry = %s\nwant %s", got, want)
	}
	if readSettings(t, paths)["theme"] != "dark" {
		t.Fatal("unrelated settings lost")
	}
	backup, err := os.ReadFile(paths.ClaudeSettingsPath() + settingsBackupSuffix)
	if err != nil || string(backup) != existing {
		t.Fatalf("backup = %q, %v", backup, err)
	}
	ownership, err := configuredOwnership(paths)
	if err != nil || len(ownership.Hooks) != 1 || ownership.Hooks[0].Event != "PreToolUse" {
		t.Fatalf("ownership = %#v, %v", ownership, err)
	}

	// Second cast is idempotent and the backup keeps the original bytes.
	if _, out = runCLI(t, paths, false, "y\n", "cast", "hook:guard"); !strings.Contains(out, "already active") || len(preToolUse(t, paths)) != 2 {
		t.Fatalf("recast out=%s groups=%v", out, preToolUse(t, paths))
	}

	if code, out = runCLI(t, paths, true, "", "banish", "hook:guard"); code != 0 || !strings.Contains(out, "deactivated") {
		t.Fatalf("banish code=%d out=%s", code, out)
	}
	groups = preToolUse(t, paths)
	if len(groups) != 1 || !strings.Contains(canonicalJSON(groups[0]), "user-hook") {
		t.Fatalf("banish groups = %v", groups)
	}
	if ownership, _ = configuredOwnership(paths); len(ownership.Hooks) != 0 {
		t.Fatalf("ownership not released: %#v", ownership)
	}
}

func TestBoringCastRequiresYesBeforeAnyChange(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	code, out := runCLI(t, paths, true, "y\n", "cast", "hook:guard")
	if code == 0 || !strings.Contains(out, "--yes") {
		t.Fatalf("boring cast without --yes code=%d out=%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(paths.HooksHomes()[0], "guard")); !os.IsNotExist(err) {
		t.Fatal("link created despite refusal")
	}
	if _, err := os.Stat(paths.ClaudeSettingsPath()); !os.IsNotExist(err) {
		t.Fatal("settings created despite refusal")
	}
	if code, out = runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 {
		t.Fatalf("boring --yes code=%d out=%s", code, out)
	}
	if len(preToolUse(t, paths)) != 1 {
		t.Fatalf("groups = %v", preToolUse(t, paths))
	}
	// Fresh file: no prior content, so no backup.
	if _, err := os.Stat(paths.ClaudeSettingsPath() + settingsBackupSuffix); !os.IsNotExist(err) {
		t.Fatal("backup for a settings file that did not exist")
	}
}

func TestStorageOnlyAndOtherFamiliarHooksNeverTouchSettings(t *testing.T) {
	paths, _ := activationFixture(t, "")
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard"); code != 0 {
		t.Fatalf("storage-only cast code=%d out=%s", code, out)
	}
	if _, err := os.Stat(paths.ClaudeSettingsPath()); !os.IsNotExist(err) {
		t.Fatal("storage-only hook created settings")
	}
	other, _ := activationFixture(t, "event: Stop\ncommand: run.sh\nfamiliars: [codex]\n")
	other.Familiar = "claude"
	if code, out := runCLI(t, other, true, "", "cast", "hook:guard"); code != 0 {
		t.Fatalf("codex-only cast code=%d out=%s", code, out)
	}
	if _, err := os.Stat(other.ClaudeSettingsPath()); !os.IsNotExist(err) {
		t.Fatal("codex-only hook touched Claude settings")
	}
}

func TestBanishPreservesUserEditedEntryAndReleasesOwnership(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 {
		t.Fatalf("cast %d %s", code, out)
	}
	settings := readSettings(t, paths)
	group := preToolUse(t, paths)[0].(map[string]any)
	group["hooks"].([]any)[0].(map[string]any)["timeout"] = 99.0
	hooks := settings["hooks"].(map[string]any)
	hooks["PreToolUse"] = []any{group}
	body, _ := json.Marshal(settings)
	if err := os.WriteFile(paths.ClaudeSettingsPath(), body, 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := runCLI(t, paths, true, "", "banish", "hook:guard")
	if code != 0 || !strings.Contains(out, "edited since cast") {
		t.Fatalf("banish code=%d out=%s", code, out)
	}
	if len(preToolUse(t, paths)) != 1 {
		t.Fatal("edited entry was removed")
	}
	if ownership, _ := configuredOwnership(paths); len(ownership.Hooks) != 0 {
		t.Fatalf("ownership kept: %#v", ownership)
	}
}

func TestCastLeavesPreexistingUnownedEntryAlone(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	command := filepath.Join(dir, "bin/run.sh") + " --strict"
	user := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"` + command + `","timeout":15}]}]}}`
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte(user), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes"); code != 0 || !strings.Contains(out, "did not create") {
		t.Fatalf("cast code=%d out=%s", code, out)
	}
	if ownership, _ := configuredOwnership(paths); len(ownership.Hooks) != 0 {
		t.Fatalf("adopted user's entry: %#v", ownership)
	}
	if code, _ := runCLI(t, paths, true, "", "banish", "hook:guard"); code != 0 || len(preToolUse(t, paths)) != 1 {
		t.Fatal("banish removed a user entry it never owned")
	}
}

func TestInvalidSettingsAreNeverOverwritten(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := runCLI(t, paths, true, "", "cast", "hook:guard", "--yes")
	if code == 0 || !strings.Contains(out, "not a JSON object") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	raw, _ := os.ReadFile(paths.ClaudeSettingsPath())
	if string(raw) != "{not json" {
		t.Fatalf("settings modified: %s", raw)
	}
	if ownership, _ := configuredOwnership(paths); len(ownership.Hooks) != 0 {
		t.Fatal("ownership recorded for failed activation")
	}
}

func TestHoneRepairsMovedHookFolderPathsAndSkipsEditedEntries(t *testing.T) {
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

	changes, err := Hone(paths, true)
	if err != nil || !hasChange(changes, "fixed", "guard") {
		t.Fatalf("dry-run changes=%v err=%v", changes, err)
	}
	if !strings.Contains(canonicalJSON(preToolUse(t, paths)), dir) {
		t.Fatal("dry run wrote settings")
	}

	if changes, err = Hone(paths, false); err != nil || !hasChange(changes, "fixed", "guard") {
		t.Fatalf("hone changes=%v err=%v", changes, err)
	}
	got := canonicalJSON(preToolUse(t, paths))
	if !strings.Contains(got, filepath.Join(moved, "bin/run.sh")+" --strict") || strings.Contains(got, dir+"/") {
		t.Fatalf("entry not repaired: %s", got)
	}
	ownership, _ := configuredOwnership(paths)
	if len(ownership.Hooks) != 1 || !strings.HasPrefix(ownership.Hooks[0].Command, moved) {
		t.Fatalf("ownership = %#v", ownership.Hooks)
	}
	if changes, err = Hone(paths, false); err != nil || hasChange(changes, "fixed", "guard") {
		t.Fatalf("second hone changes=%v err=%v", changes, err)
	}

	// Move again after the user edits the entry: it is released, not rewritten.
	settings := readSettings(t, paths)
	group := preToolUse(t, paths)[0].(map[string]any)
	group["hooks"].([]any)[0].(map[string]any)["timeout"] = 1.0
	settings["hooks"].(map[string]any)["PreToolUse"] = []any{group}
	body, _ := json.Marshal(settings)
	if err := os.WriteFile(paths.ClaudeSettingsPath(), body, 0o600); err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(paths.Repo, "hooks", "again", "guard")
	if err := os.MkdirAll(filepath.Dir(again), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, again); err != nil {
		t.Fatal(err)
	}
	if changes, err = Hone(paths, false); err != nil || !hasChange(changes, "released", "guard") {
		t.Fatalf("edited changes=%v err=%v", changes, err)
	}
	if !strings.Contains(canonicalJSON(preToolUse(t, paths)), moved) {
		t.Fatal("edited entry was rewritten")
	}
}

func hasChange(changes []Change, action, name string) bool {
	for _, change := range changes {
		if change.Action == action && change.Name == name {
			return true
		}
	}
	return false
}

func TestActivationOwnershipFailureRestoresSettings(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	original := `{"a":1}`
	if err := os.WriteFile(paths.ClaudeSettingsPath(), []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	hook, _ := catalog.Find("hook:guard")
	// A directory where ownership.json must go makes the ownership write fail.
	if err := os.MkdirAll(paths.OwnershipFile(), 0o755); err != nil {
		t.Fatal(err)
	}
	if result := ActivateHook(paths, *hook); result.Status != ActivationFailed {
		t.Fatalf("result = %#v", result)
	}
	if raw, _ := os.ReadFile(paths.ClaudeSettingsPath()); string(raw) != original {
		t.Fatalf("settings not restored: %s", raw)
	}
}

func TestQuotedHookPathOwnershipAndHoneUseSameForm(t *testing.T) {
	paths, dir := activationFixture(t, guardFrontmatter)
	oddRepo := filepath.Join(filepath.Dir(paths.Repo), "it's a;b&c$(x)")
	if err := os.Rename(paths.Repo, oddRepo); err != nil {
		t.Fatal(err)
	}
	paths.Repo = oddRepo
	odd := filepath.Join(oddRepo, "hooks", filepath.Base(dir))
	quoted := `'` + filepath.ToSlash(filepath.Join(odd, "bin", "run.sh")) + `'`
	quoted = strings.ReplaceAll(quoted, "it's", `it'\''s`)
	want := quoted + " --strict"

	if code, out := runCLI(t, paths, false, "yes\n", "cast", "hook:guard"); code != 0 || !strings.Contains(out, "activated") {
		t.Fatalf("cast code=%d out=%s", code, out)
	}
	groups := preToolUse(t, paths)
	got := groups[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"]
	if got != want {
		t.Fatalf("settings command=%v want %q", got, want)
	}
	ownership, _ := configuredOwnership(paths)
	if len(ownership.Hooks) != 1 || ownership.Hooks[0].Command != want {
		t.Fatalf("ownership=%#v want %q", ownership.Hooks, want)
	}
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	var skill Skill
	for _, candidate := range catalog.Skills {
		if candidate.Kind == HookKind && candidate.Name == "guard" {
			skill = candidate
		}
	}
	if !HookRegistered(paths, skill) {
		t.Fatal("quoted entry not recognised as registered")
	}
	// Hone sees the same quoted form: nothing to fix.
	if changes, err := Hone(paths, false); err != nil || hasChange(changes, "fixed", "guard") {
		t.Fatalf("hone changes=%v err=%v", changes, err)
	}
	if code, out := runCLI(t, paths, false, "", "banish", "hook:guard"); code != 0 {
		t.Fatalf("banish code=%d out=%s", code, out)
	}
	if len(preToolUse(t, paths)) != 0 {
		t.Fatalf("owned quoted entry not removed: %s", canonicalJSON(preToolUse(t, paths)))
	}
}

func TestActivateHookRefusesWhenFolderHashIsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission bits do not stop root")
	}
	paths, dir := activationFixture(t, guardFrontmatter)
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	hook, _ := catalog.Find("hook:guard")
	secret := filepath.Join(dir, "unreadable.txt")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secret, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o600) })
	if HashHookFolder(dir) != "" {
		t.Fatal("expected empty hash for unreadable file")
	}
	result := ActivateHook(paths, *hook)
	if result.Status != ActivationFailed {
		t.Fatalf("result = %#v", result)
	}
	if _, err := os.Stat(paths.ClaudeSettingsPath()); err == nil {
		t.Fatal("settings.json written despite unreadable hook folder")
	}
	if ownership, _ := configuredOwnership(paths); len(ownership.Hooks) != 0 {
		t.Fatalf("empty-hash record stored: %#v", ownership.Hooks)
	}
}

func TestHookRegisteredRecognisesLegacyUnquotedCommand(t *testing.T) {
	paths, _ := activationFixture(t, guardFrontmatter)
	oddRepo := filepath.Join(filepath.Dir(paths.Repo), "has space")
	if err := os.Rename(paths.Repo, oddRepo); err != nil {
		t.Fatal(err)
	}
	paths.Repo = oddRepo
	catalog, err := LoadCatalog(paths)
	if err != nil {
		t.Fatal(err)
	}
	hook, _ := catalog.Find("hook:guard")
	legacy := hook.legacyResolvedCommand()
	if legacy == hook.ResolvedCommand() || strings.HasPrefix(legacy, "'") {
		t.Fatalf("legacy=%q current=%q", legacy, hook.ResolvedCommand())
	}
	want, _ := HookActivation(paths, *hook)
	settings := map[string]any{"hooks": map[string]any{want.Event: []any{groupJSON(want, legacy)}}}
	body, _ := json.Marshal(settings)
	if err := os.MkdirAll(paths.ClaudeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ClaudeSettingsPath(), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if !HookRegistered(paths, *hook) {
		t.Fatal("legacy unquoted entry not recognised as registered")
	}
	other := filepath.Join(oddRepo, "other")
	_ = other
	settings = map[string]any{"hooks": map[string]any{want.Event: []any{groupJSON(want, "/somewhere/else.sh")}}}
	body, _ = json.Marshal(settings)
	if err := os.WriteFile(paths.ClaudeSettingsPath(), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if HookRegistered(paths, *hook) {
		t.Fatal("unrelated command reported as registered")
	}
}
