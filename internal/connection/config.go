package connection

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

// Profile is the part of a connection that is safe for Claude to read and
// change: none of it can widen what a query may do.
type Profile struct {
	Description string      `toml:"description,omitempty"`
	Environment Environment `toml:"environment"`
	// Level is a copy for display. The Keychain holds the level a query uses.
	Level    Level    `toml:"level"`
	Projects []string `toml:"projects,omitempty"`
	Default  bool     `toml:"default,omitempty"`
}

type Config struct {
	Connections map[string]Profile `toml:"connections"`
}

// ConfigPath returns the config file path: $DBGUARDIAN_CONFIG, or
// connections.toml under $XDG_CONFIG_HOME or ~/.config.
func ConfigPath() (string, error) {
	if p := os.Getenv("DBGUARDIAN_CONFIG"); p != "" {
		return p, nil
	}
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "dbguardian", "connections.toml"), nil
}

// LoadConfig reads the config file. A missing file is an empty config.
func LoadConfig(path string) (Config, error) {
	cfg := Config{Connections: map[string]Profile{}}
	_, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if cfg.Connections == nil {
		cfg.Connections = map[string]Profile{}
	}
	return cfg, nil
}

// SaveConfig writes the config through a temporary file, so a failed write
// leaves the previous file intact.
func SaveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".connections-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := toml.NewEncoder(tmp).Encode(cfg); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Validate checks the rules that span connections.
func (c Config) Validate() error {
	defaults := map[string]string{}
	for _, name := range c.Names() {
		p := c.Connections[name]
		if !p.Default {
			continue
		}
		if p.Environment == EnvProduction {
			return fmt.Errorf("connection %s: a production connection cannot be a default", name)
		}
		if len(p.Projects) == 0 {
			return fmt.Errorf("connection %s: a default needs at least one project", name)
		}
		for _, project := range p.Projects {
			if other, ok := defaults[project]; ok {
				return fmt.Errorf("connections %s and %s are both the default for %s", other, name, project)
			}
			defaults[project] = name
		}
	}
	return nil
}

// Names returns the connection names in sorted order.
func (c Config) Names() []string {
	names := make([]string, 0, len(c.Connections))
	for name := range c.Connections {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
