// Package e2e runs the dbguardian binary, built with the e2e tag, against the
// scripts in testdata. It runs only with DBGUARDIAN_E2E=1, and the postgres
// scripts need Docker.
package e2e

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

var (
	enabled = os.Getenv("DBGUARDIAN_E2E") == "1"
	binary  string
)

func TestMain(m *testing.M) {
	if !enabled {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "dbguardian-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, "dbguardian")
	build := exec.Command("go", "build", "-tags", "e2e", "-o", binary, "github.com/MarcosAlvesTJr/dbguardian/cmd/dbguardian")
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "cannot build dbguardian:", err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func requireE2E(t *testing.T) {
	if !enabled {
		t.Skip("set DBGUARDIAN_E2E=1 to run the end-to-end tests")
	}
}

func TestStatic(t *testing.T) {
	requireE2E(t)
	testscript.Run(t, params("testdata/static", nil))
}

func TestPostgres(t *testing.T) {
	requireE2E(t)
	host, port := startPostgres(t)
	testscript.Run(t, params("testdata/postgres", map[string]string{"PGHOST": host, "PGPORT": port}))
}

func params(dir string, vars map[string]string) testscript.Params {
	return testscript.Params{
		Dir: dir,
		Setup: func(env *testscript.Env) error {
			env.Setenv("PATH", filepath.Dir(binary)+string(os.PathListSeparator)+env.Getenv("PATH"))
			env.Setenv("DBGUARDIAN_CONFIG", filepath.Join(env.WorkDir, "config", "connections.toml"))
			env.Setenv("DBGUARDIAN_E2E_STORE", filepath.Join(env.WorkDir, "store.json"))
			for key, value := range vars {
				env.Setenv(key, value)
			}
			return nil
		},
		Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
			"exits": exits,
		},
	}
}

// passedEnv lists the variables exits passes on: testscript does not expose
// the whole script environment to custom commands.
var passedEnv = []string{
	"PATH", "HOME", "TMPDIR", "PGHOST", "PGPORT",
	"DBGUARDIAN_CONFIG", "DBGUARDIAN_E2E_STORE", "DBGUARDIAN_E2E_AUTH", "DBGUARDIAN_E2E_PASSWORD",
}

// exits runs dbguardian and checks its exit code, which exec cannot:
// "exits 3 dbguardian connection test acme".
func exits(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 || args[1] != "dbguardian" {
		ts.Fatalf("usage: exits <code> dbguardian [args...]")
	}
	want, err := strconv.Atoi(args[0])
	ts.Check(err)

	cmd := exec.Command(binary, args[2:]...)
	cmd.Dir = ts.MkAbs(".")
	for _, key := range passedEnv {
		if value := ts.Getenv(key); value != "" {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stdout, cmd.Stderr = ts.Stdout(), ts.Stderr()

	got := 0
	if err := cmd.Run(); err != nil {
		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			ts.Fatalf("cannot run dbguardian: %v", err)
		}
		got = exitErr.ExitCode()
	}
	if got != want {
		ts.Fatalf("dbguardian exited with %d, want %d", got, want)
	}
}

func startPostgres(t *testing.T) (host, port string) {
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:17-alpine",
		postgres.WithDatabase("app"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.WithInitScripts("testdata/init.sql"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("cannot start Postgres: %v", err)
	}
	dsn, err := ctr.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return u.Hostname(), u.Port()
}
