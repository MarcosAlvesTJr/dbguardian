package connectioncmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

func newConnectionEditCommand(d Deps) *cobra.Command {
	var f connectionFlags
	cmd := &cobra.Command{
		Use:   "edit <name>",
		Short: "Change a connection; asks for Touch ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			cfg, path, err := loadConfig(d)
			if err != nil {
				return err
			}
			profile, ok := cfg.Connections[name]
			if !ok {
				return unknownConnection(name, cfg)
			}
			if cmd.Flags().NFlag() == 0 {
				return errors.New("nothing to change: pass at least one option")
			}
			cwd, err := d.getwd()
			if err != nil {
				return exitcode.FailedError{Err: err}
			}

			if err := d.authenticate("change the database connection " + name); err != nil {
				return exitcode.RejectedError{Reason: err}
			}
			settings, err := d.store.Get(name)
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			before := settings
			if err := f.apply(cmd, &settings, &profile, cwd, false); err != nil {
				return err
			}
			if needsPassword(before, settings) {
				password, err := d.readPassword(passwordPrompt("Password", settings))
				if err != nil {
					return exitcode.FailedError{Err: err}
				}
				settings.Password = password
			}
			cfg.Connections[name] = profile
			if err := cfg.Validate(); err != nil {
				return err
			}
			if needsRoleCheck(before, settings) {
				if err := checkRole(cmd, d, settings); err != nil {
					return err
				}
			}
			if err := save(d, name, &settings, path, cfg); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "changed connection %s\n", name)
			return nil
		},
	}
	f.register(cmd, false)
	return cmd
}

// needsPassword reports whether the stored password cannot be reused: it
// belongs to one role on one server.
func needsPassword(before, after connection.Settings) bool {
	return before.User != after.User || before.Host != after.Host
}

func needsRoleCheck(before, after connection.Settings) bool {
	return before.Host != after.Host || before.Port != after.Port || before.Database != after.Database ||
		before.User != after.User || before.SSLMode != after.SSLMode || before.Level != after.Level
}
