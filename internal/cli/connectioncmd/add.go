package connectioncmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

func newConnectionAddCommand(d Deps) *cobra.Command {
	var f connectionFlags
	cmd := &cobra.Command{
		Use:   "add <name>",
		Short: "Add a connection; asks for Touch ID and the password",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := connection.ValidateName(name); err != nil {
				return err
			}
			cfg, path, err := loadConfig(d)
			if err != nil {
				return err
			}
			if _, exists := cfg.Connections[name]; exists {
				return fmt.Errorf("connection %s already exists; change it with connection edit", name)
			}
			cwd, err := d.getwd()
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			var settings connection.Settings
			var profile connection.Profile
			if err := f.apply(cmd, &settings, &profile, cwd, true); err != nil {
				return err
			}
			cfg.Connections[name] = profile
			if err := cfg.Validate(); err != nil {
				return err
			}

			if err := d.authenticate("add the database connection " + name); err != nil {
				return exitcode.RejectedError{Reason: err}
			}
			password, err := d.readPassword(fmt.Sprintf("Password for %s@%s:%d/%s: ", settings.User, settings.Host, settings.Port, settings.Database))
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
			fmt.Fprintf(cmd.OutOrStdout(), "added connection %s with level %s\n", name, settings.Level)
			return nil
		},
	}
	f.register(cmd, true)
	return cmd
}
