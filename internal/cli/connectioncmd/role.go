package connectioncmd

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

const roleCheckTimeout = 15 * time.Second

func checkRole(cmd *cobra.Command, d Deps, s connection.Settings) error {
	ctx, cancel := context.WithTimeout(cmd.Context(), roleCheckTimeout)
	defer cancel()
	role, err := d.inspectRole(ctx, s)
	if err != nil {
		return exitcode.FailedError{Err: err}
	}
	fmt.Fprintf(cmd.OutOrStdout(), "connected as %s to PostgreSQL %s\n", role.Name, role.ServerVersion)
	warnings, err := connection.CheckRole(s.Level, role)
	for _, w := range warnings {
		fmt.Fprintln(cmd.ErrOrStderr(), "warning:", w)
	}
	if err != nil {
		return exitcode.RejectedError{Reason: err}
	}
	return nil
}
