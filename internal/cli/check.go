package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/policy"
)

func newCheckCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check [sql]",
		Short: "Check a query without running it; reads stdin when no SQL is given",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sql, err := readSQL(args, cmd.InOrStdin())
			if err != nil {
				return err
			}
			if err := policy.Check(sql); err != nil {
				return exitcode.RejectedError{Reason: err}
			}
			fmt.Fprintln(cmd.OutOrStdout(), "allowed")
			return nil
		},
	}
}
