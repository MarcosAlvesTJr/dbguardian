package connectioncmd

import (
	"fmt"
	"strings"

	"github.com/MarcosAlvesTJr/dbguardian/internal/cli/exitcode"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

// save writes the Keychain first: a config entry without settings would be a
// connection that cannot be used.
func save(d Deps, name string, s *connection.Settings, path string, cfg connection.Config) error {
	if err := d.store.Put(name, *s); err != nil {
		return exitcode.FailedError{Err: err}
	}
	if err := connection.SaveConfig(path, cfg); err != nil {
		return exitcode.FailedError{Err: err}
	}
	return nil
}

func loadConfig(d Deps) (connection.Config, string, error) {
	path, err := d.configPath()
	if err != nil {
		return connection.Config{}, "", exitcode.FailedError{Err: err}
	}
	cfg, err := connection.LoadConfig(path)
	if err != nil {
		return connection.Config{}, "", exitcode.FailedError{Err: err}
	}
	return cfg, path, nil
}

func unknownConnection(name string, cfg connection.Config) error {
	return fmt.Errorf("unknown connection %q; known connections: %s", name, strings.Join(cfg.Names(), ", "))
}
