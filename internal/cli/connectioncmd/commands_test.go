package connectioncmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

type fakeStore struct {
	items map[string]connection.Settings
	err   error
}

func (s *fakeStore) Get(name string) (connection.Settings, error) {
	if s.err != nil {
		return connection.Settings{}, s.err
	}
	item, ok := s.items[name]
	if !ok {
		return connection.Settings{}, connection.ErrNotFound
	}
	return item, nil
}

func (s *fakeStore) Put(name string, settings connection.Settings) error {
	if s.err != nil {
		return s.err
	}
	s.items[name] = settings
	return nil
}

func (s *fakeStore) Delete(name string) error {
	if _, ok := s.items[name]; !ok {
		return connection.ErrNotFound
	}
	delete(s.items, name)
	return nil
}

type harness struct {
	t          *testing.T
	store      *fakeStore
	configPath string
	cwd        string
	project    string
	authCalls  []string
	authErr    error
	role       connection.Role
	roleErr    error
	inspected  []connection.Settings
	password   string
	passErr    error
	prompts    []string
}

func newHarness(t *testing.T) *harness {
	dir := t.TempDir()
	project := filepath.Join(dir, "acme")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	return &harness{
		t:          t,
		store:      &fakeStore{items: map[string]connection.Settings{}},
		configPath: filepath.Join(dir, "config", "connections.toml"),
		cwd:        project,
		project:    project,
		role:       connection.Role{Name: "acme_ro", ServerVersion: "17.2"},
		password:   "secret",
	}
}

func (h *harness) deps() Deps {
	return Deps{
		store:      h.store,
		configPath: func() (string, error) { return h.configPath, nil },
		authenticate: func(reason string) error {
			h.authCalls = append(h.authCalls, reason)
			return h.authErr
		},
		inspectRole: func(_ context.Context, s connection.Settings) (connection.Role, error) {
			h.inspected = append(h.inspected, s)
			return h.role, h.roleErr
		},
		readPassword: func(prompt string) (string, error) {
			h.prompts = append(h.prompts, prompt)
			return h.password, h.passErr
		},
		getwd: func() (string, error) { return h.cwd, nil },
	}
}

func (h *harness) run(args ...string) (int, string, string) {
	h.t.Helper()
	if len(args) == 0 || args[0] != "connection" {
		h.t.Fatalf("run expects a connection command, got %v", args)
	}
	var stdout, stderr bytes.Buffer
	cmd := New(h.deps())
	cmd.SetArgs(args[1:])
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	err := cmd.Execute()
	if err != nil {
		fmt.Fprintln(&stderr, err)
	}
	return exitcode.Of(err), stdout.String(), stderr.String()
}

func (h *harness) config() connection.Config {
	h.t.Helper()
	cfg, err := connection.LoadConfig(h.configPath)
	if err != nil {
		h.t.Fatal(err)
	}
	return cfg
}

func (h *harness) mustAdd(args ...string) {
	h.t.Helper()
	if code, _, stderr := h.run(append([]string{"connection", "add"}, args...)...); code != 0 {
		h.t.Fatalf("add failed with %d: %s", code, stderr)
	}
}

