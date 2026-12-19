package connectioncmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
)

func newConnectionSetPasswordCommand(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "set-password <name>",
		Short: "Change a connection's password; asks for Touch ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			cfg, path, err := loadConfig(d)
			if err != nil {
				return err
			}
			if _, ok := cfg.Connections[name]; !ok {
				return unknownConnection(name, cfg)
			}
			if err := d.authenticate("change the password of the database connection " + name); err != nil {
				return exitcode.RejectedError{Reason: err}
			}
			settings, err := d.store.Get(name)
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			password, err := d.readPassword(fmt.Sprintf("New password for %s@%s:%d/%s: ", settings.User, settings.Host, settings.Port, settings.Database))
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			settings.Password = password
			if err := checkRole(cmd, d, settings); err != nil {
				return err
			}
			if err := save(d, name, &settings, path, cfg); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "changed the password of connection %s\n", name)
			return nil
		},
	}
}
