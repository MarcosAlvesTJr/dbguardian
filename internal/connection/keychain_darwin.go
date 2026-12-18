package connection

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/keybase/go-keychain"
)

// errUserCanceled is errSecUserCanceled: someone clicked Deny in the Keychain dialog.
const errUserCanceled = keychain.Error(-128)

// KeychainStore keeps settings in the login keychain. Only the binary that
// wrote an item can read it without a macOS dialog.
type KeychainStore struct {
	Service string
}

func (k KeychainStore) Get(name string) (Settings, error) {
	data, err := keychain.GetGenericPassword(k.Service, name, "", "")
	if err != nil {
		return Settings{}, keychainError(name, err)
	}
	if data == nil {
		return Settings{}, fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, fmt.Errorf("%s: invalid Keychain entry: %w", name, err)
	}
	return s, nil
}

func (k KeychainStore) Put(name string, s Settings) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := k.Delete(name); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	item := keychain.NewGenericPassword(k.Service, name, "dbguardian connection "+name, data, "")
	item.SetSynchronizable(keychain.SynchronizableNo)
	item.SetAccessible(keychain.AccessibleWhenUnlocked)
	return keychainError(name, keychain.AddItem(item))
}

func (k KeychainStore) Delete(name string) error {
	return keychainError(name, keychain.DeleteGenericPasswordItem(k.Service, name))
}

func keychainError(name string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keychain.ErrorItemNotFound):
		return fmt.Errorf("%s: %w", name, ErrNotFound)
	case errors.Is(err, errUserCanceled):
		return fmt.Errorf("%s: %w", name, ErrAccessDenied)
	}
	return fmt.Errorf("%s: Keychain error: %w", name, err)
}
