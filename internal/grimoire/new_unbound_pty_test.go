//go:build linux

package grimoire

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// offerStep is one input chunk: raw chunks go to the picker, cooked chunks
// answer a yes/no question.
type offerStep struct {
	raw  bool
	data string
}

func waitCanonical(terminal *os.File, want bool) bool {
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		state, err := unix.IoctlGetTermios(int(terminal.Fd()), unix.TCGETS)
		if err == nil && (state.Lflag&unix.ICANON != 0) == want {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// withOfferTerminal feeds each step only once the terminal is in the matching
// mode, so a typed answer is never read as a picker key or the reverse.
func withOfferTerminal(t *testing.T, steps []offerStep, run func(*os.File)) {
	t.Helper()
	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := pty.Setsize(terminal, &pty.Winsize{Cols: 100, Rows: 36}); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, master) }()
	go func() {
		for _, step := range steps {
			if step.raw && !waitCanonical(terminal, false) {
				return
			}
			if !step.raw {
				time.Sleep(100 * time.Millisecond)
				if !waitCanonical(terminal, true) {
					return
				}
			}
			for index := range len(step.data) {
				_, _ = master.Write([]byte{step.data[index]})
				time.Sleep(5 * time.Millisecond)
			}
		}
	}()
	done := make(chan struct{})
	go func() { defer close(done); run(terminal) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("terminal interaction timed out")
	}
	_ = terminal.Close()
	_ = master.Close()
}

func offerFixture(t *testing.T) (Paths, updateFixture) {
	paths := testPaths(t)
	paths.Repo = ""
	f := newUpdateRepo(t, paths, "one")
	commitUpstream(t, f, "swap", func() {
		makeSkillIn(t, f.origin, "", "extra", "More")
		if err := os.RemoveAll(filepath.Join(f.origin, "one-skill")); err != nil {
			t.Fatal(err)
		}
	})
	return paths, f
}

func TestOfferBindsOnlyWhatTheUserPicks(t *testing.T) {
	paths, f := offerFixture(t)
	withOfferTerminal(t, []offerStep{{data: "y\n"}, {raw: true, data: " \r"}, {raw: true, data: "\r"}, {data: "n\n"}}, func(terminal *os.File) {
		cli := &CLI{In: terminal, Out: terminal, Err: terminal, Paths: paths}
		if code := cli.Run(t.Context(), []string{"update"}); code != 0 {
			t.Fatalf("code=%d", code)
		}
	})
	got := boundSelections(t, paths)
	if !equalStrings(got.Skills, []string{"extra", "one-skill"}) {
		t.Fatalf("picked skill not bound, removed one must stay bound (declined unbind): %#v", got)
	}
	_ = f
}

func TestOfferUnbindsRemovedOnlyAfterYesAndPick(t *testing.T) {
	paths, _ := offerFixture(t)
	withOfferTerminal(t, []offerStep{{data: "n\n"}, {data: "y\n"}, {raw: true, data: " \r"}, {raw: true, data: "\r"}}, func(terminal *os.File) {
		cli := &CLI{In: terminal, Out: terminal, Err: terminal, Paths: paths}
		if code := cli.Run(t.Context(), []string{"update"}); code != 0 {
			t.Fatalf("code=%d", code)
		}
	})
	got := boundSelections(t, paths)
	if len(got.Skills) != 0 {
		t.Fatalf("removed skill not unbound: %#v", got)
	}
	if len(got.Hooks) != 1 {
		t.Fatalf("hook must stay: %#v", got)
	}
}

func TestOfferDefaultsToNo(t *testing.T) {
	paths, _ := offerFixture(t)
	withOfferTerminal(t, []offerStep{{data: "\n"}, {data: "\n"}}, func(terminal *os.File) {
		cli := &CLI{In: terminal, Out: terminal, Err: terminal, Paths: paths}
		if code := cli.Run(t.Context(), []string{"update"}); code != 0 {
			t.Fatalf("code=%d", code)
		}
	})
	if got := boundSelections(t, paths); !equalStrings(got.Skills, []string{"one-skill"}) {
		t.Fatalf("default answer changed bindings: %#v", got)
	}
}
