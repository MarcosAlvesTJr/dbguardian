// Package connectioncmd defines the dbguardian connection commands.
package connectioncmd

import "github.com/spf13/cobra"

// New returns the connection command and its subcommands.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connection",
		Short: "Manage database connections",
	}
	cmd.AddCommand(
		newConnectionAddCommand(d),
		newConnectionListCommand(d),
		newConnectionTestCommand(d),
		newConnectionEditCommand(d),
		newConnectionSetPasswordCommand(d),
		newConnectionRemoveCommand(d),
	)
	return cmd
}
