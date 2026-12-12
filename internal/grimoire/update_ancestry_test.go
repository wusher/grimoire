//go:build !windows

package grimoire

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateCheckClassifiesLocalAndUpstreamHistory(t *testing.T) {
	commit := func(t *testing.T, dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		gitCommitAll(t, dir, name)
	}
	tests := []struct {
		name    string
		prepare func(t *testing.T, f updateFixture)
		status  RefreshStatus
		message string
	}{
		{"equal", func(t *testing.T, f updateFixture) {}, CurrentBranch, "already up to date"},
		{"local ahead", func(t *testing.T, f updateFixture) { commit(t, f.clone, "local") }, CurrentBranch, "already up to date"},
		{"behind", func(t *testing.T, f updateFixture) { f.change(t, "one", "next") }, Pulled, "would update"},
		{"diverged", func(t *testing.T, f updateFixture) {
			commit(t, f.clone, "local")
			f.change(t, "one", "next")
		}, RefreshFailed, "not fast-forward"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			paths := testPaths(t)
			paths.Repo = ""
			f := newUpdateRepo(t, paths, "one")
			test.prepare(t, f)
			head := repositoryRevision(f.clone)
			result := checkRepository(paths, BoundRepository{Path: f.clone, Skills: []string{"one-skill"}, Hooks: []string{"hooks/one-hook"}})
			if result.Status != test.status || !strings.Contains(result.Message, test.message) {
				t.Fatalf("result = %#v; want %s containing %q", result, test.status, test.message)
			}
			if repositoryRevision(f.clone) != head {
				t.Fatal("check moved HEAD")
			}
			if dirty, _ := worktreeChanges(f.clone); dirty != "" {
				t.Fatalf("check dirtied worktree: %s", dirty)
			}
		})
	}
}

// TestUpdateCheckReportsGitErrorsThatAreNotDivergence makes merge-base fail
// with each exit status: only 1 means diverged; others must surface.
func TestUpdateCheckReportsGitErrorsThatAreNotDivergence(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available")
	}
	for _, test := range []struct {
		code    string
		message string
	}{
		{"1", "not fast-forward"},
		{"128", "cannot compare with upstream"},
		{"2", "cannot compare with upstream"},
	} {
		t.Run("exit "+test.code, func(t *testing.T) {
			paths := testPaths(t)
			paths.Repo = ""
			f := newUpdateRepo(t, paths, "one")
			f.change(t, "one", "next")
			bin := t.TempDir()
			script := "#!/bin/sh\ncase \"$*\" in *merge-base*) echo fatal: boom >&2; exit " + test.code + " ;; esac\nexec " + real + " \"$@\"\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			head := repositoryRevision(f.clone)
			result := checkRepository(paths, BoundRepository{Path: f.clone, Skills: []string{"one-skill"}})
			if result.Status != RefreshFailed || !strings.Contains(result.Message, test.message) {
				t.Fatalf("result = %#v; want failed containing %q", result, test.message)
			}
			if test.code != "1" && strings.Contains(result.Message, "not fast-forward") {
				t.Fatalf("git error reported as divergence: %s", result.Message)
			}
			if repositoryRevision(f.clone) != head {
				t.Fatal("check moved HEAD")
			}
		})
	}
}
