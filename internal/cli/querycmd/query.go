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

	"dbguardian/internal/cli/exitcode"
	"dbguardian/internal/connection"
	"dbguardian/internal/policy"
	"dbguardian/internal/query"
)

// Deps are the parts of the command that touch the system, replaced in tests.
type Deps struct {
	store      connection.Store
	configPath func() (string, error)
	getwd      func() (string, error)
	run        func(ctx context.Context, s connection.Settings, stmt policy.Statement, out io.Writer) (query.Result, error)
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
	cmd := &cobra.Command{
		Use:   "query [sql]",
		Short: "Run a query through a stored connection and print CSV; reads stdin when no SQL is given",
		Args:  cobra.MaximumNArgs(1),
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
				return exitcode.RejectedError{Reason: fmt.Errorf("%w (connection %s, level %s)", err, name, settings.Level)}
			}
			result, err := d.run(cmd.Context(), settings, stmt, cmd.OutOrStdout())
			if costErr, ok := errors.AsType[*query.CostError](err); ok {
				summary, details, _ := strings.Cut(costErr.Error(), "\n")
				return exitcode.RejectedError{Reason: fmt.Errorf("%s (connection %s, level %s)\n%s", summary, name, settings.Level, details)}
			}
			if err != nil {
				return exitcode.FailedError{Err: err}
			}
			if result.Cut != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "dbguardian:", result.Cut)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&db, "db", "", "connection name; defaults to the default connection of the current project")
	return cmd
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
