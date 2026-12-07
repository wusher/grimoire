package grimoire

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeHookMarker(t *testing.T, repository, name, body string) string {
	t.Helper()
	dir := makeHookIn(t, repository, "", name, "d")
	if err := os.WriteFile(filepath.Join(dir, "HOOK.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func readSpec(t *testing.T, body string) HookSpec {
	t.Helper()
	path := filepath.Join(t.TempDir(), "HOOK.md")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return ReadHookSpec(path)
}

func TestReadHookSpecValid(t *testing.T) {
	spec := readSpec(t, "---\nname: guard\ndescription: x\nevent: PreToolUse\nmatcher: \"Bash|Edit\"\ncommand: ./run.sh --strict\ntimeout: 30\nfamiliars:\n  - claude\n  - Codex\n---\nbody\n")
	if spec.Problem != "" || !spec.Declared || spec.Event != "PreToolUse" || spec.Matcher != "Bash|Edit" ||
		spec.Command != "./run.sh --strict" || spec.Timeout != 30 || strings.Join(spec.Familiars, ",") != "claude,codex" {
		t.Fatalf("spec=%#v", spec)
	}
	inline := readSpec(t, "---\nevent: Stop\ncommand: bin/x\nfamiliars: [claude, 'opencode']\n---\n")
	if inline.Problem != "" || strings.Join(inline.Familiars, ",") != "claude,opencode" {
		t.Fatalf("inline=%#v", inline)
	}
}

func TestReadHookSpecStorageOnly(t *testing.T) {
	for _, body := range []string{"", "no frontmatter\n", "---\nname: a\ndescription: b\n---\n"} {
		if spec := readSpec(t, body); spec.Declared || spec.Problem != "" {
			t.Fatalf("body %q spec=%#v", body, spec)
		}
	}
	if spec := ReadHookSpec(filepath.Join(t.TempDir(), "missing")); spec.Declared {
		t.Fatalf("missing=%#v", spec)
	}
}

func TestReadHookSpecInvalid(t *testing.T) {
	cases := map[string]string{
		"---\nevent: Stop\n---\n":                               "command is required",
		"---\ncommand: run.sh\n---\n":                           "event is required",
		"---\nmatcher: Bash\n---\n":                             "event is required",
		"---\nevent: Stop\ncommand: /bin/sh\n---\n":             "not absolute",
		"---\nevent: Stop\ncommand: ~/x\n---\n":                 "not absolute",
		"---\nevent: Stop\ncommand: ../x\n---\n":                "inside the hook folder",
		"---\nevent: Stop\ncommand: a/../../x\n---\n":           "inside the hook folder",
		"---\nevent: Stop\ncommand: x\ntimeout: 0\n---\n":       "positive",
		"---\nevent: Stop\ncommand: x\ntimeout: soon\n---\n":    "positive",
		"---\nevent: Stop\ncommand: x\nfamiliars: [vim]\n---\n": "unknown familiar",
		"---\nevent: Stop\ncommand: x\nfamiliars: []\n---\n":    "at least one",
		"---\nevent: Stop\nevent: Stop\ncommand: x\n---\n":      "duplicate",
		"---\nevent: Stop\ncommand: x\n":                        "not closed",
		"---\nevent: Stop Start\ncommand: x\n---\n":             "single event",
	}
	for body, want := range cases {
		spec := readSpec(t, body)
		if !spec.Declared || !strings.Contains(spec.Problem, want) {
			t.Fatalf("body %q want %q spec=%#v", body, want, spec)
		}
	}
}

func TestHookResolvedCommandAndSummary(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hooks", "guard")
	spec := HookSpec{Declared: true, Event: "PreToolUse", Command: "scripts/run.sh --x", Timeout: 5, Matcher: "Bash", Familiars: []string{"claude"}}
	hook := Skill{Kind: HookKind, Dir: dir, Name: "guard", Hook: &spec}
	if got, want := hook.ResolvedCommand(), filepath.Join(dir, "scripts", "run.sh")+" --x"; got != want {
		t.Fatalf("resolved=%q want %q", got, want)
	}
	if got := hook.HookSummary(); !strings.Contains(got, "event PreToolUse") || !strings.Contains(got, "matcher Bash") || !strings.Contains(got, "5s") || !strings.Contains(got, "familiars claude") {
		t.Fatalf("summary=%q", got)
	}
	bare := Skill{Kind: HookKind, Dir: dir, Hook: &HookSpec{Declared: true, Event: "Stop", Command: "run"}}
	if bare.ResolvedCommand() != filepath.Join(dir, "run") {
		t.Fatalf("bare=%q", bare.ResolvedCommand())
	}
	storage := Skill{Kind: HookKind, Dir: dir, Hook: &HookSpec{}}
	if !strings.Contains(storage.HookSummary(), "storage only") || storage.ResolvedCommand() != "" {
		t.Fatalf("storage=%q", storage.HookSummary())
	}
	bad := Skill{Kind: HookKind, Hook: &HookSpec{Declared: true, Problem: "boom"}}
	if !strings.Contains(bad.HookSummary(), "invalid HOOK.md: boom") || bad.ResolvedCommand() != "" {
		t.Fatalf("bad=%q", bad.HookSummary())
	}
	if (Skill{}).HookSummary() != "" || (Skill{}).HookProblem() != "" || (Skill{}).HookWarnings() != nil {
		t.Fatal("skills must have no hook metadata")
	}
}

func TestHookUnknownEventWarnsPerFamiliar(t *testing.T) {
	known := Skill{Kind: HookKind, Name: "a", Hook: &HookSpec{Declared: true, Event: "PostToolUseFailure", Command: "x"}}
	if w := known.HookWarnings(); len(w) != 0 {
		t.Fatalf("known event warned: %v", w)
	}
	unknown := Skill{Kind: HookKind, Name: "a", Hook: &HookSpec{Declared: true, Event: "Nonsense", Command: "x"}}
	if w := unknown.HookWarnings(); len(w) != 1 || !strings.Contains(w[0], "not a known claude event") {
		t.Fatalf("warnings=%v", w)
	}
	scoped := Skill{Kind: HookKind, Name: "a", Hook: &HookSpec{Declared: true, Event: "Nonsense", Command: "x", Familiars: []string{"codex"}}}
	if w := scoped.HookWarnings(); len(w) != 0 {
		t.Fatalf("codex has no verified catalog: %v", w)
	}
}

func TestBindBlocksInvalidHookAndWarnsUnknownEvent(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	repository := filepath.Join(paths.Home, "repo")
	initGit(t, repository)

	badDir := writeHookMarker(t, repository, "bad", "---\nevent: Stop\ncommand: /abs\n---\n")
	bad := ReadHook(badDir, repository, paths.HooksHomes())
	if bad.HookProblem() == "" {
		t.Fatal("expected a problem on read")
	}
	// A stale Skill without parsed metadata must still be blocked.
	stale := Skill{Kind: HookKind, Dir: badDir, Name: "bad", Repository: repository, Group: "hooks"}
	for _, candidate := range []Skill{bad, stale} {
		result := BindSkills(paths, repository, []Skill{candidate})
		if result.OK() || !strings.Contains(result.Message, "invalid HOOK.md frontmatter") || !strings.Contains(result.Message, "absolute") {
			t.Fatalf("result=%#v", result)
		}
	}
	if _, err := os.Lstat(filepath.Join(paths.ConfigHome, "hooks", "bad")); err == nil {
		t.Fatal("blocked hook was linked")
	}

	warnDir := writeHookMarker(t, repository, "warn", "---\nevent: Bogus\ncommand: run.sh\n---\n")
	good := ReadHook(warnDir, repository, paths.HooksHomes())
	result := BindSkills(paths, repository, []Skill{good})
	if !result.OK() || len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "Bogus") {
		t.Fatalf("result=%#v", result)
	}
	storageDir := writeHookMarker(t, repository, "plain", "---\nname: plain\n---\n")
	if r := BindSkills(paths, repository, []Skill{ReadHook(storageDir, repository, paths.HooksHomes())}); !r.OK() || len(r.Warnings) != 0 {
		t.Fatalf("storage-only result=%#v", r)
	}
}

func TestHookPickerRowShowsEventAndCommand(t *testing.T) {
	spec := HookSpec{Declared: true, Event: "Stop", Command: "run.sh"}
	row := skillRow(Skill{Kind: HookKind, Name: "h", Description: "desc", Hook: &spec})
	if !strings.Contains(row.Description, "desc") || !strings.Contains(row.Description, "event Stop") || !strings.Contains(row.Description, "command run.sh") {
		t.Fatalf("row=%#v", row)
	}
	if row := skillRow(Skill{Kind: HookKind, Name: "h"}); !strings.Contains(row.Description, "storage only") {
		t.Fatalf("row=%#v", row)
	}
}

func TestShellQuotePathAndResolvedCommandQuoting(t *testing.T) {
	cases := map[string]string{
		"/safe/dir/run.sh":   "/safe/dir/run.sh",
		"C:/Users/a/run.sh":  "C:/Users/a/run.sh",
		"/with space/run.sh": "'/with space/run.sh'",
		"/a;b/run.sh":        "'/a;b/run.sh'",
		"/a&b/run.sh":        "'/a&b/run.sh'",
		"/a$(id)/run.sh":     "'/a$(id)/run.sh'",
		"/a`id`/run.sh":      "'/a`id`/run.sh'",
		"/it's/run.sh":       `'/it'\''s/run.sh'`,
		`/dq"/run.sh`:        `'/dq"/run.sh'`,
		"/glob*/run.sh":      "'/glob*/run.sh'",
		"":                   "''",
	}
	for in, want := range cases {
		if got := shellQuotePath(in); got != want {
			t.Errorf("shellQuotePath(%q)=%q want %q", in, got, want)
		}
	}
	// Only the script path is quoted; the argument string is preserved verbatim.
	dir := "/tmp/my hooks/it's;$(x)&"
	hook := Skill{Kind: HookKind, Dir: dir, Hook: &HookSpec{Declared: true, Event: "Stop", Command: `scripts\run.sh --a "b c" $HOME; echo 'x'`}}
	want := `'/tmp/my hooks/it'\''s;$(x)&/scripts/run.sh' --a "b c" $HOME; echo 'x'`
	if got := hook.ResolvedCommand(); got != want {
		t.Fatalf("resolved=%q want %q", got, want)
	}
}

func TestResolvedCommandRoundTripsThroughShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("no POSIX sh")
	}
	dir := filepath.Join(t.TempDir(), `we ird;&$(touch pwned)'"dir`)
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s|' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "bin", "run.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	hook := Skill{Kind: HookKind, Dir: dir, Hook: &HookSpec{Declared: true, Event: "Stop", Command: "bin/run.sh one 'two words'"}}
	cmd := exec.Command(sh, "-c", hook.ResolvedCommand())
	cmd.Dir = t.TempDir()
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "one|two words|" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	for _, d := range []string{cmd.Dir, dir, filepath.Dir(dir)} {
		if _, err := os.Stat(filepath.Join(d, "pwned")); err == nil {
			t.Fatalf("metacharacters executed: %s/pwned exists", d)
		}
	}
}

func TestHookCommandPathHandlesQuotedPathsWithSpaces(t *testing.T) {
	cases := []struct{ in, path, rest string }{
		{"run.sh --x", "run.sh", "--x"},
		{"run.sh", "run.sh", ""},
		{`'my dir/run.sh' --x y`, "my dir/run.sh", "--x y"},
		{`"my dir/run.sh"`, "my dir/run.sh", ""},
		{`'unterminated run.sh`, "'unterminated", "run.sh"},
		{`'a'b c`, "'a'b", "c"},
	}
	for _, tc := range cases {
		path, rest := hookCommandPath(tc.in)
		if path != tc.path || rest != tc.rest {
			t.Errorf("hookCommandPath(%q) = %q, %q; want %q, %q", tc.in, path, rest, tc.path, tc.rest)
		}
	}
	if err := validateHookCommand(`'../escape sh' x`); err == nil {
		t.Error("quoted escaping path accepted")
	}
	if err := validateHookCommand(`'/abs path/x.sh'`); err == nil {
		t.Error("quoted absolute path accepted")
	}
	if err := validateHookCommand(`'my dir/run.sh' --x`); err != nil {
		t.Errorf("quoted relative path rejected: %v", err)
	}
}
