// Package skillcmd defines the dbguardian skill command.
package skillcmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/claudesettings"
	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/skill"
)

// New returns the skill command.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Manage the Claude Code skill that teaches Claude to use dbguardian",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newInstallCommand())
	return cmd
}

func newInstallCommand() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Write the dbguardian skill into Claude Code's skills folder",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			target, err := skillDir(dir)
			if err != nil {
				return err
			}
			status, err := skill.Install(target)
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			path := filepath.Join(target, "SKILL.md")
			message := map[skill.Status]string{
				skill.Created:   "installed the skill in %s\n",
				skill.Updated:   "updated the skill in %s\n",
				skill.Unchanged: "the skill in %s is already current\n",
			}[status]
			fmt.Fprintf(cmd.OutOrStdout(), message, path)
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "folder to write SKILL.md into (default: ~/.claude/skills/dbguardian)")
	return cmd
}

func skillDir(flag string) (string, error) {
	if flag != "" {
		return filepath.Abs(flag)
	}
	config, err := claudesettings.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "skills", "dbguardian"), nil
}
