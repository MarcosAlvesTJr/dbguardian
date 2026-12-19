package hookcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"dbguardian/internal/claudesettings"
	"dbguardian/internal/cli/exitcode"
)

func newInstallCommand() *cobra.Command {
	var settings string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Add the dbguardian hook to Claude Code's settings.json",
		Long: `Add a PreToolUse hook for Bash to Claude Code's settings.json that runs this
binary's hook command. Other settings and hooks are kept, and an existing
dbguardian hook is updated instead of added twice. The file is copied to
settings.json.bak before it changes.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := settingsPath(settings)
			if err != nil {
				return err
			}
			command, err := hookCommand()
			if err != nil {
				return err
			}
			edit, err := claudesettings.InstallHook(path, command, dryRun)
			if err != nil {
				return exitcode.FailedError{Err: fmt.Errorf("%s: %w", path, err)}
			}
			out := cmd.OutOrStdout()
			switch {
			case !edit.Changed:
				fmt.Fprintf(out, "the hook is already in %s\n", path)
			case dryRun:
				fmt.Fprintf(out, "would write %s:\n%s", path, edit.Content)
			default:
				fmt.Fprintf(out, "added the hook to %s\n", path)
				if edit.Backup != "" {
					fmt.Fprintf(out, "the previous file is in %s\n", edit.Backup)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&settings, "settings", "", "settings file to change (default: Claude Code's user settings.json)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the new file instead of writing it")
	return cmd
}

func settingsPath(flag string) (string, error) {
	if flag != "" {
		return filepath.Abs(flag)
	}
	return claudesettings.SettingsPath()
}

// hookCommand is the command Claude Code runs: this binary by its absolute
// path, so the hook works whatever PATH Claude Code has.
func hookCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return shellQuote(exe) + " hook", nil
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./@%+=:,-]+$`)

func shellQuote(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
