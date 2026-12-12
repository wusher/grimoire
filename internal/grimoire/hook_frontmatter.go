package grimoire

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// HookSpec is the optional HOOK.md frontmatter contract. Grimoire only parses
// and displays it; it never registers or runs a hook.
//
// A HOOK.md without any of event, matcher, command, timeout or familiars is
// storage-only (Declared is false). Declaring any of them makes event and
// command required; a violation is recorded in Problem and blocks binding.
type HookSpec struct {
	Declared  bool
	Event     string
	Matcher   string
	Command   string
	Timeout   int // seconds; 0 means unspecified
	Familiars []string
	Problem   string
}

// claudeHookEvents are the hook event names documented at
// https://code.claude.com/docs/en/hooks (verified 2026-12-01).
var claudeHookEvents = map[string]bool{
	"SessionStart": true, "Setup": true, "InstructionsLoaded": true,
	"UserPromptSubmit": true, "UserPromptExpansion": true, "PreSkillShellCommand": true,
	"MessageDisplay": true, "PreToolUse": true, "PermissionRequest": true,
	"PostToolUse": true, "PostToolUseFailure": true, "PostToolBatch": true,
	"PermissionDenied": true, "Notification": true, "SubagentStart": true,
	"SubagentStop": true, "TaskCreated": true, "TaskCompleted": true,
	"Stop": true, "StopFailure": true, "TeammateIdle": true, "ConfigChange": true,
	"CwdChanged": true, "DirectoryAdded": true, "FileChanged": true,
	"WorktreeCreate": true, "WorktreeRemove": true, "PreCompact": true,
	"PostCompact": true, "PreModelSwitch": true, "PostModelSwitch": true,
	"Elicitation": true, "ElicitationResult": true, "SessionEnd": true,
}

// familiarHookEvents lists the known event catalog per familiar. A familiar
// without an entry has no verified catalog, so none of its events is flagged.
var familiarHookEvents = map[string]map[string]bool{"claude": claudeHookEvents}

func hookFrontmatterKeys() []string {
	return []string{"event", "matcher", "command", "timeout", "familiars"}
}

// ReadHookSpec parses the activation frontmatter of a HOOK.md.
func ReadHookSpec(path string) HookSpec {
	file, err := os.Open(path)
	if err != nil {
		return HookSpec{}
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	if !scanner.Scan() || strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff")) != "---" {
		return HookSpec{}
	}
	values := map[string]string{}
	lists := map[string][]string{}
	var listKey string
	closed := false
	var problem string
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), " \t\r")
		if strings.TrimSpace(line) == "---" {
			closed = true
			break
		}
		trimmed := strings.TrimSpace(line)
		if listKey != "" && strings.HasPrefix(trimmed, "-") && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "-")) {
			lists[listKey] = append(lists[listKey], unquote(strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))))
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		listKey = ""
		isActivation := false
		for _, name := range hookFrontmatterKeys() {
			if key == name {
				isActivation = true
			}
		}
		if !isActivation {
			continue
		}
		if _, dup := values[key]; dup && problem == "" {
			problem = fmt.Sprintf("duplicate frontmatter key %q", key)
		}
		value = strings.TrimSpace(value)
		values[key] = value
		if key == "familiars" && value == "" {
			listKey = key
		}
	}
	if !closed {
		// A file opening with a --- horizontal rule and no closing line that
		// declares no activation key is storage-only prose, not malformed.
		if len(values) == 0 {
			return HookSpec{}
		}
		return HookSpec{Declared: true, Problem: "frontmatter is not closed with a --- line"}
	}
	spec := HookSpec{}
	for _, name := range hookFrontmatterKeys() {
		if _, ok := values[name]; ok {
			spec.Declared = true
		}
	}
	if !spec.Declared {
		return spec
	}
	spec.Problem = problem
	fail := func(format string, args ...any) {
		if spec.Problem == "" {
			spec.Problem = fmt.Sprintf(format, args...)
		}
	}
	spec.Event = unquote(values["event"])
	spec.Matcher = unquote(values["matcher"])
	spec.Command = unquote(values["command"])
	for _, field := range []struct{ name, raw string }{{"event", values["event"]}, {"matcher", values["matcher"]}, {"command", values["command"]}} {
		if hasControlChar(field.raw) {
			fail("%s contains a control character (below 0x20 or 0x7f), which is not allowed", field.name)
		}
	}
	if spec.Event == "" {
		fail("event is required when hook frontmatter is declared")
	} else if strings.ContainsAny(spec.Event, " \t,") {
		fail("event %q must be a single event name", spec.Event)
	}
	if spec.Command == "" {
		fail("command is required when hook frontmatter is declared")
	} else if err := validateHookCommand(spec.Command); err != nil {
		fail("%v", err)
	}
	if raw, ok := values["timeout"]; ok {
		seconds, convErr := strconv.Atoi(unquote(raw))
		if convErr != nil || seconds <= 0 {
			fail("timeout %q must be a positive whole number of seconds", raw)
		}
		spec.Timeout = seconds
	}
	if raw, ok := values["familiars"]; ok {
		items := lists["familiars"]
		if raw != "" {
			items = splitInlineList(raw)
		}
		seen := map[string]bool{}
		for _, item := range items {
			name, err := normalizeFamiliar(item)
			if err != nil {
				fail("familiars: %v", err)
				continue
			}
			if !seen[name] {
				seen[name] = true
				spec.Familiars = append(spec.Familiars, name)
			}
		}
		if len(items) == 0 {
			fail("familiars must name at least one familiar when present")
		}
	}
	return spec
}

