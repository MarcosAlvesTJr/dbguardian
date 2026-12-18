package connection

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSettingsURLEscapesCredentials(t *testing.T) {
	s := Settings{Host: "db.local", Port: 5433, Database: "app db", User: "ro@team", Password: "p@ss:w/rd?", SSLMode: "require"}
	got := s.URL()
	for _, want := range []string{"postgres://ro%40team:p%40ss%3Aw%2Frd%3F@db.local:5433/app%20db?", "sslmode=require", "connect_timeout=5"} {
		if !strings.Contains(got, want) {
			t.Errorf("URL() = %q, want it to contain %q", got, want)
		}
	}
}

func TestParseLevelAndEnvironment(t *testing.T) {
	if l, err := ParseLevel("analyze"); err != nil || l != LevelAnalyze {
		t.Errorf("ParseLevel(analyze) = %v, %v", l, err)
	}
	if _, err := ParseLevel("admin"); err == nil {
		t.Error("ParseLevel(admin) accepted an unknown level")
	}
	if _, err := ParseEnvironment("prod"); err == nil {
		t.Error("ParseEnvironment(prod) accepted an unknown environment")
	}
	if !LevelWrite.Writes() || !LevelDDL.Writes() || LevelAnalyze.Writes() {
		t.Error("Writes() is wrong")
	}
}

func TestValidateName(t *testing.T) {
	for _, name := range []string{"acme-local", "a", "db_2"} {
		if err := ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q) = %v", name, err)
		}
	}
	for _, name := range []string{"", "Acme", "-x", "a b", "a/b", strings.Repeat("a", 64)} {
		if ValidateName(name) == nil {
			t.Errorf("ValidateName(%q) accepted an invalid name", name)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "connections.toml")
	cfg, err := LoadConfig(path)
	if err != nil || len(cfg.Connections) != 0 {
		t.Fatalf("LoadConfig(missing) = %v, %v", cfg, err)
	}
	cfg.Connections["acme"] = Profile{Description: "Acme", Environment: EnvLocal, Level: LevelRead, Projects: []string{"/p"}, Default: true}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config permissions = %v, want 0600", info.Mode().Perm())
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	got := loaded.Connections["acme"]
	if got.Description != "Acme" || got.Level != LevelRead || !got.Default || len(got.Projects) != 1 {
		t.Errorf("loaded profile = %+v", got)
	}
}

