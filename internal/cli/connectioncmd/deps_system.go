//go:build !e2e

package connectioncmd

import (
	"os"

	"github.com/MarcosAlvesTJr/dbguardian/internal/auth"
	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
	"github.com/MarcosAlvesTJr/dbguardian/internal/database"
)

func SystemDeps() Deps {
	return Deps{
		store:        connection.SystemStore(),
		configPath:   connection.ConfigPath,
		authenticate: auth.Authenticate,
		inspectRole:  database.InspectRole,
		readPassword: readPasswordFromTerminal,
		getwd:        os.Getwd,
	}
}
