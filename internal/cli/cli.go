// Package cli defines the dbguardian commands and their exit codes.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

const (
	exitAllowed  = 0
	exitRejected = 1
	exitUsage    = 2
)

type rejectedError struct{ reason error }

func (e rejectedError) Error() string { return "rejected: " + e.reason.Error() }

func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCommand()
	root.SetArgs(protectLeadingComment(args))
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	cmd, err := root.ExecuteC()
	if err == nil {
		return exitAllowed
	}

	fmt.Fprintln(stderr, err)
	if _, ok := errors.AsType[rejectedError](err); ok {
		return exitRejected
	}
	fmt.Fprint(stderr, cmd.UsageString())
	return exitUsage
}

func newRootCommand() *cobra.Command {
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
	root.AddCommand(newCheckCommand(), newHookCommand())
	return root
}
