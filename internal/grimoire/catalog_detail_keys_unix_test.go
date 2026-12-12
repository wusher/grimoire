//go:build linux

package grimoire

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

// Typing and arrow keys in the detail view must not change which resource
// is displayed; only escape or enter leaves it.
func TestCatalogDetailViewIgnoresTypingAndArrows(t *testing.T) {
	skills := []Skill{{Name: "alpha", Dir: "/skills/alpha"}, {Name: "beta", Dir: "/skills/beta"}}
	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = terminal.Close() }()
	if err := pty.Setsize(terminal, &pty.Winsize{Cols: 100, Rows: 36}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	drained := make(chan struct{})
	go func() {
		_, _ = io.Copy(&out, master)
		close(drained)
	}()
	// down selects beta, enter opens detail, then typing and arrows, then ctrl-C.
	go func() {
		time.Sleep(300 * time.Millisecond) // let Browse enter raw mode
		_, _ = master.WriteString("\x1b[B\r")
		time.Sleep(200 * time.Millisecond)
		_, _ = master.WriteString("a\x1b[A\x1b[B\x1b[A")
		time.Sleep(300 * time.Millisecond)
		_, _ = master.WriteString("\x03")
	}()
	if err := (CatalogBrowser{In: terminal, Out: terminal, Theme: Theme{columns: 100}, Familiar: "global"}).Browse(skills); err != nil {
		t.Fatal(err)
	}
	_ = terminal.Close()
	<-drained
	text := out.String()
	start := strings.Index(text, "where beta")
	if start < 0 {
		t.Fatalf("detail view for beta never drawn: %q", text)
	}
	after := text[start:]
	if strings.Contains(after, "where alpha") || strings.Contains(after, "source /skills/alpha") {
		t.Fatalf("detail view changed resource after typing/arrows: %q", after)
	}
	// Four keys after opening detail: each redraws, so beta's detail repeats.
	if got := strings.Count(after, "where beta"); got < 2 {
		t.Fatalf("detail view not redrawn after keys (count %d)", got)
	}
}
