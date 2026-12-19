// Package cli defines the dbguardian commands and their exit codes.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/connectioncmd"
	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/hookcmd"
	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/querycmd"
	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/skillcmd"
)

func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCommand(connectioncmd.SystemDeps(), querycmd.SystemDeps())
	root.SetArgs(protectLeadingComment(args))
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	cmd, err := root.ExecuteC()
	code := exitcode.Of(err)
	if err != nil {
		fmt.Fprintln(stderr, err)
	}
	if code == exitcode.Usage {
		fmt.Fprint(stderr, cmd.UsageString())
	}
	return code
}

func newRootCommand(connections connectioncmd.Deps, queries querycmd.Deps) *cobra.Command {
	root := &cobra.Command{
		Use:               "dbguardian",
		Short:             "Checks SQL queries before they reach a database",
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		RunE: func(*cobra.Command, []string) error {
			return errors.New("a command is required")
		},
	}
	root.AddCommand(newCheckCommand(), hookcmd.New(), connectioncmd.New(connections), querycmd.New(queries), skillcmd.New())
	return root
}
