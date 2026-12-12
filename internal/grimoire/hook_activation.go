package grimoire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Claude Code hook registration lives in settings.json:
//
//	{"hooks": {"<Event>": [{"matcher": "...", "hooks": [
//	    {"type": "command", "command": "...", "timeout": 30}]}]}}
//
// (https://code.claude.com/docs/en/hooks). Grimoire adds one matcher group per
// activated hook, records it in ownership.json, and only ever removes or
// rewrites a group that still matches that record exactly.

const settingsBackupSuffix = ".grimoire-backup"

// ActivationStatus describes the outcome of one settings.json change.
type ActivationStatus string

const (
	Activated        ActivationStatus = "activated"
	ActivationKept   ActivationStatus = "already active"
	Deactivated      ActivationStatus = "deactivated"
	ActivationAbsent ActivationStatus = "not active"
	ActivationEdited ActivationStatus = "preserved"
	ActivationFailed ActivationStatus = "blocked"
)

type ActivationResult struct {
	Status  ActivationStatus
	Name    string
	Message string
}

// ClaudeSettingsPath is the settings.json Grimoire registers hooks in.
func (p Paths) ClaudeSettingsPath() string { return filepath.Join(p.ClaudeHome, "settings.json") }

// HookActivation returns the settings entry a cast of skill would own. It is
// false for storage-only hooks, invalid hooks and hooks for other familiars.
func HookActivation(paths Paths, skill Skill) (ownedHook, bool) {
	if skill.Kind != HookKind || skill.Hook == nil || !skill.Hook.Declared || skill.Hook.Problem != "" || paths.Familiar != "claude" {
		return ownedHook{}, false
	}
	if len(skill.Hook.Familiars) > 0 {
		found := false
		for _, name := range skill.Hook.Familiars {
			found = found || name == "claude"
		}
		if !found {
			return ownedHook{}, false
		}
	}
	command := skill.ResolvedCommand()
	if command == "" {
		return ownedHook{}, false
	}
	return ownedHook{Name: skill.Name, Settings: filepath.Clean(paths.ClaudeSettingsPath()), Event: skill.Hook.Event, Matcher: skill.Hook.Matcher, Command: command, Timeout: skill.Hook.Timeout, Dir: skill.Dir, Hash: HashHookFolder(skill.Dir)}, true
}

// HookRegistered reports whether Claude's settings.json currently registers
// the hook's command under its event. It only reads settings.json and never
// runs the command. Links are not consulted: a linked hook is storage only.
func HookRegistered(paths Paths, skill Skill) bool {
	claude := paths
	claude.Familiar = "claude"
	want, ok := HookActivation(claude, skill)
	if !ok {
		return false
	}
	doc, err := loadSettings(want.Settings)
	if err != nil {
		return false
	}
	registered := false
	if _, match, err := doc.find(want, want.Command); err == nil && match != groupNone {
		registered = true
	} else if legacy := skill.legacyResolvedCommand(); legacy != "" && legacy != want.Command {
		// Earlier releases registered the script path without shell quoting.
		_, match, err := doc.find(want, legacy)
		registered = err == nil && match != groupNone
	}
	if !registered {
		return false
	}
	// A registered entry whose folder no longer matches the approved hash is
	// not active: it was never reviewed in its current form.
	if ownership, ownErr := configuredOwnership(paths); ownErr == nil {
		for _, record := range ownership.Hooks {
			if record.Name == skill.Name && record.Settings == want.Settings && record.Hash != "" && record.Hash != want.Hash {
				return false
			}
		}
	}
	return true
}

// HookActive reports the registration state read when the catalog loaded.
func (s Skill) HookActive() bool { return s.Kind == HookKind && s.hookActive }

// HookLinked reports a hook link in the familiar's hooks folder that is not
// also registered. Linked-only hooks are storage, never "installed".
func (s Skill) HookLinked() bool { return s.Kind == HookKind && !s.hookActive && s.Installed() }

type settingsDoc struct {
	path    string
	raw     []byte
	existed bool
	mode    os.FileMode
	top     *jsonObject
}

func loadSettings(path string) (*settingsDoc, error) {
	doc := &settingsDoc{path: path, mode: 0o600, top: newJSONObject()}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return doc, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	if info, statErr := os.Stat(path); statErr == nil {
		doc.mode = info.Mode().Perm()
	}
	doc.raw, doc.existed = raw, true
	if len(bytes.TrimSpace(raw)) == 0 {
		return doc, nil
	}
	top := newJSONObject()
	if err := json.Unmarshal(raw, top); err != nil || top.isNull {
		return nil, fmt.Errorf("settings %s is not a JSON object; fix it by hand first", path)
	}
	doc.top = top
	return doc, nil
}