func TestConnectionAdd(t *testing.T) {
	h := newHarness(t)
	code, stdout, stderr := h.run("connection", "add", "acme-local", "--database", "acme", "--user", "acme_ro",
		"--port", "5433", "--description", "Acme app", "--project", ".", "--default", "--timeout", "30s", "--max-rows", "1000", "--max-cost", "2500")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "added connection acme-local with level read") {
		t.Errorf("stdout = %q", stdout)
	}
	if len(h.authCalls) != 1 || !strings.Contains(h.authCalls[0], "acme-local") {
		t.Errorf("auth calls = %v", h.authCalls)
	}

	s := h.store.items["acme-local"]
	if s.Host != "localhost" || s.Port != 5433 || s.Database != "acme" || s.User != "acme_ro" ||
		s.Password != "secret" || s.SSLMode != "prefer" || s.Level != connection.LevelRead ||
		s.Limits.Timeout.String() != "30s" || s.Limits.MaxRows != 1000 || s.Limits.MaxCost != 2500 {
		t.Errorf("stored settings = %+v", s)
	}
	if len(h.inspected) != 1 || h.inspected[0].Password != "secret" {
		t.Errorf("role was not inspected with the new settings: %+v", h.inspected)
	}

	p := h.config().Connections["acme-local"]
	if p.Description != "Acme app" || p.Environment != connection.EnvLocal || p.Level != connection.LevelRead ||
		!p.Default || len(p.Projects) != 1 {
		t.Errorf("profile = %+v", p)
	}
	data, err := os.ReadFile(h.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret") || strings.Contains(string(data), "acme_ro") {
		t.Errorf("config file contains settings that belong in the Keychain:\n%s", data)
	}
}

func TestConnectionAddRejections(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(h *harness)
		args   []string
		code   int
		reason string
		auth   bool
	}{
		{"missing database", nil, []string{"x", "--user", "u"}, 2, `"database" not set`, false},
		{"invalid name", nil, []string{"Bad Name", "--database", "d", "--user", "u"}, 2, "invalid connection name", false},
		{"invalid level", nil, []string{"x", "--database", "d", "--user", "u", "--level", "admin"}, 2, "unknown level", false},
		{"invalid sslmode", nil, []string{"x", "--database", "d", "--user", "u", "--sslmode", "on"}, 2, "unknown sslmode", false},
		{"production default", nil, []string{"x", "--database", "d", "--user", "u", "--env", "production", "--project", ".", "--default"}, 2, "production connection cannot be a default", false},
		{"missing project folder", nil, []string{"x", "--database", "d", "--user", "u", "--project", "nope"}, 2, "project folder", false},
		{"duplicate", func(h *harness) { h.mustAdd("x", "--database", "d", "--user", "u") }, []string{"x", "--database", "d", "--user", "u"}, 2, "already exists", false},
		{"authentication refused", func(h *harness) { h.authErr = errors.New("canceled") }, []string{"x", "--database", "d", "--user", "u"}, 1, "canceled", true},
		{"no terminal for the password", func(h *harness) { h.passErr = errors.New("no terminal") }, []string{"x", "--database", "d", "--user", "u"}, 3, "no terminal", true},
		{"superuser for read", func(h *harness) { h.role.Superuser = true }, []string{"x", "--database", "d", "--user", "u"}, 1, "superuser", true},
		{"read-only role for write", nil, []string{"x", "--database", "d", "--user", "u", "--level", "write"}, 1, "cannot write", true},
		{"database unreachable", func(h *harness) { h.roleErr = errors.New("connection refused") }, []string{"x", "--database", "d", "--user", "u"}, 3, "connection refused", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			if tc.setup != nil {
				tc.setup(h)
			}
			before := len(h.authCalls)
			code, _, stderr := h.run(append([]string{"connection", "add"}, tc.args...)...)
			if code != tc.code {
				t.Fatalf("exit %d, want %d: %s", code, tc.code, stderr)
			}
			if !strings.Contains(stderr, tc.reason) {
				t.Errorf("stderr = %q, want %q", stderr, tc.reason)
			}
			if asked := len(h.authCalls) > before; asked != tc.auth {
				t.Errorf("Touch ID asked = %v, want %v", asked, tc.auth)
			}
			if tc.name != "duplicate" && len(h.store.items) != 0 {
				t.Errorf("settings were saved: %v", h.store.items)
			}
		})
	}
}

