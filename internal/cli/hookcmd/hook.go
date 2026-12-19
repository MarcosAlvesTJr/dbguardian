// Package hookcmd defines the dbguardian hook command and its install
// subcommand.
package hookcmd

import (
	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/hook"
)

// New returns the hook command. Claude Code runs it before each tool call.
//
// Claude Code runs the command when the hook exits with an error, so a decision
// is reported on stdout with exit code 0.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hook",
		Short: "Claude Code PreToolUse hook: deny unsafe psql calls and ask before dbguardian query --commit",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return hook.Decide(cmd.InOrStdin()).Write(cmd.OutOrStdout())
		},
	}
	cmd.AddCommand(newInstallCommand())
	return cmd
}
