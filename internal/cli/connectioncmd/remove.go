package connectioncmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

func newConnectionRemoveCommand(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a connection; asks for Touch ID",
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
			if err := d.authenticate("remove the database connection " + name); err != nil {
				return exitcode.RejectedError{Reason: err}
			}
			if err := d.store.Delete(name); err != nil && !errors.Is(err, connection.ErrNotFound) {
				return exitcode.FailedError{Err: err}
			}
			delete(cfg.Connections, name)
			if err := connection.SaveConfig(path, cfg); err != nil {
				return exitcode.FailedError{Err: err}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed connection %s\n", name)
			return nil
		},
	}
}
