package grimoire

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var upstreamSerial int

func upstreamCommits(t *testing.T, f updateFixture, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		upstreamSerial++
		name := "extra" + string(rune('a'+upstreamSerial%26)) + string(rune('a'+upstreamSerial/26))
		commitUpstream(t, f, name, func() { makeSkillIn(t, f.origin, "", name, "More") })
	}
}

func gitFetchIn(t *testing.T, dir string) {
	t.Helper()
	if out, err := exec.Command("git", "-C", dir, "fetch", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("fetch: %v %s", err, out)
	}
}

func ageFetchHead(t *testing.T, dir string, age time.Duration) {
	t.Helper()
	path := filepath.Join(dir, ".git", "FETCH_HEAD")
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func runCLIWith(t *testing.T, paths Paths, config Config, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	cli := &CLI{In: strings.NewReader(""), Out: &out, Err: &out, Paths: paths, Config: config}
	if code := cli.Run(context.Background(), args); code != 0 {
		t.Fatalf("%v exit %d: %s", args, code, out.String())
	}
	return out.String()
}

func TestUpstreamStatusBehindCountAndFetchAge(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	if got := UpstreamStatus(f.clone).Text(time.Now()); got != "up to date · never fetched" {
		t.Fatalf("fresh clone = %q", got)
	}
	upstreamCommits(t, f, 3)
	gitFetchIn(t, f.clone)
	ageFetchHead(t, f.clone, 2*24*time.Hour+time.Hour)
	if got := UpstreamStatus(f.clone).Text(time.Now()); got != "3 behind · fetched 2d ago" {
		t.Fatalf("status = %q", got)
	}
	for _, args := range [][]string{{"index"}, {"toc"}} {
		if out := runCLIWith(t, paths, Config{Boring: true}, args...); !strings.Contains(out, "3 behind · fetched 2d ago") {
			t.Fatalf("%v output missing status:\n%s", args, out)
		}
	}
}

func TestPlainIndexAndTocDoNotFetch(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	upstreamCommits(t, f, 1)
	gitFetchIn(t, f.clone)
	ageFetchHead(t, f.clone, 5*24*time.Hour)
	stamp := func() time.Time { return fetchTime(f.clone) }
	before := stamp()
	upstreamCommits(t, f, 2) // new upstream commits the clone has not fetched
	for _, args := range [][]string{{"index"}, {"toc"}} {
		out := runCLIWith(t, paths, Config{Boring: true}, args...)
		if !strings.Contains(out, "1 behind · fetched 5d ago") {
			t.Fatalf("%v hit the network or misreported:\n%s", args, out)
		}
	}
	if !stamp().Equal(before) {
		t.Fatal("FETCH_HEAD changed without autofetch")
	}
}

func TestAutofetchRunsOnlyWhenEnabledAndStale(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	gitFetchIn(t, f.clone)
	ageFetchHead(t, f.clone, 3*24*time.Hour)
	upstreamCommits(t, f, 2)
	on := Config{Boring: true, Autofetch: true}
	if out := runCLIWith(t, paths, on, "index"); !strings.Contains(out, "2 behind · fetched just now") {
		t.Fatalf("stale autofetch missing:\n%s", out)
	}
	// Fetched within a day: a further upstream commit must not be fetched.
	upstreamCommits(t, f, 1)
	if out := runCLIWith(t, paths, on, "toc"); !strings.Contains(out, "2 behind · fetched just now") {
		t.Fatalf("autofetch ran more than daily:\n%s", out)
	}
	ageFetchHead(t, f.clone, 25*time.Hour)
	if out := runCLIWith(t, paths, on, "toc"); !strings.Contains(out, "3 behind · fetched just now") {
		t.Fatalf("daily autofetch did not run after a day:\n%s", out)
	}
}

func TestAutofetchDefaultsOffAndConfigTogglesIt(t *testing.T) {
	paths := testPaths(t)
	if (Config{}).Autofetch {
		t.Fatal("autofetch must default off")
	}
	runCLIWith(t, paths, Config{Boring: true}, "config", "autofetch", "true")
	cfg, err := configuredOptions(paths)
	if err != nil || !cfg.Autofetch {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	runCLIWith(t, paths, Config{Boring: true}, "config", "autofetch", "false")
	if cfg, _ := configuredOptions(paths); cfg.Autofetch {
		t.Fatal("autofetch not turned off")
	}
}

func TestUpstreamStatusHandlesMissingRefsAndFetches(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	if got := UpstreamStatus(filepath.Join(paths.Home, "nowhere")).Text(time.Now()); got != "" {
		t.Fatalf("missing folder = %q", got)
	}
	plain := filepath.Join(paths.Home, "plain")
	initGit(t, plain)
	makeSkillIn(t, plain, "", "solo", "Solo")
	gitCommitAll(t, plain, "solo")
	if got := UpstreamStatus(plain).Text(time.Now()); got != "" {
		t.Fatalf("no upstream = %q", got)
	}
	// Remote vanishes: cached count survives, autofetch fails quietly.
	gitFetchIn(t, f.clone)
	ageFetchHead(t, f.clone, 3*24*time.Hour)
	if err := os.RemoveAll(f.origin); err != nil {
		t.Fatal(err)
	}
	out := runCLIWith(t, paths, Config{Boring: true, Autofetch: true}, "index")
	if !strings.Contains(out, "up to date · fetched 3d ago") {
		t.Fatalf("failed autofetch should keep cached state:\n%s", out)
	}
	if got := fetchAge(30 * time.Second); got != "just now" {
		t.Fatal(got)
	}
	if got := fetchAge(5*time.Hour + time.Minute); got != "5h ago" {
		t.Fatal(got)
	}
	if got := fetchAge(7 * time.Minute); got != "7m ago" {
		t.Fatal(got)
	}
}

func envValue(env []string, key string) (string, bool) {
	value, found := "", false
	for _, entry := range env {
		if strings.HasPrefix(entry, key+"=") {
			value, found = strings.TrimPrefix(entry, key+"="), true
		}
	}
	return value, found
}

func TestAutofetchEnvDisablesPromptsAndKeepsUserSSH(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "repo")
	initGit(t, plain)

	env := autofetchEnv([]string{"PATH=/bin", "SSH_ASKPASS=/usr/bin/askpass"}, plain)
	if v, _ := envValue(env, "GIT_SSH_COMMAND"); v != "ssh -o BatchMode=yes" {
		t.Fatalf("default GIT_SSH_COMMAND = %q", v)
	}
	if v, ok := envValue(env, "SSH_ASKPASS"); !ok || v != "" {
		t.Fatalf("SSH_ASKPASS = %q, %v", v, ok)
	}
	if v, _ := envValue(env, "GIT_TERMINAL_PROMPT"); v != "0" {
		t.Fatalf("GIT_TERMINAL_PROMPT = %q", v)
	}

	env = autofetchEnv([]string{"GIT_SSH_COMMAND=ssh -i /my/key"}, plain)
	if v, _ := envValue(env, "GIT_SSH_COMMAND"); v != "ssh -i /my/key" {
		t.Fatalf("user GIT_SSH_COMMAND replaced: %q", v)
	}

	env = autofetchEnv([]string{"GIT_SSH=/opt/plink.exe"}, plain)
	if v, _ := envValue(env, "GIT_SSH"); v != "/opt/plink.exe" {
		t.Fatalf("user GIT_SSH replaced: %q", v)
	}
	if v, found := envValue(env, "GIT_SSH_COMMAND"); found {
		t.Fatalf("GIT_SSH_COMMAND injected over GIT_SSH: %q", v)
	}
	if v, _ := envValue(env, "GIT_TERMINAL_PROMPT"); v != "0" {
		t.Fatalf("GIT_TERMINAL_PROMPT = %q", v)
	}

	for _, blank := range [][]string{{"GIT_SSH="}, {"GIT_SSH=", "GIT_SSH_COMMAND="}} {
		env = autofetchEnv(blank, plain)
		if v, _ := envValue(env, "GIT_SSH_COMMAND"); v != "ssh -o BatchMode=yes" {
			t.Fatalf("blank %v: GIT_SSH_COMMAND = %q", blank, v)
		}
	}

	env = autofetchEnv([]string{"GIT_SSH=/opt/plink.exe", "GIT_SSH_COMMAND=ssh -i /my/key"}, plain)
	if v, _ := envValue(env, "GIT_SSH_COMMAND"); v != "ssh -i /my/key" {
		t.Fatalf("GIT_SSH_COMMAND with GIT_SSH replaced: %q", v)
	}

	if out, err := exec.Command("git", "-C", plain, "config", "core.sshCommand", "ssh -F /my/config").CombinedOutput(); err != nil {
		t.Fatalf("config: %v %s", err, out)
	}
	env = autofetchEnv([]string{}, plain)
	if _, found := envValue(env, "GIT_SSH_COMMAND"); found {
		t.Fatal("core.sshCommand must not be overridden by the default")
	}
}

func TestAutofetchRunsSSHInBatchMode(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	gitFetchIn(t, f.clone)
	ageFetchHead(t, f.clone, 3*24*time.Hour)
	if out, err := exec.Command("git", "-C", f.clone, "remote", "set-url", "origin", "ssh://git@example.invalid/x.git").CombinedOutput(); err != nil {
		t.Fatalf("set-url: %v %s", err, out)
	}
	log := filepath.Join(t.TempDir(), "ssh.log")
	script := filepath.Join(t.TempDir(), "fakessh")
	body := "#!/bin/sh\necho \"args=$*\" >> '" + log + "'\nexit 255\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	// The default command is "ssh -o BatchMode=yes"; put a fake ssh first on PATH.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_SSH_COMMAND", "")
	if err := os.Unsetenv("GIT_SSH_COMMAND"); err != nil {
		t.Fatal(err)
	}
	runCLIWith(t, paths, Config{Boring: true, Autofetch: true}, "index")
	data, _ := os.ReadFile(log)
	if !strings.Contains(string(data), "-o BatchMode=yes") {
		t.Fatalf("default ssh was not run in BatchMode: %q", data)
	}

	// An explicit user command is kept and BatchMode is not forced on it.
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	ageFetchHead(t, f.clone, 3*24*time.Hour)
	t.Setenv("GIT_SSH_COMMAND", script)
	runCLIWith(t, paths, Config{Boring: true, Autofetch: true}, "index")
	data, _ = os.ReadFile(log)
	if len(data) == 0 || strings.Contains(string(data), "BatchMode") {
		t.Fatalf("user GIT_SSH_COMMAND not used as is: %q", data)
	}
}

