package connectioncmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
)

func newConnectionTestCommand(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "test <name>",
		Short: "Connect and check the role against the connection's level",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			cfg, _, err := loadConfig(d)
			if err != nil {
				return err
			}
			profile, ok := cfg.Connections[name]
			if !ok {
				return unknownConnection(name, cfg)
			}
			settings, err := d.store.Get(name)
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			if profile.Level != settings.Level {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: the config file says level %s, but the Keychain says %s; the Keychain is what queries use\n", profile.Level, settings.Level)
			}
			if err := checkRole(cmd, d, settings); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "connection %s works with level %s\n", name, settings.Level)
			return nil
		},
	}
}
