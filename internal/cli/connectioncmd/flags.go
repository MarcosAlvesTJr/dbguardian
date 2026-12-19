package connectioncmd

import (
	"errors"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

type connectionFlags struct {
	host, database, user, sslmode     string
	port                              int
	level, environment, description   string
	projects, addProjects, rmProjects []string
	isDefault                         bool
	timeout                           time.Duration
	maxRows, maxChangedRows           int
	maxCost                           float64
}

func (f *connectionFlags) register(cmd *cobra.Command, forAdd bool) {
	fs := cmd.Flags()
	fs.StringVar(&f.host, "host", "localhost", "database host")
	fs.IntVar(&f.port, "port", 5432, "database port")
	fs.StringVar(&f.database, "database", "", "database name")
	fs.StringVar(&f.user, "user", "", "database role")
	fs.StringVar(&f.sslmode, "sslmode", "prefer", "disable, allow, prefer, require, verify-ca or verify-full")
	fs.StringVar(&f.level, "level", "read", "schema, read, analyze, write or ddl")
	fs.StringVar(&f.environment, "env", "local", "local, staging or production")
	fs.StringVar(&f.description, "description", "", "what the database is")
	fs.BoolVar(&f.isDefault, "default", false, "use this connection when a query in its projects has no --db")
	fs.DurationVar(&f.timeout, "timeout", 0, "statement timeout; 0 uses the level default")
	fs.IntVar(&f.maxRows, "max-rows", 0, "rows returned; 0 uses the level default")
	fs.IntVar(&f.maxChangedRows, "max-changed-rows", 0, "rows a write may change; 0 uses the level default")
	fs.Float64Var(&f.maxCost, "max-cost", 0, "highest planner cost estimate a query may have; 0 uses the level default")
	if forAdd {
		fs.StringSliceVar(&f.projects, "project", nil, "project folder that uses this connection (repeatable)")
		_ = cmd.MarkFlagRequired("database")
		_ = cmd.MarkFlagRequired("user")
	} else {
		fs.StringSliceVar(&f.addProjects, "add-project", nil, "project folder to add (repeatable)")
		fs.StringSliceVar(&f.rmProjects, "remove-project", nil, "project folder to remove (repeatable)")
	}
}

// apply copies the flags that were given into settings and profile. For add,
// every flag counts, including defaults.
func (f *connectionFlags) apply(cmd *cobra.Command, s *connection.Settings, p *connection.Profile, cwd string, all bool) error {
	given := func(name string) bool { return all || cmd.Flags().Changed(name) }
	if given("host") {
		s.Host = f.host
	}
	if given("port") {
		s.Port = f.port
	}
	if given("database") {
		s.Database = f.database
	}
	if given("user") {
		s.User = f.user
	}
	if given("sslmode") {
		if err := connection.ValidateSSLMode(f.sslmode); err != nil {
			return err
		}
		s.SSLMode = f.sslmode
	}
	if given("level") {
		level, err := connection.ParseLevel(f.level)
		if err != nil {
			return err
		}
		s.Level = level
	}
	p.Level = s.Level
	if given("env") {
		env, err := connection.ParseEnvironment(f.environment)
		if err != nil {
			return err
		}
		p.Environment = env
	}
	if given("description") {
		p.Description = f.description
	}
	if given("default") {
		p.Default = f.isDefault
	}
	if given("timeout") {
		s.Limits.Timeout = f.timeout
	}
	if given("max-rows") {
		s.Limits.MaxRows = f.maxRows
	}
	if given("max-changed-rows") {
		s.Limits.MaxChangedRows = f.maxChangedRows
	}
	if given("max-cost") {
		s.Limits.MaxCost = f.maxCost
	}
	if s.Limits.Timeout < 0 || s.Limits.MaxRows < 0 || s.Limits.MaxChangedRows < 0 || s.Limits.MaxCost < 0 {
		return errors.New("limits cannot be negative")
	}

	for _, project := range append(f.projects, f.addProjects...) {
		path, err := connection.NormalizeProject(project, cwd)
		if err != nil {
			return err
		}
		if !slices.Contains(p.Projects, path) {
			p.Projects = append(p.Projects, path)
		}
	}
	for _, project := range f.rmProjects {
		path, err := connection.NormalizeProject(project, cwd)
		if err != nil {
			return err
		}
		p.Projects = slices.DeleteFunc(p.Projects, func(existing string) bool { return existing == path })
	}
	return nil
}
