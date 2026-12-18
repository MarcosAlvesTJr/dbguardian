//go:build e2e

package connection

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// FileStore keeps settings in a JSON file, in place of the Keychain in the e2e build.
type FileStore struct {
	Path string
}

func (f FileStore) Get(name string) (Settings, error) {
	items, err := f.load()
	if err != nil {
		return Settings{}, err
	}
	s, ok := items[name]
	if !ok {
		return Settings{}, fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	return s, nil
}

func (f FileStore) Put(name string, s Settings) error {
	items, err := f.load()
	if err != nil {
		return err
	}
	items[name] = s
	return f.save(items)
}

func (f FileStore) Delete(name string) error {
	items, err := f.load()
	if err != nil {
		return err
	}
	if _, ok := items[name]; !ok {
		return fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	delete(items, name)
	return f.save(items)
}

func (f FileStore) load() (map[string]Settings, error) {
	if f.Path == "" {
		return nil, errors.New("DBGUARDIAN_E2E_STORE is not set")
	}
	items := map[string]Settings{}
	data, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	return items, json.Unmarshal(data, &items)
}

func (f FileStore) save(items map[string]Settings) error {
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(f.Path, data, 0o600)
}