func (d *settingsDoc) events() (*jsonObject, error) {
	events := newJSONObject()
	if raw, ok := d.top.get("hooks"); ok {
		if err := json.Unmarshal(raw, events); err != nil || events.isNull {
			return nil, fmt.Errorf("settings %s: \"hooks\" must be an object", d.path)
		}
	}
	return events, nil
}

func (d *settingsDoc) groups(event string) ([]json.RawMessage, error) {
	events, err := d.events()
	if err != nil {
		return nil, err
	}
	var groups []json.RawMessage
	if raw, ok := events.get(event); ok {
		if err := json.Unmarshal(raw, &groups); err != nil {
			return nil, fmt.Errorf("settings %s: hooks.%s must be an array", d.path, event)
		}
	}
	return groups, nil
}

func (d *settingsDoc) setGroups(event string, groups []json.RawMessage) error {
	events, err := d.events()
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		events.remove(event)
	} else {
		raw, err := marshalLiteral(groups)
		if err != nil {
			return err
		}
		events.set(event, raw)
	}
	if events.len() == 0 {
		d.top.remove("hooks")
		return nil
	}
	raw, err := marshalLiteral(events)
	if err != nil {
		return err
	}
	d.top.set("hooks", raw)
	return nil
}

type groupMatch int

const (
	groupNone groupMatch = iota
	groupSameCommand
	groupExact
)

func handlerJSON(hook ownedHook, command string) map[string]any {
	handler := map[string]any{"type": "command", "command": command}
	if hook.Timeout > 0 {
		handler["timeout"] = hook.Timeout
	}
	return handler
}

func groupJSON(hook ownedHook, command string) map[string]any {
	group := map[string]any{"hooks": []any{handlerJSON(hook, command)}}
	if hook.Matcher != "" {
		group["matcher"] = hook.Matcher
	}
	return group
}

func canonicalJSON(value any) string {
	body, _ := json.Marshal(value)
	return string(body)
}

// classify reports how a settings group relates to the owned record: exact
// (the group Grimoire wrote, untouched), sameCommand (a group still running the
// recorded command but edited or shared), or none.
func classify(raw json.RawMessage, hook ownedHook, command string) groupMatch {
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return groupNone
	}
	var want any
	_ = json.Unmarshal([]byte(canonicalJSON(groupJSON(hook, command))), &want)
	if canonicalJSON(generic) == canonicalJSON(want) {
		return groupExact
	}
	object, ok := generic.(map[string]any)
	if !ok {
		return groupNone
	}
	handlers, _ := object["hooks"].([]any)
	for _, item := range handlers {
		if handler, ok := item.(map[string]any); ok && handler["command"] == command {
			return groupSameCommand
		}
	}
	return groupNone
}

func (d *settingsDoc) find(hook ownedHook, command string) (index int, match groupMatch, err error) {
	groups, err := d.groups(hook.Event)
	if err != nil {
		return -1, groupNone, err
	}
	best, bestMatch := -1, groupNone
	for i, raw := range groups {
		if m := classify(raw, hook, command); m > bestMatch {
			best, bestMatch = i, m
		}
	}
	return best, bestMatch, nil
}

// save backs up the existing file once, then replaces it atomically.
func (d *settingsDoc) save() error {
	body, err := marshalIndentLiteral(d.top)
	if err != nil {
		return err
	}
	backup := d.path + settingsBackupSuffix
	if d.existed {
		if _, statErr := os.Lstat(backup); os.IsNotExist(statErr) {
			if err := writeFileAtomic(backup, d.raw, d.mode); err != nil {
				return fmt.Errorf("back up settings: %w", err)
			}
		} else if statErr != nil {
			return fmt.Errorf("back up settings: %w", statErr)
		}
	}
	return writeFileAtomic(d.path, body, d.mode)
}

// restore puts the pre-change bytes back after a failed ownership write.
func (d *settingsDoc) restore() error {
	if !d.existed {
		// A dangling settings symlink must survive: remove only the write target save created.
		target, err := resolveWriteTarget(d.path)
		if err != nil {
			return err
		}
		return removeIfExists(target)
	}
	return writeFileAtomic(d.path, d.raw, d.mode)
}

func (o *ownershipState) hookIndex(name, settings string) int {
	for i, hook := range o.Hooks {
		if hook.Name == name && hook.Settings == filepath.Clean(settings) {
			return i
		}
	}
	return -1
}

func (o *ownershipState) setHook(hook ownedHook) {
	if i := o.hookIndex(hook.Name, hook.Settings); i >= 0 {
		o.Hooks[i] = hook
		return
	}
	o.Hooks = append(o.Hooks, hook)
}

func (o *ownershipState) removeHook(name, settings string) {
	if i := o.hookIndex(name, settings); i >= 0 {
		o.Hooks = append(o.Hooks[:i], o.Hooks[i+1:]...)
	}
}