func TestFailedAutofetchWithoutFetchHeadStaysDue(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	head := filepath.Join(f.clone, ".git", "FETCH_HEAD")
	if err := os.Remove(head); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.RemoveAll(f.origin); err != nil {
		t.Fatal(err)
	}
	runCLIWith(t, paths, Config{Boring: true, Autofetch: true}, "index")
	if state := UpstreamStatus(f.clone); !state.Fetched.IsZero() || !autofetchDue(state, time.Now()) {
		t.Fatalf("failed fetch left false freshness: fetched=%v", state.Fetched)
	}
	if _, err := os.Stat(head); err == nil {
		t.Fatal("empty FETCH_HEAD left behind by failed fetch")
	}
}

func TestAutofetchTotalBoundAcrossStaleUnresponsiveRemotes(t *testing.T) {
	paths := testPaths(t)
	paths.Repo = ""
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\ncase \"$3\" in fetch) exec sleep 30;; esac\nexec "+realGit(t)+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var repos []string
	for _, name := range []string{"a", "b", "c", "d"} {
		f := newUpdateRepo(t, paths, name)
		gitFetchIn(t, f.clone)
		ageFetchHead(t, f.clone, 3*24*time.Hour)
		repos = append(repos, f.clone)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	old := autofetchTimeout
	autofetchTimeout = 700 * time.Millisecond
	defer func() { autofetchTimeout = old }()
	cli := &CLI{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Paths: paths, Config: Config{Boring: true, Autofetch: true}}
	start := time.Now()
	cli.maybeAutofetch(repos)
	elapsed := time.Since(start)
	// Sequential would take 4 x 700ms = 2.8s; a total bound stays near one.
	if elapsed > 1800*time.Millisecond {
		t.Fatalf("autofetch took %v for 4 hung remotes; bound must be total, not per repo", elapsed)
	}
	// Failed fetches must keep the cached (stale) fetch time.
	for _, r := range repos {
		if age := time.Since(fetchTime(r)); age < 2*24*time.Hour {
			t.Fatalf("%s looked freshly fetched after failure (age %v)", r, age)
		}
	}
}

func realGit(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
