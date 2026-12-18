package connectioncmd

import (
	"context"
	"os"

	"dbguardian/internal/auth"
	"dbguardian/internal/connection"
	"dbguardian/internal/database"
)

// Deps are the parts of the commands that touch the system, replaced in tests.
type Deps struct {
	store        connection.Store
	configPath   func() (string, error)
	authenticate func(reason string) error
	inspectRole  func(ctx context.Context, s connection.Settings) (connection.Role, error)
	readPassword func(prompt string) (string, error)
	getwd        func() (string, error)
}

func SystemDeps() Deps {
	return Deps{
		store:        connection.KeychainStore{Service: "dbguardian"},
		configPath:   connection.ConfigPath,
		authenticate: auth.Authenticate,
		inspectRole:  database.InspectRole,
		readPassword: readPasswordFromTerminal,
		getwd:        os.Getwd,
	}
}