func TestConnectionAddWarnsAboutWritableRole(t *testing.T) {
	h := newHarness(t)
	h.role.CanWrite = true
	code, _, stderr := h.run("connection", "add", "x", "--database", "d", "--user", "u")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "warning: role acme_ro can change data") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestConnectionList(t *testing.T) {
	h := newHarness(t)
	code, stdout, _ := h.run("connection", "list")
	if code != 0 || !strings.Contains(stdout, "no connections") {
		t.Fatalf("empty list: %d %q", code, stdout)
	}

	h.mustAdd("acme-local", "--database", "acme", "--user", "u", "--project", ".", "--default", "--description", "Acme")
	h.mustAdd("other", "--database", "o", "--user", "u", "--level", "schema")
	h.store.err = errors.New("the Keychain must not be read")
	code, stdout, stderr := h.run("connection", "list")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 3 {
		t.Fatalf("list = %q", stdout)
	}
	if !strings.HasPrefix(lines[1], "*") || !strings.Contains(lines[1], "acme-local") || !strings.Contains(lines[1], "yes") || !strings.Contains(lines[1], "Acme") {
		t.Errorf("acme-local line = %q", lines[1])
	}
	if strings.HasPrefix(lines[2], "*") || !strings.Contains(lines[2], "schema") {
		t.Errorf("other line = %q", lines[2])
	}
}

func TestConnectionEdit(t *testing.T) {
	h := newHarness(t)
	h.mustAdd("acme", "--database", "acme", "--user", "u")
	inspections := len(h.inspected)

	code, _, stderr := h.run("connection", "edit", "acme", "--description", "new", "--add-project", ".", "--default")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if len(h.inspected) != inspections {
		t.Error("the role was checked for a change that does not need it")
	}
	p := h.config().Connections["acme"]
	if p.Description != "new" || !p.Default || len(p.Projects) != 1 {
		t.Errorf("profile = %+v", p)
	}

	h.role.CanWrite = true
	code, _, stderr = h.run("connection", "edit", "acme", "--level", "write", "--max-changed-rows", "10")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if len(h.inspected) != inspections+1 {
		t.Error("changing the level did not check the role")
	}
	if s := h.store.items["acme"]; s.Level != connection.LevelWrite || s.Limits.MaxChangedRows != 10 || s.Password != "secret" {
		t.Errorf("settings = %+v", s)
	}
	if h.config().Connections["acme"].Level != connection.LevelWrite {
		t.Error("the display copy of the level was not updated")
	}

	code, _, _ = h.run("connection", "edit", "acme", "--remove-project", ".")
	if code != 2 {
		t.Errorf("removing the only project of a default: exit %d, want 2", code)
	}
}