func activationBlocked(name string, err error) ActivationResult {
	return ActivationResult{Status: ActivationFailed, Name: name, Message: err.Error()}
}

// ActivateHook registers the hook in Claude's settings.json and records
// ownership. The caller must already have obtained explicit confirmation.
func ActivateHook(paths Paths, skill Skill) ActivationResult {
	want, ok := HookActivation(paths, skill)
	if !ok {
		return ActivationResult{Status: ActivationAbsent, Name: skill.Name, Message: "no Claude activation declared"}
	}
	if want.Hash == "" {
		return activationBlocked(skill.Name, errors.New("hook folder could not be fully read to compute its review hash; fix its permissions and cast again"))
	}
	unlock, err := lockBindings(paths)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	defer unlock()
	if err := recoverBindingMutation(paths); err != nil {
		return activationBlocked(skill.Name, err)
	}
	ownership, err := configuredOwnership(paths)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	before := ownership.clone()
	doc, err := loadSettings(want.Settings)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	// A record from an earlier cast with different values is replaced only when
	// its group is still exactly what Grimoire wrote.
	if i := ownership.hookIndex(want.Name, want.Settings); i >= 0 && ownership.Hooks[i] != want {
		old := ownership.Hooks[i]
		if index, match, err := doc.find(old, old.Command); err != nil {
			return activationBlocked(skill.Name, err)
		} else if match == groupExact {
			if err := doc.removeGroup(old.Event, index); err != nil {
				return activationBlocked(skill.Name, err)
			}
		}
		ownership.removeHook(want.Name, want.Settings)
	}
	index, match, err := doc.find(want, want.Command)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	switch match {
	case groupExact:
		if i := ownership.hookIndex(want.Name, want.Settings); i >= 0 && ownership.Hooks[i] == want {
			return ActivationResult{Status: ActivationKept, Name: skill.Name, Message: "entry already in " + want.Settings}
		}
		return ActivationResult{Status: ActivationEdited, Name: skill.Name, Message: "an identical entry already exists in " + want.Settings + " that Grimoire did not create; left alone and not owned"}
	case groupSameCommand:
		return ActivationResult{Status: ActivationEdited, Name: skill.Name, Message: "an entry for this command already exists in " + want.Settings + " with different settings; left alone and not owned"}
	}
	_ = index
	groups, err := doc.groups(want.Event)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	raw, err := marshalLiteral(groupJSON(want, want.Command))
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	if err := doc.setGroups(want.Event, append(groups, raw)); err != nil {
		return activationBlocked(skill.Name, err)
	}
	if err := doc.save(); err != nil {
		return activationBlocked(skill.Name, err)
	}
	ownership.setHook(want)
	if _, err := commitOwnershipUpdate(paths, before, ownership, doc.restore); err != nil {
		return activationBlocked(skill.Name, err)
	}
	return ActivationResult{Status: Activated, Name: skill.Name, Message: fmt.Sprintf("added hooks.%s entry to %s", want.Event, want.Settings)}
}

func (d *settingsDoc) removeGroup(event string, index int) error {
	groups, err := d.groups(event)
	if err != nil {
		return err
	}
	return d.setGroups(event, append(groups[:index:index], groups[index+1:]...))
}

// DeactivateHook removes the settings entry Grimoire owns for this hook if it
// is still unchanged. An edited entry is kept and reported; ownership of it is
// released either way.
func DeactivateHook(paths Paths, skill Skill) ActivationResult {
	settings := filepath.Clean(paths.ClaudeSettingsPath())
	unlock, err := lockBindings(paths)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	defer unlock()
	if err := recoverBindingMutation(paths); err != nil {
		return activationBlocked(skill.Name, err)
	}
	ownership, err := configuredOwnership(paths)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	i := ownership.hookIndex(skill.Name, settings)
	if i < 0 {
		return ActivationResult{Status: ActivationAbsent, Name: skill.Name, Message: "no settings entry owned by Grimoire"}
	}
	record := ownership.Hooks[i]
	before := ownership.clone()
	doc, err := loadSettings(record.Settings)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	index, match, err := doc.find(record, record.Command)
	if err != nil {
		return activationBlocked(skill.Name, err)
	}
	result := ActivationResult{Status: Deactivated, Name: skill.Name, Message: "removed hooks." + record.Event + " entry from " + record.Settings}
	switch match {
	case groupExact:
		if err := doc.removeGroup(record.Event, index); err != nil {
			return activationBlocked(skill.Name, err)
		}
		if err := doc.save(); err != nil {
			return activationBlocked(skill.Name, err)
		}
	case groupSameCommand:
		result = ActivationResult{Status: ActivationEdited, Name: skill.Name, Message: "hooks." + record.Event + " entry in " + record.Settings + " was edited since cast; left in place and no longer owned"}
	default:
		result = ActivationResult{Status: ActivationAbsent, Name: skill.Name, Message: "entry already gone; ownership released"}
	}
	ownership.removeHook(record.Name, record.Settings)
	if _, err := commitOwnershipUpdate(paths, before, ownership, func() error {
		if match == groupExact {
			return doc.restore()
		}
		return nil
	}); err != nil {
		return activationBlocked(skill.Name, err)
	}
	return result
}

