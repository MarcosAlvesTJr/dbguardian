// Package querycmd defines the dbguardian query command.
package querycmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
	"github.com/MarcosAlvesTJr/dbguardian/internal/policy"
	"github.com/MarcosAlvesTJr/dbguardian/internal/query"
)

// Deps are the parts of the command that touch the system, replaced in tests.
type Deps struct {
	store      connection.Store
	configPath func() (string, error)
	getwd      func() (string, error)
	run        func(ctx context.Context, s connection.Settings, stmt policy.Statement, commit bool, out io.Writer) (query.Result, error)
}

func SystemDeps() Deps {
	return Deps{
		store:      connection.SystemStore(),
		configPath: connection.ConfigPath,
		getwd:      os.Getwd,
		run:        query.Run,
	}
}

// New returns the query command.
func New(d Deps) *cobra.Command {
	var db string
	var commit bool
	cmd := &cobra.Command{
		Use:   "query [sql]",
		Short: "Run a statement through a stored connection and print CSV; reads stdin when no SQL is given",
		Long: `Run one statement through a stored connection and print its rows as CSV.

A write is rolled back unless --commit is given and it changes no more rows
than the connection allows. The summary on stderr says what changed, or would.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sql, err := readSQL(args, cmd.InOrStdin())
			if err != nil {
				return err
			}
			name, settings, err := resolve(d, db)
			if err != nil {
				return err
			}
			stmt, err := policy.Prepare(sql, query.PolicyOptions(settings.Level))
			if err != nil {
				return rejected(err, name, settings.Level)
			}
			result, err := d.run(cmd.Context(), settings, stmt, commit, cmd.OutOrStdout())
			if _, ok := errors.AsType[*query.CostError](err); ok {
				return rejected(err, name, settings.Level)
			}
			if _, ok := errors.AsType[*query.ChangeLimitError](err); ok {
				return rejected(err, name, settings.Level)
			}
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			if result.Cut != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "dbguardian:", result.Cut)
			}
			if result.Write != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "dbguardian:", result.Write.Summary())
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&db, "db", "", "connection name; defaults to the default connection of the current project")
	cmd.Flags().BoolVar(&commit, "commit", false, "apply a write instead of rolling it back, if it is within the changed-row limit")
	return cmd
}

// rejected names the connection and level after the first line of the reason.
func rejected(err error, name string, level connection.Level) error {
	first, rest, _ := strings.Cut(err.Error(), "\n")
	msg := fmt.Sprintf("%s (connection %s, level %s)", first, name, level)
	if rest != "" {
		msg += "\n" + rest
	}
	return exitcode.RejectedError{Reason: errors.New(msg)}
}

func resolve(d Deps, db string) (string, connection.Settings, error) {
	path, err := d.configPath()
	if err != nil {
		return "", connection.Settings{}, exitcode.FailedError{Err: err}
	}
	cfg, err := connection.LoadConfig(path)
	if err != nil {
		return "", connection.Settings{}, exitcode.FailedError{Err: err}
	}
	cwd, err := d.getwd()
	if err != nil {
		return "", connection.Settings{}, exitcode.FailedError{Err: err}
	}
	name, err := connection.Resolve(cfg, db, cwd)
	if err != nil {
		return "", connection.Settings{}, err
	}
	settings, err := d.store.Get(name)
	if err != nil {
		return "", connection.Settings{}, exitcode.FailedError{Err: err}
	}
	return name, settings, nil
}

func readSQL(args []string, stdin io.Reader) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("cannot read SQL from stdin: %w", err)
	}
	return string(data), nil
}
