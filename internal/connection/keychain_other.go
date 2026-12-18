//go:build !darwin

package connection

import "errors"

type KeychainStore struct {
	Service string
}

var errNoKeychain = errors.New("connections need the macOS Keychain")

func (KeychainStore) Get(string) (Settings, error) { return Settings{}, errNoKeychain }
func (KeychainStore) Put(string, Settings) error   { return errNoKeychain }
func (KeychainStore) Delete(string) error          { return errNoKeychain }
