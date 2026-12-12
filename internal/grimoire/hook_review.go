package grimoire

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// HashHookFolder returns a content hash of a hook folder (names, modes, file
// bytes and symlink targets; .git excluded). It is empty when unreadable.
func HashHookFolder(dir string) string {
	if dir == "" {
		return ""
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return ""
	}
	sort.Strings(files)
	sum := sha256.New()
	for _, path := range files {
		rel, _ := filepath.Rel(dir, path)
		info, err := os.Lstat(path)
		if err != nil {
			return ""
		}
		sum.Write([]byte("file\x00" + filepath.ToSlash(rel) + "\x00" + info.Mode().String() + "\x00"))
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return ""
			}
			sum.Write([]byte(target))
		} else {
			body, err := os.ReadFile(path)
			if err != nil {
				return ""
			}
			sum.Write(body)
		}
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// reviewHooks runs after a refresh or update. It deactivates every active hook
// whose folder inside this repository no longer matches the hash recorded at
// activation and reports the diff; re-casting is the only way to re-activate.
func (c *CLI) reviewHooks(result *RefreshResult) {
	if !c.Config.ReviewHooks() || result.Status == RefreshFailed {
		return
	}
	ownership, err := configuredOwnership(c.Paths)
	if err != nil {
		result.Changes = append(result.Changes, RefreshChange{Action: "hook review failed", Name: "hooks", Message: "could not read hook ownership, so active hooks were NOT reviewed and may be stale or changed: " + err.Error() + ". Fix or remove the ownership record, then run grimoire update again."})
		return
	}
	var catalog *Catalog
	for _, record := range ownership.Hooks {
		if record.Hash == "" || record.Dir == "" {
			continue
		}
		dir := record.Dir
		if _, statErr := os.Stat(dir); statErr != nil {
			// The folder moved. Review it where it lives now; the approved
			// hash is compared as-is, so a pure move stays active (hone will
			// repoint Dir) while a move that changed content is deactivated.
			if catalog == nil {
				loaded, loadErr := LoadCatalog(c.Paths)
				if loadErr != nil {
					loaded = Catalog{}
				}
				catalog = &loaded
			}
			for _, skill := range catalog.Skills {
				if skill.Kind == HookKind && skill.Name == record.Name && skill.Dir != "" {
					dir = skill.Dir
				}
			}
		}
		if HashHookFolder(dir) == record.Hash {
			continue
		}
		rel, err := filepath.Rel(result.Repo, dir)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			continue
		}
		message := "hook folder changed since activation"
		if result.before != "" && result.after != "" && result.before != result.after {
			if diff, err := gitOutput(result.Repo, "diff", "--no-color", result.before, result.after, "--", filepath.ToSlash(rel)); err == nil && diff != "" {
				message += ":\n" + diff
			}
		}
		outcome := DeactivateHook(c.Paths, Skill{Kind: HookKind, Name: record.Name})
		action := "deactivated"
		switch outcome.Status {
		case Deactivated:
			message += "\ndeactivated; run grimoire cast hook:" + record.Name + " to review and re-activate"
		case ActivationEdited:
			action = "still active"
			message += "\nWARNING: settings entry is STILL ACTIVE and was left in place because it was edited since cast; Grimoire no longer owns it. Review it, and remove it by hand if unwanted, in " + c.Paths.ClaudeSettingsPath()
		case ActivationAbsent:
			action = "released"
			message += "\nno active settings entry remained (" + outcome.Message + "); run grimoire cast hook:" + record.Name + " to review and re-activate"
		default:
			action = "deactivation failed"
			message += "\ncould not deactivate; the settings entry may STILL BE ACTIVE: " + outcome.Message
		}
		result.Changes = append(result.Changes, RefreshChange{Action: action, Name: "hook:" + record.Name, Message: message})
	}
}
