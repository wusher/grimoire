package grimoire

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// autofetchInterval is the least time between automatic fetches of one repository.
const autofetchInterval = 24 * time.Hour

// autofetchTimeout bounds the TOTAL time automatic fetches may delay index or
// toc. Stale repositories are fetched in parallel under this one deadline, so
// many unresponsive remotes cost at most this long, not this long each.
var autofetchTimeout = 2 * time.Second

// UpstreamState is the cached view of a repository's upstream. Computing it
// never touches the network: it reads local refs and the FETCH_HEAD mtime.
type UpstreamState struct {
	Repo        string
	HasUpstream bool
	Behind      int
	Fetched     time.Time // zero when the repository was never fetched
}

// UpstreamStatus reads the cached behind count and fetch age. Any failure
// (not a repository, no upstream, missing ref) yields HasUpstream=false.
func UpstreamStatus(repository string) UpstreamState {
	state := UpstreamState{Repo: repository}
	if info, err := os.Stat(repository); err != nil || !info.IsDir() {
		return state
	}
	if _, err := gitOutput(repository, "rev-parse", "--abbrev-ref", "@{u}"); err != nil {
		return state
	}
	count, err := gitOutput(repository, "rev-list", "--count", "HEAD..@{u}")
	if err != nil {
		return state
	}
	behind, err := strconv.Atoi(count)
	if err != nil || behind < 0 {
		return state
	}
	state.HasUpstream = true
	state.Behind = behind
	state.Fetched = fetchTime(repository)
	return state
}

// fetchTime returns the FETCH_HEAD mtime, or the zero time when absent.
func fetchTime(repository string) time.Time {
	path, err := gitOutput(repository, "rev-parse", "--git-path", "FETCH_HEAD")
	if err != nil || path == "" {
		return time.Time{}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(repository, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// Text renders "3 behind · fetched 2d ago"; empty when there is no upstream.
func (s UpstreamState) Text(now time.Time) string {
	if !s.HasUpstream {
		return ""
	}
	behind := "up to date"
	if s.Behind > 0 {
		behind = fmt.Sprintf("%d behind", s.Behind)
	}
	if s.Fetched.IsZero() {
		return behind + " · never fetched"
	}
	return behind + " · fetched " + fetchAge(now.Sub(s.Fetched))
}

func fetchAge(age time.Duration) string {
	switch {
	case age < time.Minute:
		return "just now"
	case age < time.Hour:
		return fmt.Sprintf("%dm ago", int(age/time.Minute))
	case age < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(age/time.Hour))
	default:
		return fmt.Sprintf("%dd ago", int(age/(24*time.Hour)))
	}
}

// autofetchDue reports whether a repository may be fetched automatically now.
func autofetchDue(state UpstreamState, now time.Time) bool {
	return state.HasUpstream && (state.Fetched.IsZero() || now.Sub(state.Fetched) >= autofetchInterval)
}

// maybeAutofetch fetches stale repositories when the autofetch option is on.
// It is the only network path outside an explicit refresh, and it does
// nothing unless enabled. Failures are ignored; the cached state is shown.
func (c *CLI) maybeAutofetch(repositories []string) {
	if !c.Config.Autofetch {
		return
	}
	now := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), autofetchTimeout)
	defer cancel()
	var wg sync.WaitGroup
	for _, repository := range repositories {
		state := UpstreamStatus(repository)
		if !autofetchDue(state, now) {
			continue
		}
		wg.Add(1)
		go func(repository string, state UpstreamState) {
			defer wg.Done()
			command := exec.CommandContext(ctx, "git", "-C", repository, "fetch", "--quiet")
			command.Env = autofetchEnv(os.Environ(), repository)
			command.WaitDelay = 500 * time.Millisecond
			if command.Run() != nil {
				restoreFetchTime(repository, state.Fetched)
			}
		}(repository, state)
	}
	wg.Wait()
}

// autofetchEnv returns env with every credential prompt switched off, so a
// background fetch fails instead of waiting for a person. GIT_TERMINAL_PROMPT
// only covers git's own prompts; ssh asks for host keys and passwords itself,
// so ssh runs in BatchMode unless the user chose their own ssh command through
// GIT_SSH_COMMAND, GIT_SSH or core.sshCommand, which is kept as is. GIT_SSH
// matters because git prefers GIT_SSH_COMMAND over it, so injecting the default
// would silently replace a user's ssh program (for example plink on Windows).
func autofetchEnv(env []string, repository string) []string {
	userSSH := false
	for _, entry := range env {
		for _, key := range []string{"GIT_SSH_COMMAND=", "GIT_SSH="} {
			if strings.HasPrefix(entry, key) && len(entry) > len(key) {
				userSSH = true
			}
		}
	}
	if !userSSH {
		if out, err := gitOutput(repository, "config", "--get", "core.sshCommand"); err == nil && out != "" {
			userSSH = true
		}
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0", "SSH_ASKPASS=", "SSH_ASKPASS_REQUIRE=never")
	if !userSSH {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return env
}

// upstreamLines returns one "path\tstatus" pair per repository that has an upstream.
func (c *CLI) upstreamLines(repositories []string) [][2]string {
	c.maybeAutofetch(repositories)
	now := time.Now()
	lines := [][2]string{}
	for _, repository := range repositories {
		if text := UpstreamStatus(repository).Text(now); text != "" {
			lines = append(lines, [2]string{shortPath(repository, c.Paths.Home), text})
		}
	}
	return lines
}

func catalogRepositories(skills []Skill) []string {
	seen := map[string]bool{}
	list := []string{}
	for _, skill := range skills {
		if skill.Repository != "" && !seen[skill.Repository] {
			seen[skill.Repository] = true
			list = append(list, skill.Repository)
		}
	}
	sort.Strings(list)
	return list
}

// restoreFetchTime puts back the FETCH_HEAD mtime after a failed fetch, which
// git truncates, so a failure never looks like a fresh fetch.
func restoreFetchTime(repository string, when time.Time) {
	path, err := gitOutput(repository, "rev-parse", "--git-path", "FETCH_HEAD")
	if err != nil {
		return
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(repository, path)
	}
	if when.IsZero() {
		// There was no FETCH_HEAD before the fetch, so the one a failed fetch
		// left behind is empty and its fresh mtime would hide the repository
		// from autofetch for a day. Remove it.
		if info, err := os.Stat(path); err == nil && info.Size() == 0 {
			_ = os.Remove(path)
		}
		return
	}
	_ = os.Chtimes(path, when, when)
}
