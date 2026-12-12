package grimoire

import (
	"os"
	"strings"
	"testing"
)

func TestReadHookSpecRejectsEveryControlCharacterInEveryField(t *testing.T) {
	base := map[string]string{"event": "PreToolUse", "matcher": "Bash", "command": "bin/run.sh"}
	for _, field := range []string{"event", "matcher", "command"} {
		for c := 0; c < 0x20; c++ {
			if c == '\n' { // a newline ends the line; it cannot sit inside a value
				continue
			}
			checkControl(t, base, field, string(rune(c)))
		}
		checkControl(t, base, field, "\x7f")
		checkControl(t, base, field, "\x1b[2J")
		for _, r := range []rune{0x80, 0x9b, 0x9f, 0x202e, 0x2066, 0x2069, 0x200b, 0x200e, 0xfeff} {
			checkControl(t, base, field, string(r))
		}
	}
}

func checkControl(t *testing.T, base map[string]string, field, ctl string) {
	t.Helper()
	body := "---\n"
	for _, key := range []string{"event", "matcher", "command"} {
		value := base[key]
		if key == field {
			value = value[:1] + ctl + value[1:]
		}
		body += key + ": " + value + "\n"
	}
	spec := readSpec(t, body+"---\n")
	if !strings.Contains(spec.Problem, field+" contains a control character") {
		t.Fatalf("%s %q: problem=%q", field, ctl, spec.Problem)
	}
}

func TestReadHookSpecStorageOnlyRuleWithoutClosingStaysBindable(t *testing.T) {
	spec := readSpec(t, "---\n\nJust a horizontal rule and prose.\n")
	if spec.Declared || spec.Problem != "" {
		t.Fatalf("spec=%#v", spec)
	}
	spec = readSpec(t, "---\nevent: Stop\ncommand: bin/x\n")
	if !spec.Declared || !strings.Contains(spec.Problem, "not closed") {
		t.Fatalf("true malformed frontmatter must stay invalid: %#v", spec)
	}
}

func TestReviewHooksOwnershipReadErrorIsReported(t *testing.T) {
	paths, _, _ := reviewFixture(t)
	if err := os.WriteFile(paths.OwnershipFile(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	cli := &CLI{Paths: paths}
	result := RefreshResult{Repo: paths.Repo, Status: Pulled}
	cli.reviewHooks(&result)
	if len(result.Changes) != 1 || result.Changes[0].Action != "hook review failed" ||
		!strings.Contains(result.Changes[0].Message, "could not read hook ownership") {
		t.Fatalf("silent fail-open: %#v", result.Changes)
	}
}