func TestConfigValidate(t *testing.T) {
	cases := []struct {
		name   string
		cfg    Config
		reason string
	}{
		{"valid", Config{Connections: map[string]Profile{
			"a": {Environment: EnvLocal, Projects: []string{"/p"}, Default: true},
			"b": {Environment: EnvProduction, Projects: []string{"/p"}},
		}}, ""},
		{"production default", Config{Connections: map[string]Profile{
			"prod": {Environment: EnvProduction, Projects: []string{"/p"}, Default: true},
		}}, "production connection cannot be a default"},
		{"default without project", Config{Connections: map[string]Profile{
			"a": {Environment: EnvLocal, Default: true},
		}}, "needs at least one project"},
		{"two defaults for one project", Config{Connections: map[string]Profile{
			"a": {Environment: EnvLocal, Projects: []string{"/p"}, Default: true},
			"b": {Environment: EnvStaging, Projects: []string{"/p"}, Default: true},
		}}, "both the default"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.reason == "" {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("Validate() = %v, want %q", err, tc.reason)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	root := t.TempDir()
	acme := filepath.Join(root, "acme")
	api := filepath.Join(acme, "api")
	other := filepath.Join(root, "other")
	for _, dir := range []string{api, other} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{Connections: map[string]Profile{
		"acme-local":   {Environment: EnvLocal, Projects: []string{acme}, Default: true},
		"acme-staging": {Environment: EnvStaging, Projects: []string{acme}},
		"api-prod":     {Environment: EnvProduction, Projects: []string{api}, Default: true},
		"api-local":    {Environment: EnvLocal, Projects: []string{api}},
	}}

	cases := []struct {
		name, explicit, dir, want, reason string
	}{
		{"explicit", "acme-staging", other, "acme-staging", ""},
		{"explicit unknown", "nope", acme, "", "unknown connection"},
		{"project default", "", acme, "acme-local", ""},
		{"subfolder of project", "", filepath.Join(acme, "web"), "acme-local", ""},
		{"deeper project wins and production is never the default", "", api, "", "api-local, api-prod"},
		{"no mapping", "", other, "", "no connection is mapped"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(cfg, tc.explicit, tc.dir)
			if tc.reason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.reason) {
					t.Fatalf("Resolve() = %q, %v, want error %q", got, err, tc.reason)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("Resolve() = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestResolveFollowsSymlinks(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	link := filepath.Join(root, "link")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(project, link); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Connections: map[string]Profile{"a": {Environment: EnvLocal, Projects: []string{project}, Default: true}}}
	if got, err := Resolve(cfg, "", link); err != nil || got != "a" {
		t.Fatalf("Resolve(symlink) = %q, %v", got, err)
	}
}

func TestNormalizeProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "app"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := NormalizeProject("app", dir)
	if err != nil || got != canonical(filepath.Join(dir, "app")) {
		t.Errorf("NormalizeProject(relative) = %q, %v", got, err)
	}
	if _, err := NormalizeProject("missing", dir); err == nil {
		t.Error("NormalizeProject accepted a missing folder")
	}
	home, _ := os.UserHomeDir()
	if got, err := NormalizeProject("~", dir); err != nil || got != canonical(home) {
		t.Errorf("NormalizeProject(~) = %q, %v", got, err)
	}
}

func TestCheckRole(t *testing.T) {
	cases := []struct {
		name     string
		level    Level
		role     Role
		warnings int
		reason   string
	}{
		{"read-only role for read", LevelRead, Role{Name: "ro"}, 0, ""},
		{"superuser for read", LevelRead, Role{Name: "pg", Superuser: true}, 0, "superuser"},
		{"superuser for schema", LevelSchema, Role{Name: "pg", Superuser: true}, 0, "superuser"},
		{"writer for analyze", LevelAnalyze, Role{Name: "app", CanWrite: true}, 1, ""},
		{"creator for read", LevelRead, Role{Name: "app", CanCreate: true}, 1, ""},
		{"writer for write", LevelWrite, Role{Name: "app", CanWrite: true}, 0, ""},
		{"read-only role for write", LevelWrite, Role{Name: "ro"}, 0, "cannot write"},
		{"writer without create for ddl", LevelDDL, Role{Name: "app", CanWrite: true}, 0, "cannot create"},
		{"owner for ddl", LevelDDL, Role{Name: "app", CanWrite: true, CanCreate: true}, 0, ""},
		{"superuser for ddl", LevelDDL, Role{Name: "pg", Superuser: true}, 1, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warnings, err := CheckRole(tc.level, tc.role)
			if tc.reason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.reason) {
					t.Fatalf("CheckRole() = %v, want %q", err, tc.reason)
				}
				return
			}
			if err != nil {
				t.Fatalf("CheckRole() = %v", err)
			}
			if len(warnings) != tc.warnings {
				t.Errorf("warnings = %v, want %d", warnings, tc.warnings)
			}
		})
	}
}

func TestEffectiveLimits(t *testing.T) {
	s := Settings{Level: LevelAnalyze}
	if got := s.EffectiveLimits(); got.Timeout != 60*time.Second || got.MaxRows != 5000 || got.MaxChangedRows != 0 || got.MaxCost != 10_000_000 {
		t.Errorf("analyze defaults = %+v", got)
	}
	s = Settings{Level: LevelWrite, Limits: Limits{MaxRows: 20, MaxCost: 500}}
	if got := s.EffectiveLimits(); got.Timeout != 10*time.Second || got.MaxRows != 20 || got.MaxChangedRows != 100 || got.MaxCost != 500 {
		t.Errorf("write with max rows 20 = %+v", got)
	}
}
