//go:build e2e

package connectioncmd

import (
	"errors"
	"os"

	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
	"github.com/MarcosAlvesTJr/dbguardian/internal/database"
)

// SystemDeps of the e2e build replace Touch ID, the Keychain and the terminal
// prompt, which need a person, with environment variables. A binary built with
// this tag lets anyone skip them: never install it.
func SystemDeps() Deps {
	return Deps{
		store:      connection.SystemStore(),
		configPath: connection.ConfigPath,
		authenticate: func(string) error {
			if os.Getenv("DBGUARDIAN_E2E_AUTH") == "deny" {
				return errors.New("authentication canceled")
			}
			return nil
		},
		inspectRole: database.InspectRole,
		readPassword: func(string) (string, error) {
			password, ok := os.LookupEnv("DBGUARDIAN_E2E_PASSWORD")
			if !ok {
				return "", errors.New("no terminal to ask for the password: run this command yourself in a terminal")
			}
			return password, nil
		},
		getwd: os.Getwd,
	}
}
