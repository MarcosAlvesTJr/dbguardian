package claudesettings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ConfigDir is Claude Code's configuration directory: $CLAUDE_CONFIG_DIR, or
// ~/.claude.
func ConfigDir() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

// SettingsPath is the user's settings.json.
func SettingsPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// Edit is the outcome of InstallHook.
type Edit struct {
	Changed bool
	// Backup is the copy of the file before the change, or empty when the file
	// did not exist or did not change.
	Backup string
	// Content is the file as it is, or would be with a dry run.
	Content []byte
}

// InstallHook adds the dbguardian hook that runs command to the settings file
// at path. Before it changes an existing file, it copies it to path + ".bak".
// With dryRun, it changes nothing and returns the content it would write.
func InstallHook(path, command string, dryRun bool) (Edit, error) {
	target, err := resolveLink(path)
	if err != nil {
		return Edit{}, err
	}
	before, err := os.ReadFile(target)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Edit{}, err
	}
	after, changed, err := AddHook(before, command)
	if err != nil {
		return Edit{}, err
	}
	edit := Edit{Changed: changed, Content: after}
	if !changed || dryRun {
		return edit, nil
	}

	mode := fs.FileMode(0o600)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	if exists {
		edit.Backup = path + ".bak"
		if err := os.WriteFile(edit.Backup, before, mode); err != nil {
			return Edit{}, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return Edit{}, err
	}
	return edit, writeAtomically(target, after, mode)
}

// resolveLink returns the file a symlink points to, so that the new file
// replaces the target and the link stays. Settings kept in a dotfiles
// repository are often linked this way.
func resolveLink(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return path, nil
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("cannot follow the symlink %s: %w", path, err)
	}
	return target, nil
}

func writeAtomically(path string, data []byte, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