func hasControlChar(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || unicode.Is(unicode.Cf, r) {
			return true
		}
	}
	return false
}

func unquote(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' && value[len(value)-1] == '"' || value[0] == '\'' && value[len(value)-1] == '\'') {
		return value[1 : len(value)-1]
	}
	return value
}

func splitInlineList(raw string) []string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
	var items []string
	for _, part := range strings.Split(raw, ",") {
		if part = unquote(part); part != "" {
			items = append(items, part)
		}
	}
	return items
}

// hookCommandPath splits a command into its hook-folder-relative executable
// path and the argument text that follows it. A path wrapped in single or
// double quotes may contain spaces; the quotes are not part of the path.
func hookCommandPath(command string) (string, string) {
	command = strings.TrimSpace(command)
	if command != "" && (command[0] == '\'' || command[0] == '"') {
		if end := strings.IndexByte(command[1:], command[0]); end >= 0 {
			rest := command[end+2:]
			if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
				return command[1 : end+1], strings.TrimSpace(rest)
			}
		}
	}
	index := strings.IndexAny(command, " \t")
	if index < 0 {
		return command, ""
	}
	return command[:index], strings.TrimSpace(command[index:])
}

func validateHookCommand(command string) error {
	first, _ := hookCommandPath(command)
	portable := strings.ReplaceAll(first, "\\", "/")
	if strings.ContainsRune(command, 0) {
		return fmt.Errorf("command %q contains a NUL byte", command)
	}
	if strings.HasPrefix(portable, "/") || strings.HasPrefix(portable, "~") || filepath.IsAbs(first) || filepath.VolumeName(first) != "" {
		return fmt.Errorf("command %q must be relative to the hook folder, not absolute", command)
	}
	if !safeRelative(filepath.FromSlash(portable)) {
		return fmt.Errorf("command %q must stay inside the hook folder", command)
	}
	return nil
}

// ResolvedCommand returns the command with its executable path resolved
// against the hook folder. It is the value an activator would use; Grimoire
// itself never runs it.
func (s Skill) ResolvedCommand() string {
	if s.Hook == nil || s.Hook.Problem != "" || s.Hook.Command == "" {
		return ""
	}
	return s.resolveCommand(shellQuotePath)
}

