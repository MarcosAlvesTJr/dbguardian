package connectioncmd

import (
	"context"

	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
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
