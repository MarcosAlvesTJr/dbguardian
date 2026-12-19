package connectioncmd

import (
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

func newConnectionListCommand(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List connections; * marks the ones mapped to the current folder",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, _, err := loadConfig(d)
			if err != nil {
				return err
			}
			if len(cfg.Connections) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no connections; add one in a terminal with: dbguardian connection add <name> --database <db> --user <role>")
				return nil
			}
			cwd, err := d.getwd()
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			mapped := connection.ProjectConnections(cfg, cwd)

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "\tNAME\tLEVEL\tENV\tDEFAULT\tDESCRIPTION\tPROJECTS")
			for _, name := range cfg.Names() {
				p := cfg.Connections[name]
				marker := ""
				if slices.Contains(mapped, name) {
					marker = "*"
				}
				isDefault := ""
				if p.Default {
					isDefault = "yes"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", marker, name, p.Level, p.Environment, isDefault, p.Description, strings.Join(p.Projects, ", "))
			}
			return w.Flush()
		},
	}
}