// legacyResolvedCommand is the command older releases registered: the same
// resolution without shell quoting of the script path.
func (s Skill) legacyResolvedCommand() string {
	if s.Hook == nil || s.Hook.Problem != "" || s.Hook.Command == "" {
		return ""
	}
	return s.resolveCommand(func(path string) string { return path })
}

func (s Skill) resolveCommand(quote func(string) string) string {
	first, rest := hookCommandPath(s.Hook.Command)
	resolved := quote(filepath.ToSlash(filepath.Join(s.Dir, filepath.FromSlash(strings.ReplaceAll(first, "\\", "/")))))
	if rest == "" {
		return resolved
	}
	return resolved + " " + rest
}

// shellQuotePath quotes a script path for a POSIX shell (including Git Bash
// on Windows). Paths made only of shell-safe characters stay bare; anything
// else is wrapped in single quotes, with embedded single quotes written as
// '\”. The user's argument string is never touched.
func shellQuotePath(path string) string {
	safe := path != ""
	for _, r := range path {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("_@%+=:,./-", r) {
			safe = false
			break
		}
	}
	if safe {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// HookProblem reports invalid hook frontmatter that must block binding.
func (s Skill) HookProblem() string {
	if s.Kind != HookKind || s.Hook == nil {
		return ""
	}
	return s.Hook.Problem
}

// HookWarnings reports non-fatal observations, one per familiar that does not
// recognise the declared event.
func (s Skill) HookWarnings() []string {
	if s.Kind != HookKind || s.Hook == nil || !s.Hook.Declared || s.Hook.Problem != "" {
		return nil
	}
	targets := append([]string(nil), s.Hook.Familiars...)
	if len(targets) == 0 {
		for _, familiar := range familiarMetadata {
			targets = append(targets, familiar.name)
		}
	}
	var warnings []string
	sort.Strings(targets)
	for _, name := range targets {
		known, ok := familiarHookEvents[name]
		if !ok || known[s.Hook.Event] {
			continue
		}
		warnings = append(warnings, fmt.Sprintf("hook:%s event %q is not a known %s event", s.RepoPath(), s.Hook.Event, name))
	}
	return warnings
}

// HookSummary is the one-line catalog and picker description of a hook's
// activation metadata.
func (s Skill) HookSummary() string {
	if s.Kind != HookKind {
		return ""
	}
	if s.Hook == nil || !s.Hook.Declared {
		return "storage only (no event or command)"
	}
	if s.Hook.Problem != "" {
		return "invalid HOOK.md: " + s.Hook.Problem
	}
	parts := []string{"event " + s.Hook.Event}
	if s.Hook.Matcher != "" {
		parts = append(parts, "matcher "+s.Hook.Matcher)
	}
	parts = append(parts, "command "+s.Hook.Command)
	if s.Hook.Timeout > 0 {
		parts = append(parts, fmt.Sprintf("%ds", s.Hook.Timeout))
	}
	if len(s.Hook.Familiars) > 0 {
		parts = append(parts, "familiars "+strings.Join(s.Hook.Familiars, ","))
	}
	return strings.Join(parts, " · ")
}

// hookBindingCheck re-reads each chosen hook from disk so a stale or
// hand-built Skill cannot bypass validation. It returns a blocking message or
// the accumulated warnings.
func hookBindingCheck(chosen []Skill) (string, []string) {
	var problems, warnings []string
	for _, resource := range chosen {
		if resource.Kind != HookKind {
			continue
		}
		fresh := resource
		spec := ReadHookSpec(resource.MarkerPath())
		fresh.Hook = &spec
		if problem := fresh.HookProblem(); problem != "" {
			problems = append(problems, fmt.Sprintf("hook:%s has invalid %s frontmatter: %s", fresh.RepoPath(), HookKind.Marker(), problem))
			continue
		}
		warnings = append(warnings, fresh.HookWarnings()...)
	}
	if len(problems) > 0 {
		return strings.Join(problems, "; ") + ". Fix the frontmatter and bind again.", nil
	}
	return "", warnings
}