func TestConnectionEditAsksForThePassword(t *testing.T) {
	cases := []struct {
		name string
		args []string
		asks bool
	}{
		{"user", []string{"--user", "other"}, true},
		{"host", []string{"--host", "db.internal"}, true},
		{"port", []string{"--port", "5433"}, false},
		{"database", []string{"--database", "other"}, false},
		{"level", []string{"--level", "schema"}, false},
		{"description", []string{"--description", "x"}, false},
		{"same user", []string{"--user", "u"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.mustAdd("acme", "--database", "acme", "--user", "u")
			h.prompts = nil
			h.password = "new-secret"

			code, _, stderr := h.run(append([]string{"connection", "edit", "acme"}, tc.args...)...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			asked := len(h.prompts) == 1
			if asked != tc.asks {
				t.Fatalf("asked for the password: %v, want %v (prompts %q)", asked, tc.asks, h.prompts)
			}
			want := "secret"
			if tc.asks {
				want = "new-secret"
			}
			if got := h.store.items["acme"].Password; got != want {
				t.Errorf("stored password = %q, want %q", got, want)
			}
			if tc.asks && h.inspected[len(h.inspected)-1].Password != "new-secret" {
				t.Error("the role check did not use the new password")
			}
		})
	}
}

func TestConnectionEditWithoutATerminalSavesNothing(t *testing.T) {
	h := newHarness(t)
	h.mustAdd("acme", "--database", "acme", "--user", "u")
	h.passErr = errors.New("no terminal to ask for the password")

	code, _, stderr := h.run("connection", "edit", "acme", "--user", "other")
	if code != 3 || !strings.Contains(stderr, "no terminal") {
		t.Errorf("exit %d, %q; want 3 and the terminal error", code, stderr)
	}
	if s := h.store.items["acme"]; s.User != "u" || s.Password != "secret" {
		t.Errorf("settings = %+v, want them unchanged", s)
	}
}

func TestConnectionEditRejections(t *testing.T) {
	h := newHarness(t)
	h.mustAdd("acme", "--database", "acme", "--user", "u")
	authCalls := len(h.authCalls)

	if code, _, stderr := h.run("connection", "edit", "acme"); code != 2 || !strings.Contains(stderr, "nothing to change") {
		t.Errorf("no options: exit %d, %q", code, stderr)
	}
	if code, _, stderr := h.run("connection", "edit", "nope", "--description", "x"); code != 2 || !strings.Contains(stderr, "unknown connection") {
		t.Errorf("unknown: exit %d, %q", code, stderr)
	}
	if len(h.authCalls) != authCalls {
		t.Error("Touch ID was asked for an invalid edit")
	}

	h.role.Superuser = true
	if code, _, stderr := h.run("connection", "edit", "acme", "--user", "postgres"); code != 1 || !strings.Contains(stderr, "superuser") {
		t.Errorf("superuser: exit %d, %q", code, stderr)
	}
	if h.store.items["acme"].User != "u" {
		t.Error("a refused edit was saved")
	}

	h.authErr = errors.New("canceled")
	if code, _, _ := h.run("connection", "edit", "acme", "--description", "x"); code != 1 {
		t.Errorf("refused Touch ID: exit %d, want 1", code)
	}
	if h.config().Connections["acme"].Description != "" {
		t.Error("an edit without Touch ID was saved")
	}
}

func TestConnectionSetPassword(t *testing.T) {
	h := newHarness(t)
	h.mustAdd("acme", "--database", "acme", "--user", "u")
	h.password = "rotated"
	code, _, stderr := h.run("connection", "set-password", "acme")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if h.store.items["acme"].Password != "rotated" {
		t.Error("password was not changed")
	}
	if last := h.inspected[len(h.inspected)-1]; last.Password != "rotated" {
		t.Error("the new password was not tested")
	}
}

func TestConnectionRemove(t *testing.T) {
	h := newHarness(t)
	h.mustAdd("acme", "--database", "acme", "--user", "u")
	code, _, stderr := h.run("connection", "remove", "acme")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, ok := h.store.items["acme"]; ok {
		t.Error("Keychain entry was not removed")
	}
	if _, ok := h.config().Connections["acme"]; ok {
		t.Error("config entry was not removed")
	}
}

func TestConnectionTest(t *testing.T) {
	h := newHarness(t)
	h.mustAdd("acme", "--database", "acme", "--user", "u")
	code, stdout, stderr := h.run("connection", "test", "acme")
	if code != 0 || !strings.Contains(stdout, "works with level read") {
		t.Fatalf("exit %d: %q %q", code, stdout, stderr)
	}

	cfg := h.config()
	p := cfg.Connections["acme"]
	p.Level = connection.LevelDDL
	cfg.Connections["acme"] = p
	if err := connection.SaveConfig(h.configPath, cfg); err != nil {
		t.Fatal(err)
	}
	_, _, stderr = h.run("connection", "test", "acme")
	if !strings.Contains(stderr, "the Keychain says read") {
		t.Errorf("a level changed in the config file was not reported: %q", stderr)
	}

	h.store.err = connection.ErrAccessDenied
	if code, _, stderr := h.run("connection", "test", "acme"); code != 3 || !strings.Contains(stderr, "Keychain access was denied") {
		t.Errorf("denied Keychain: exit %d, %q", code, stderr)
	}
}
