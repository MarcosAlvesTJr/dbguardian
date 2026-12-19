package claudesettings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallHookWritesABackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	original := `{"model": "opus"}`
	if err := os.WriteFile(path, []byte(original), 0o640); err != nil {
		t.Fatal(err)
	}
	edit, err := InstallHook(path, command, false)
	if err != nil || !edit.Changed {
		t.Fatalf("InstallHook = %+v, %v", edit, err)
	}
	backup, err := os.ReadFile(path + ".bak")
	if err != nil || string(backup) != original {
		t.Errorf("backup = %q, %v; want the original file", backup, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, %v; want the original 0640", info.Mode().Perm(), err)
	}
	if got := bashCommands(decode(t, mustRead(t, path))); len(got) != 1 {
		t.Errorf("Bash hooks = %v", got)
	}

	again, err := InstallHook(path, command, false)
	if err != nil || again.Changed || again.Backup != "" {
		t.Errorf("second InstallHook = %+v, %v; want no change and no backup", again, err)
	}
}

func TestInstallHookCreatesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude", "settings.json")
	edit, err := InstallHook(path, command, false)
	if err != nil || !edit.Changed || edit.Backup != "" {
		t.Fatalf("InstallHook = %+v, %v", edit, err)
	}
	if got := bashCommands(decode(t, mustRead(t, path))); len(got) != 1 {
		t.Errorf("Bash hooks = %v", got)
	}
}

func TestInstallHookDryRunWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	edit, err := InstallHook(path, command, true)
	if err != nil || !edit.Changed || len(edit.Content) == 0 {
		t.Fatalf("InstallHook = %+v, %v", edit, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("dry run created %s", path)
	}
}

func TestInstallHookLeavesInvalidFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"model": `), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallHook(path, command, false); err == nil {
		t.Fatal("InstallHook succeeded on invalid JSON")
	}
	if got := string(mustRead(t, path)); got != `{"model": ` {
		t.Errorf("file changed to %q", got)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Error("a backup was written for a file that was not changed")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestInstallHookKeepsASymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "settings.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(`{"model": "opus"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if _, err := InstallHook(link, command, false); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%s is no longer a symlink", link)
	}
	if got := bashCommands(decode(t, mustRead(t, target))); len(got) != 1 {
		t.Errorf("the symlink target has Bash hooks %v, want the dbguardian hook", got)
	}
}