// hookFolderDiff shows uncommitted changes in a hook folder against its git
// HEAD; it is empty when the folder is not in a repository or nothing differs.
func hookFolderDiff(dir string) string {
	out, err := gitOutput(dir, "diff", "--no-color", "HEAD", "--", ".")
	if err != nil {
		return ""
	}
	return strings.TrimRight(out, "\n")
}

// repairHooks re-points owned entries whose hook folder moved. Entries the user
// edited are reported and left alone. It mutates ownership and, unless dryRun,
// settings.json; restore undoes the settings writes.
func repairHooks(catalog Catalog, ownership *ownershipState, dryRun bool) (changes []Change, restore func() error, err error) {
	var docs []*settingsDoc
	restore = func() error {
		// Newest first: a later doc for the same settings path captured the
		// file as left by an earlier one, so undo must run in reverse.
		var errs []error
		for i := len(docs) - 1; i >= 0; i-- {
			errs = append(errs, docs[i].restore())
		}
		return errors.Join(errs...)
	}
	for _, record := range append([]ownedHook(nil), ownership.Hooks...) {
		var wanted *Skill
		for i := range catalog.Skills {
			if catalog.Skills[i].Kind == HookKind && catalog.Skills[i].Name == record.Name {
				wanted = &catalog.Skills[i]
			}
		}
		if wanted == nil || wanted.Hook == nil || !wanted.Hook.Declared || wanted.Hook.Problem != "" {
			continue
		}
		command := wanted.ResolvedCommand()
		if command == "" || command == record.Command {
			continue
		}
		home := filepath.Base(filepath.Dir(record.Settings))
		doc, loadErr := loadSettings(record.Settings)
		if loadErr != nil {
			return changes, restore, loadErr
		}
		index, match, findErr := doc.find(record, record.Command)
		if findErr != nil {
			return changes, restore, findErr
		}
		if match != groupExact {
			message := "settings entry is gone; ownership released"
			if match == groupSameCommand {
				message = "settings entry was edited; left alone and no longer owned"
			}
			ownership.removeHook(record.Name, record.Settings)
			changes = append(changes, Change{Action: "released", Name: record.Name, Message: message, Home: home})
			continue
		}
		// Never re-point an approved hook at content nobody reviewed: compare
		// the hash of the folder at its new location to the approved hash first.
		// On a mismatch the entry is removed (not repointed) and the user must
		// cast again, which runs the normal hook review.
		if record.Hash != "" && wanted.Dir != "" && HashHookFolder(wanted.Dir) != record.Hash {
			if !dryRun {
				if err := doc.removeGroup(record.Event, index); err != nil {
					return changes, restore, err
				}
				if err := doc.save(); err != nil {
					return changes, restore, err
				}
				docs = append(docs, doc)
			}
			ownership.removeHook(record.Name, record.Settings)
			message := "hook folder changed since activation; not re-pointed"
			if diff := hookFolderDiff(wanted.Dir); diff != "" {
				message += ":\n" + diff
			} else {
				message += " (no diff available; review " + wanted.Dir + ")"
			}
			message += "\ndeactivated; run grimoire cast hook:" + record.Name + " to review and re-activate"
			changes = append(changes, Change{Action: "deactivated", Name: record.Name, Message: message, Home: home})
			continue
		}
		updated := record
		updated.Command = command
		// Follow the folder to its new home so the hook-review protection keeps
		// watching it. The approved Hash is never recomputed: only a folder
		// whose content still matches it (a pure move) reaches this point.
		if wanted.Dir != "" {
			updated.Dir = wanted.Dir
		}
		if !dryRun {
			groups, groupErr := doc.groups(record.Event)
			if groupErr != nil {
				return changes, restore, groupErr
			}
			raw, marshalErr := marshalLiteral(groupJSON(updated, command))
			if marshalErr != nil {
				return changes, restore, marshalErr
			}
			groups[index] = raw
			if err := doc.setGroups(record.Event, groups); err != nil {
				return changes, restore, err
			}
			if err := doc.save(); err != nil {
				return changes, restore, err
			}
			docs = append(docs, doc)
		}
		ownership.setHook(updated)
		changes = append(changes, Change{Action: "fixed", Name: record.Name, Message: "pointed hook command at " + strings.TrimSpace(command), Home: home})
	}
	return changes, restore, nil
}
