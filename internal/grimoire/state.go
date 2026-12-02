package grimoire

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func writeJSONFile(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	return writeFileAtomic(path, body, 0o600)
}

// writeFileAtomic writes through a synced temporary file in the same
// directory and renames it over path. mode applies when path is new.
func writeFileAtomic(path string, body []byte, mode os.FileMode) error {
	path, err := resolveWriteTarget(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	cleanup := func() error {
		return errors.Join(temporary.Close(), removeIfExists(name))
	}
	if err := temporary.Chmod(mode); err != nil {
		return errors.Join(err, cleanup())
	}
	if _, err := temporary.Write(body); err != nil {
		return errors.Join(err, cleanup())
	}
	if err := temporary.Sync(); err != nil {
		return errors.Join(err, cleanup())
	}
	if err := temporary.Close(); err != nil {
		return errors.Join(err, removeIfExists(name))
	}
	if err := replaceFile(name, path); err != nil {
		return errors.Join(err, removeIfExists(name))
	}
	return syncParentDirectory(dir)
}

func removeIfExists(path string) error {
	err := os.Remove(path)
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	return fmt.Errorf("remove %s: %w", path, err)
}

// resolveWriteTarget follows symlinks so an atomic write updates the file a
// link points at (for example a dotfiles target) instead of replacing the link.
// A dangling link resolves to its missing target, which is then created.
func resolveWriteTarget(path string) (string, error) {
	for hops := 0; hops < 40; hops++ {
		info, err := os.Lstat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return path, nil
			}
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return path, nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return "", fmt.Errorf("too many symlinks resolving %s", path)
}
