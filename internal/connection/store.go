package connection

import "errors"

var (
	ErrNotFound     = errors.New("connection settings not found in the Keychain")
	ErrAccessDenied = errors.New("Keychain access was denied")
)

// Store keeps connection settings where Claude cannot read or change them.
type Store interface {
	Get(name string) (Settings, error)
	Put(name string, s Settings) error
	Delete(name string) error
}
