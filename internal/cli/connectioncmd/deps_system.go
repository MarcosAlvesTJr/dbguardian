//go:build !e2e

package connectioncmd

import (
	"os"

	"dbguardian/internal/auth"
	"dbguardian/internal/connection"
	"dbguardian/internal/database"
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
