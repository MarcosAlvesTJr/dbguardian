package querycmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbguardian/internal/cli/exitcode"
	"dbguardian/internal/connection"
	"dbguardian/internal/policy"
	"dbguardian/internal/query"
)

type fakeStore map[string]connection.Settings

func (s fakeStore) Get(name string) (connection.Settings, error) {
	if settings, ok := s[name]; ok {
		return settings, nil
	}
	return connection.Settings{}, fmt.Errorf("%s: %w", name, connection.ErrNotFound)
}
func (s fakeStore) Put(string, connection.Settings) error { return nil }
func (s fakeStore) Delete(string) error                   { return nil }

type harness struct {
	t       *testing.T
	store   fakeStore
	config  string
	cwd     string
	ran     []policy.Statement
	result  query.Result
	runErr  error
	runWith connection.Settings
}

func newHarness(t *testing.T) *harness {
	dir := t.TempDir()
	project := filepath.Join(dir, "acme")
	other := filepath.Join(dir, "other")
	for _, d := range []string{project, other} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	h := &harness{
		t:      t,
		config: filepath.Join(dir, "connections.toml"),
		cwd:    project,
		store: fakeStore{
			"acme":    {Database: "acme", Level: connection.LevelRead},
			"catalog": {Database: "acme", Level: connection.LevelSchema},
		},
	}
	cfg := connection.Config{Connections: map[string]connection.Profile{
		"acme":    {Environment: connection.EnvLocal, Projects: []string{project}, Default: true},
		"catalog": {Environment: connection.EnvLocal, Projects: []string{project}},
		"gone":    {Environment: connection.EnvLocal},
	}}
	if err := connection.SaveConfig(h.config, cfg); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *harness) run(stdin string, args ...string) (int, string, string) {
	h.t.Helper()
	d := Deps{
		store:      h.store,
		configPath: func() (string, error) { return h.config, nil },
		getwd:      func() (string, error) { return h.cwd, nil },
		run: func(_ context.Context, s connection.Settings, stmt policy.Statement, out io.Writer) (query.Result, error) {
			h.ran = append(h.ran, stmt)
			h.runWith = s
			fmt.Fprint(out, "id\n1\n")
			return h.result, h.runErr
		},
	}
	var stdout, stderr bytes.Buffer
	cmd := New(d)
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	err := cmd.Execute()
	if err != nil {
		fmt.Fprintln(&stderr, err)
	}
	return exitcode.Of(err), stdout.String(), stderr.String()
}

func TestQueryUsesTheProjectDefault(t *testing.T) {
	h := newHarness(t)
	code, stdout, stderr := h.run("", "select id from orders;")
	if code != 0 || stdout != "id\n1\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(h.ran) != 1 || h.ran[0].SQL != "SELECT id FROM orders" || h.runWith.Level != connection.LevelRead {
		t.Errorf("ran %+v with %+v", h.ran, h.runWith)
	}
}

func TestQueryReadsStdinAndHonorsDB(t *testing.T) {
	h := newHarness(t)
	h.cwd = t.TempDir()
	code, _, stderr := h.run("SELECT relname FROM pg_class", "--db", "catalog")
	if code != 0 || h.runWith.Level != connection.LevelSchema {
		t.Fatalf("exit %d, stderr %q, settings %+v", code, stderr, h.runWith)
	}
}

func TestQueryReportsCutOutput(t *testing.T) {
	h := newHarness(t)
	h.result = query.Result{Rows: 500, Cut: "output cut at 500 rows"}
	code, _, stderr := h.run("", "SELECT * FROM orders")
	if code != 0 || !strings.Contains(stderr, "dbguardian: output cut at 500 rows") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func TestQueryErrors(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(h *harness)
		args   []string
		code   int
		reason string
		ran    bool
	}{
		{"rejected by the level", nil, []string{"--db", "catalog", "SELECT * FROM public.orders"}, 1, "level schema", false},
		{"write statement", nil, []string{"DELETE FROM orders"}, 1, "connection acme, level read", false},
		{"no mapping", func(h *harness) { h.cwd = h.t.TempDir() }, []string{"SELECT 1"}, 2, "pass --db", false},
		{"unknown connection", nil, []string{"--db", "nope", "SELECT 1"}, 2, "unknown connection", false},
		{"settings missing", nil, []string{"--db", "gone", "SELECT 1"}, 3, "not found", false},
		{"database error", func(h *harness) { h.runErr = errors.New("SQL error 42P01") }, []string{"SELECT 1"}, 3, "42P01", true},
		{"over the cost limit", func(h *harness) {
			h.runErr = &query.CostError{Cost: 2_000_000, Limit: 100_000, Steps: []string{"Seq Scan on public.orders, cost 2,000,000, 9 rows"}}
		}, []string{"SELECT * FROM orders"}, 1, "over the limit of 100,000 (connection acme, level read)\nMost expensive steps, by the cost of the step alone:\n  Seq Scan on public.orders", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			if tc.setup != nil {
				tc.setup(h)
			}
			code, _, stderr := h.run("", tc.args...)
			if code != tc.code || !strings.Contains(stderr, tc.reason) {
				t.Errorf("exit %d, stderr %q; want %d and %q", code, stderr, tc.code, tc.reason)
			}
			if ran := len(h.ran) > 0; ran != tc.ran {
				t.Errorf("query ran = %v, want %v", ran, tc.ran)
			}
		})
	}
}
